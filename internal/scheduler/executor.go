package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/cli/apiclient"
)

// TaskExecutor runs a single task and returns its result, decoupling dispatch
// policy from the concrete action-endpoint transport.
type TaskExecutor interface {
	Execute(ctx context.Context, t *Task) (any, error)
}

// actionEndpointExecutor dispatches tasks to a tab instance's
// POST /tabs/{id}/action endpoint over localhost HTTP.
type actionEndpointExecutor struct {
	resolver InstanceResolver
	client   *http.Client
}

// reservedActionKeys are envelope fields owned by the task itself; a task's
// Params must never overlay them (otherwise a caller could smuggle e.g.
// {"kind":"evil"} via Params and clobber the dispatched action).
var reservedActionKeys = map[string]bool{
	"kind":     true,
	"ref":      true,
	"tabId":    true,
	"selector": true,
}

// buildActionBody assembles the /tabs/{id}/action request body for a task,
// matching the immediate-path action format. The envelope (kind/ref/selector)
// is set from the task's own fields and is protected from Params overlay.
func buildActionBody(t *Task) map[string]any {
	body := map[string]any{
		"kind": t.Action,
	}
	if t.Ref != "" {
		body["ref"] = t.Ref
	}
	if t.Selector != "" {
		body["selector"] = t.Selector
	}
	for k, v := range t.Params {
		if reservedActionKeys[k] || strings.EqualFold(k, "tabId") {
			continue
		}
		body[k] = v
	}
	return body
}

// InstanceError is the action endpoint's own failure response, kept typed so the
// recorded activity event carries the instance's status rather than a flat 502.
type InstanceError struct {
	Status int
	Body   string
}

func (e *InstanceError) Error() string {
	return fmt.Sprintf("executor returned %d: %s", e.Status, e.Body)
}

func (e *actionEndpointExecutor) Execute(ctx context.Context, t *Task) (any, error) {
	if t.TabID == "" {
		return nil, fmt.Errorf("tabId is required for task execution")
	}

	base, targetID, err := e.resolver.ResolveTabInstance(t.Owner, t.TabID)
	if err != nil {
		return nil, fmt.Errorf("could not resolve tab %q: %w", t.TabID, err)
	}

	payload, err := json.Marshal(buildActionBody(t))
	if err != nil {
		return nil, fmt.Errorf("failed to encode task body: %w", err)
	}

	targetURL := *base
	targetURL.Path = "/tabs/" + targetID + "/action"
	targetURL.RawPath = "/tabs/" + url.PathEscape(targetID) + "/action"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(activity.HeaderPTSource, activity.SourceScheduler)
	req.Header.Set(activity.HeaderPTTabID, t.TabID)
	if t.AgentID != "" {
		req.Header.Set(activity.HeaderAgentID, t.AgentID)
	}
	resp, err := apiclient.DoWorkspaceRequest(e.client, req, t.Owner)
	if err != nil {
		return nil, fmt.Errorf("executor request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read executor response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, &InstanceError{Status: resp.StatusCode, Body: string(respBody)}
	}

	var result any
	if err := json.Unmarshal(respBody, &result); err != nil {
		return string(respBody), nil
	}
	return result, nil
}
