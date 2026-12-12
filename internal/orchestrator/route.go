package orchestrator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/readiness"
)

// RoutingDecision identifies which precedence rule selected the target
// instance for a shorthand request. Used for metrics and logging.
type RoutingDecision string

const (
	RoutingDecisionTabOwner RoutingDecision = "tab_owner"
	RoutingDecisionSession  RoutingDecision = "session"
	RoutingDecisionAgent    RoutingDecision = "agent"
	RoutingDecisionFallback RoutingDecision = "fallback"
)

const routeInstanceReadyWait = 30 * time.Second

var routeInstanceReadyPollInterval = 500 * time.Millisecond

// RouteForRequest resolves a shorthand request to a running instance URL,
// launching the selected target when none is available. This centralizes the
// target-aware auto-launch behavior used by strategies such as simple.
func (o *Orchestrator) RouteForRequest(r *http.Request) (string, int, error) {
	if o == nil {
		return "", http.StatusServiceUnavailable, fmt.Errorf("no orchestrator configured")
	}

	requestedBrowser := ExtractRequestedBrowser(r)
	key, owned := workspace.WorkspaceKeyFromRequest(r)
	if requestedBrowser != "" {
		var available []string
		if cfg := o.cfg(); cfg != nil {
			available = cfg.BrowsersAvailable
		}
		if _, err := config.ParseBrowser(requestedBrowser, available); err != nil {
			return "", http.StatusBadRequest, fmt.Errorf("unknown browser %q: %w", requestedBrowser, err)
		}
		match := requestRouteMatcher(r, browserMatcher(requestedBrowser))
		if owned {
			browserMatch := browserMatcher(requestedBrowser)
			match = func(inst *InstanceInternal) bool { return inst.ProfileID == key.ProfileID && browserMatch(inst) }
		}
		if url := o.firstRunningURL(match); url != "" {
			return url, 0, nil
		}
		if owned {
			return "", http.StatusServiceUnavailable, fmt.Errorf("no running instance for workspace profile")
		}
		return o.launchAndWaitForRequestRoute(autoLaunchProfileName(requestedBrowser), requestedBrowser)
	}

	if owned {
		match, status, err := o.defaultRouteMatch()
		if err != nil {
			return "", status, err
		}
		if url := o.firstRunningURL(func(inst *InstanceInternal) bool {
			return inst.ProfileID == key.ProfileID && (match == nil || match(inst))
		}); url != "" {
			return url, 0, nil
		}
		return "", http.StatusServiceUnavailable, fmt.Errorf("no running instance for workspace profile")
	}

	target, status, err := o.FirstRunningURLForRequest(r)
	if err != nil {
		return "", status, err
	}
	if target != "" {
		return target, 0, nil
	}

	return o.launchAndWaitForRequestRoute("default", "")
}

func (o *Orchestrator) launchAndWaitForRequestRoute(profileName, requestedTarget string) (string, int, error) {
	slog.Info("request route: no running instance, auto-launching", "profile", profileName, "target", requestedTarget)
	launched, err := o.LaunchWithTargetSelection(profileName, "", true, requestedTarget, nil, LaunchOptions{})
	if err != nil {
		status := statusForRouteLaunchSelectionError(err)
		return "", status, fmt.Errorf("auto-launch failed: %w", err)
	}

	if launched.URL == "" {
		return "", http.StatusServiceUnavailable, fmt.Errorf("auto-launched instance %q has no URL", launched.ID)
	}
	o.mu.Lock()
	inst := o.instances[launched.ID]
	o.mu.Unlock()
	if inst == nil {
		return "", http.StatusServiceUnavailable, fmt.Errorf("auto-launched instance %q disappeared before becoming ready", launched.ID)
	}
	url, err := o.waitForRequestRouteReady(inst, routeInstanceReadyWait)
	if err != nil {
		return "", http.StatusServiceUnavailable, err
	}
	return url, 0, nil
}

func (o *Orchestrator) waitForRequestRouteReady(inst *InstanceInternal, timeout time.Duration) (string, error) {
	url := inst.URL
	healthURL := strings.TrimRight(url, "/") + "/health"
	client := o.healthClientWithoutRedirect()

	result, err := readiness.WaitUntil(context.Background(), timeout, routeInstanceReadyPollInterval,
		func() (string, bool, error) {
			req, _ := http.NewRequest(http.MethodGet, healthURL, nil)
			resp, err := client.Do(req)
			if err == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					return url, true, nil
				}
			}
			return "", false, nil
		})
	if err != nil {
		return "", fmt.Errorf("instance launched but did not become ready in time")
	}
	return result, nil
}

// healthClientWithoutRedirect returns a client that refuses to follow
// redirects during health polling.
func (o *Orchestrator) healthClientWithoutRedirect() *http.Client {
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	if o.client != nil {
		client.Transport = o.client.Transport
		if o.client.Timeout > 0 {
			client.Timeout = o.client.Timeout
		}
	}
	return client
}

func autoLaunchProfileName(target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return "default"
	}
	return "default-" + target
}

func statusForRouteLaunchSelectionError(err error) int {
	if errors.Is(err, ErrUnknownBrowser) {
		return http.StatusBadRequest
	}
	var exhausted *FallbackExhaustedError
	if errors.As(err, &exhausted) {
		return http.StatusBadGateway
	}
	return http.StatusServiceUnavailable
}

