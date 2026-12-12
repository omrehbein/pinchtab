package orchestrator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/pinchtab/pinchtab/internal/cli/apiclient"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

type closeAllRequest struct {
	All   bool   `json:"all"`
	TabID string `json:"tabId"`
}

type closeAllFailure struct {
	TabID string `json:"tabId"`
	Error string `json:"error"`
}

type closeAllResponse struct {
	Closed       int               `json:"closed"`
	Failed       int               `json:"failed"`
	ClosedTabIDs []string          `json:"closedTabIds"`
	Failures     []closeAllFailure `json:"failures"`
}

func isCloseAllRequest(r *http.Request) bool {
	if r == nil || r.Method != http.MethodPost || strings.TrimSpace(r.URL.Path) != "/close" {
		return false
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var payload closeAllRequest
	return json.Unmarshal(body, &payload) == nil && payload.All
}

func (o *Orchestrator) handleCloseAll(w http.ResponseWriter, r *http.Request) {
	var payload closeAllRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("invalid JSON body"))
		return
	}
	if !payload.All {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("all must be true"))
		return
	}
	if strings.TrimSpace(payload.TabID) != "" {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("tabId and all are mutually exclusive"))
		return
	}
	principal, ok := principalForRequest(r)
	if !ok {
		httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_required", "profileId and workspaceId are required", false, nil)
		return
	}

	result := closeAllResponse{ClosedTabIDs: []string{}, Failures: []closeAllFailure{}}
	for _, binding := range o.bindings.OwnedTabs(principal) {
		if err := o.closeOwnedTab(r, principal, binding); err != nil {
			result.Failures = append(result.Failures, closeAllFailure{TabID: binding.Handle, Error: err.Error()})
			continue
		}
		result.ClosedTabIDs = append(result.ClosedTabIDs, binding.Handle)
	}
	result.Closed = len(result.ClosedTabIDs)
	result.Failed = len(result.Failures)
	httpx.JSON(w, http.StatusOK, result)
}

func (o *Orchestrator) closeOwnedTab(parent *http.Request, key workspace.WorkspaceKey, binding TabBinding) error {
	current, ok := o.bindings.ResolveOwned(key, binding.Handle)
	if !ok || current.InstanceID != binding.InstanceID || current.TargetID != binding.TargetID || current.Generation != binding.Generation {
		return fmt.Errorf("tab could not be closed")
	}
	o.mu.RLock()
	inst := o.instances[binding.InstanceID]
	o.mu.RUnlock()
	if inst == nil || inst.ProfileID != key.ProfileID || inst.Status != "running" || !instanceIsActive(inst) {
		return fmt.Errorf("tab could not be closed")
	}
	target, err := o.instancePathURL(inst, "/tabs/"+url.PathEscape(binding.TargetID)+"/close", "")
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(parent.Context(), http.MethodPost, target.String(), nil)
	if err != nil {
		return fmt.Errorf("create close request")
	}
	resp, err := apiclient.DoWorkspaceRequest(o.client, req, key)
	if err != nil {
		return fmt.Errorf("close request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("close request returned HTTP %d", resp.StatusCode)
	}
	o.bindings.ReleaseTab(binding.Handle)
	if o.instanceMgr != nil {
		o.instanceMgr.InvalidateTab(binding.TargetID)
	}
	if o.tabsCache != nil {
		o.tabsCache.Invalidate(binding.InstanceID)
	}
	return nil
}
