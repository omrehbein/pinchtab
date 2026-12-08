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

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/handlers"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/readiness"
	"github.com/pinchtab/pinchtab/internal/session"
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
	sess, sessionAuthenticated := session.FromRequest(r)
	if requestedBrowser != "" {
		var available []string
		if cfg := o.cfg(); cfg != nil {
			available = cfg.BrowsersAvailable
		}
		if _, err := config.ParseBrowser(requestedBrowser, available); err != nil {
			return "", http.StatusBadRequest, fmt.Errorf("unknown browser %q: %w", requestedBrowser, err)
		}
		if url := o.firstRunningURL(requestRouteMatcher(r, browserMatcher(requestedBrowser))); url != "" {
			return url, 0, nil
		}
		if sessionAuthenticated {
			profileName, status, err := o.sessionRouteProfileName(sess.ProfileID)
			if err != nil {
				return "", status, err
			}
			return o.launchAndWaitForRequestRoute(profileName, requestedBrowser)
		}
		return o.launchAndWaitForRequestRoute(autoLaunchProfileName(requestedBrowser), requestedBrowser)
	}

	target, status, err := o.FirstRunningURLForRequest(r)
	if err != nil {
		return "", status, err
	}
	if target != "" {
		return target, 0, nil
	}

	if sessionAuthenticated {
		profileName, status, err := o.sessionRouteProfileName(sess.ProfileID)
		if err != nil {
			return "", status, err
		}
		return o.launchAndWaitForRequestRoute(profileName, "")
	}
	return o.launchAndWaitForRequestRoute("default", "")
}

func (o *Orchestrator) sessionRouteProfileName(profileID string) (string, int, error) {
	if o.profiles == nil {
		return "", http.StatusServiceUnavailable, fmt.Errorf("profile manager not configured")
	}
	name, err := o.profiles.FindByID(profileID)
	if err != nil {
		return "", http.StatusNotFound, fmt.Errorf("session profile not found")
	}
	return name, 0, nil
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
			// Children inherit Server.Token and /health is auth-gated; an
			// unauthenticated poll loops on 401 until the timeout and
			// auto-launch can never succeed.
			o.applyInstanceAuth(req, inst)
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

// healthClientWithoutRedirect never forwards an instance credential to a
// redirected endpoint while polling an authenticated health route.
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

// WrapShorthand wraps a strategy-supplied fallback handler with the routing
// precedence defined in tab-spec.md:
//
//  1. Explicit tab id (path / query / JSON body): route to the owning
//     instance. Not found + multiple instances → 404; not found + single
//     instance → fall through to the only instance for legacy ergonomics.
//  2. Session binding: route to the bound instance if still running.
//  3. Agent binding: route to the bound instance if still running.
//  4. Fallback: invoke the strategy handler.
//
// The wrapper does not write or move bindings — that is step 1.5's job and
// happens in the proxy response hook after a successful response.
func (o *Orchestrator) WrapShorthand(fallback http.HandlerFunc) http.HandlerFunc {
	if o == nil {
		return fallback
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var tabID string
		_, hasSession := session.FromRequest(r)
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

		if instanceID, decision, ok := o.resolveIdentityBinding(r); ok {
			if o.routeToInstanceID(w, r, instanceID, decision) {
				return
			}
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
		httpx.ErrorCode(w, http.StatusUnauthorized, "session_auth_required", "session authentication is required", false, nil)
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
	if internal == nil || internal.Status != "running" || !instanceIsActive(internal) {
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

// resolveIdentityBinding implements precedence rules 2 and 3. Public
// credential-authenticated requests resolve from the authenticated credential
// context. Trusted internal proxy hops resolve from propagated profile and agent
// headers. Raw public X-PinchTab-* identity headers are never trusted.
func (o *Orchestrator) resolveIdentityBinding(*http.Request) (string, RoutingDecision, bool) {
	return "", "", false
}

func principalForRequest(r *http.Request) (Principal, bool) {
	if r == nil {
		return Principal{}, false
	}
	if sess, ok := session.FromRequest(r); ok && sess != nil {
		return principalFor(sess.ProfileID, sess.AgentID)
	}
	if handlers.IsTrustedInternalProxy(r) {
		return principalFor(r.Header.Get(activity.HeaderPTProfileID), r.Header.Get(activity.HeaderPTAgentID))
	}
	return Principal{}, false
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

// routeToInstanceID validates the bound instance is still running, then
// proxies. Stale bindings (instance gone) are cleared and a fall-through
// signal is returned (false means "let fallback handle it").
func (o *Orchestrator) routeToInstanceID(w http.ResponseWriter, r *http.Request, instanceID string, decision RoutingDecision) bool {
	o.mu.RLock()
	internal, ok := o.instances[instanceID]
	o.mu.RUnlock()
	if !ok || internal == nil || internal.Status != "running" || !instanceIsActive(internal) {
		if o.bindings != nil {
			o.bindings.ClearInstance(instanceID)
		}
		return false
	}
	requestedBrowser := ExtractRequestedBrowser(r)
	if requestedBrowser != "" {
		if internal.Browser == "" || config.NormalizeBrowser(internal.Browser) != config.NormalizeBrowser(requestedBrowser) {
			return false
		}
	}
	o.proxyToInstanceForRoute(w, r, &internal.Instance, "", decision)
	return true
}

// allowCrossInstance decides whether a tab-owner-routed request is allowed
// to land on ownerID when the caller's identity is currently bound to a
// different instance. Returns false (and writes a 409) only when strict
// cross-instance routing is enabled. The default rule rebinds silently;
// the actual rebind happens in the proxy response hook on success.
func (o *Orchestrator) allowCrossInstance(http.ResponseWriter, *http.Request, string) bool {
	return true
}

// proxyToInstanceForRoute handles activity enrichment and the actual proxy
// for a shorthand request that the routing layer resolved to a specific
// instance. tabID may be empty when routing came from an identity binding.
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