// WrapShorthand handles explicit close-all requests before routing explicit
// tab handles to their owning instance by profile/workspace pair. Requests
// without a handle fall through to the strategy handler.
func (o *Orchestrator) WrapShorthand(fallback http.HandlerFunc) http.HandlerFunc {
	if o == nil {
		return fallback
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var tabID string
		_, hasSession := workspace.WorkspaceKeyFromRequest(r)
		_, hasPrincipal := principalForRequest(r)
		if hasSession && !hasPrincipal {
			writeSessionResourceNotFound(w)
			return
		}
		if hasPrincipal {
			var err error
			tabID, err = extractOwnedTabID(r)
			if err != nil {
				httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
				return
			}
		} else {
			tabID, _ = ExtractExplicitTabID(r)
		}
		if isCloseAllRequest(r) {
			o.handleCloseAll(w, r)
			return
		}
		if tabID != "" {
			if o.routeByTabOwner(w, r, tabID) {
				return
			}
			// routeByTabOwner already wrote a 404 / single-instance proxy;
			// only return false when no decision could be made.
			return
		}

		fallback(w, r)
	}
}

// routeByTabOwner handles precedence rule 1. Returns true if a response was
// already written (either a successful proxy or an error).
func (o *Orchestrator) routeByTabOwner(w http.ResponseWriter, r *http.Request, handle string) bool {
	if o.bindings == nil {
		httpx.Error(w, http.StatusNotFound, fmt.Errorf("tab %q not found", handle))
		return true
	}
	principal, ok := principalForRequest(r)
	if !ok {
		httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_required", "profileId and workspaceId are required", false, nil)
		return true
	}
	binding, ok := o.bindings.ResolveOwned(principal, handle)
	if !ok {
		httpx.Error(w, http.StatusNotFound, fmt.Errorf("tab %q not found", handle))
		return true
	}
	o.mu.RLock()
	internal := o.instances[binding.InstanceID]
	o.mu.RUnlock()
	if internal == nil || internal.Status != "running" || !instanceIsActive(internal) || internal.ProfileID != principal.ProfileID {
		httpx.Error(w, http.StatusNotFound, fmt.Errorf("tab %q not found", handle))
		return true
	}
	if writeBrowserConflict(w, handle, &internal.Instance, ExtractRequestedBrowser(r)) {
		return true
	}
	o.proxyToInstanceForRoute(w, rewriteExplicitTabID(r, handle, binding.TargetID), &internal.Instance, binding.TargetID, RoutingDecisionTabOwner)
	return true
}

func writeBrowserConflict(w http.ResponseWriter, tabID string, inst *bridge.Instance, requestedBrowser string) bool {
	if requestedBrowser == "" || inst == nil || inst.Browser == "" {
		return false
	}
	if config.NormalizeBrowser(inst.Browser) == config.NormalizeBrowser(requestedBrowser) {
		return false
	}
	detail := fmt.Sprintf("instance %q has browser %q; cannot route with browser %q",
		inst.ID, inst.Browser, requestedBrowser)
	if tabID != "" {
		detail = fmt.Sprintf("tab %q is owned by instance with browser %q; cannot route with browser %q",
			tabID, inst.Browser, requestedBrowser)
	}
	meta := map[string]any{
		"instanceId":       inst.ID,
		"instanceBrowser":  inst.Browser,
		"requestedBrowser": requestedBrowser,
		"instanceProvider": inst.Browser,
	}
	if tabID != "" {
		meta["tabId"] = tabID
	}
	httpx.ErrorCode(w, http.StatusConflict, "browser_conflict",
		detail,
		false, meta)
	return true
}

func principalForRequest(r *http.Request) (workspace.WorkspaceKey, bool) {
	return workspace.WorkspaceKeyFromRequest(r)
}

type ownedTabHandleKey struct{}

func rewriteExplicitTabID(r *http.Request, handle, targetID string) *http.Request {
	if r == nil || handle == "" || targetID == "" {
		return r
	}
	clone := r.Clone(context.WithValue(r.Context(), ownedTabHandleKey{}, handle))
	clone.URL.RawQuery = strings.ReplaceAll(clone.URL.RawQuery, handle, targetID)
	clone.URL.Path = strings.ReplaceAll(clone.URL.Path, handle, targetID)
	clone.RequestURI = strings.ReplaceAll(clone.RequestURI, handle, targetID)
	clone.SetPathValue("id", targetID)
	clone.Header.Set(activity.HeaderPTTabID, targetID)
	if !isUploadTabRequest(clone) && clone.Body != nil && httpx.MayHaveBody(clone) {
		body, err := io.ReadAll(clone.Body)
		if err == nil {
			rewritten := bytes.ReplaceAll(body, []byte(handle), []byte(targetID))
			clone.Body = io.NopCloser(bytes.NewReader(rewritten))
			clone.ContentLength = int64(len(rewritten))
			clone.Header.Set("Content-Length", strconv.Itoa(len(rewritten)))
		}
	}
	return clone
}

// proxyToInstanceForRoute enriches activity and proxies a request to the instance
// that owns the tab. The caller rewrites the owned tab handle to the target tab ID
// and passes that ID as tabID.
func (o *Orchestrator) proxyToInstanceForRoute(w http.ResponseWriter, r *http.Request, inst *bridge.Instance, tabID string, decision RoutingDecision) {
	if inst == nil {
		httpx.Error(w, http.StatusInternalServerError, fmt.Errorf("nil instance for routing decision %q", decision))
		return
	}
	activity.EnrichRouteActivity(r)
	update := activity.Update{
		InstanceID:  inst.ID,
		ProfileID:   inst.ProfileID,
		ProfileName: inst.ProfileName,
	}
	if tabID != "" {
		update.TabID = tabID
	}
	activity.EnrichRequest(r, update)

	targetURL, err := o.instancePathURLFromBridge(inst, r.URL.Path, r.URL.RawQuery)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, err)
		return
	}
	o.proxyToSelectedInstance(w, r, targetURL, inst.ID)
}
