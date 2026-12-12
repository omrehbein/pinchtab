package orchestrator

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/cli/apiclient"
	"github.com/pinchtab/pinchtab/internal/httpx"
	iproxy "github.com/pinchtab/pinchtab/internal/proxy"
)

// proxyTabRequest is a generic handler that proxies requests to the instance
// that owns the tab specified in the path. Works for any /tabs/{id}/* route.
//
// Uses the instance Manager's Locator for O(1) cached lookups, falling back
// to the legacy O(n×m) bridge query on cache miss.
func (o *Orchestrator) proxyTabRequest(w http.ResponseWriter, r *http.Request) {
	tabID := r.PathValue("id")
	if tabID == "" {
		httpx.Error(w, 400, fmt.Errorf("tab id required"))
		return
	}
	if sess, authenticated := workspace.WorkspaceKeyFromRequest(r); authenticated {
		if _, err := extractOwnedTabID(r); err != nil {
			httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
			return
		}
		principal, ok := principalFor(sess.ProfileID, sess.WorkspaceID)
		if !ok || o.bindings == nil {
			writeSessionResourceNotFound(w)
			return
		}
		binding, ok := o.bindings.ResolveOwned(principal, tabID)
		if !ok {
			writeSessionResourceNotFound(w)
			return
		}
		o.mu.RLock()
		inst := o.instances[binding.InstanceID]
		o.mu.RUnlock()
		if inst == nil || inst.Status != "running" || !instanceIsActive(inst) || inst.ProfileID != sess.ProfileID {
			writeSessionResourceNotFound(w)
			return
		}
		activity.EnrichRouteActivity(r)
		o.proxyResolvedTab(w, rewriteExplicitTabID(r, tabID, binding.TargetID), &inst.Instance, binding.TargetID)
		return
	}

	writeSessionResourceNotFound(w)
}

// resolveInstanceForTab decides which running instance owns tabID — the routing
// policy, kept separate from the proxy transport (proxyResolvedTab). It tries
// the O(1) locator cache first, then the bridge-query fallback (registering the
// result on a hit), then — to avoid false 404s when the dashboard's tab list
// momentarily diverges from the child bridge — the single-running-instance
// shortcut. On a total miss it returns the lookup error for the caller to
// surface as 404.
func (o *Orchestrator) resolveInstanceForTab(tabID string) (*bridge.Instance, error) {
	if o.instanceMgr != nil {
		if inst, err := o.instanceMgr.FindInstanceByTabID(tabID); err == nil {
			return inst, nil
		}
	}

	inst, err := o.findRunningInstanceByTabID(tabID)
	if err == nil {
		if o.instanceMgr != nil {
			o.instanceMgr.Locator.Register(tabID, inst.ID)
		}
		return &inst.Instance, nil
	}

	if only := o.singleRunningInstance(); only != nil {
		return &only.Instance, nil
	}

	return nil, err
}

// proxyResolvedTab forwards the request to the resolved instance — the transport
// step, kept separate from the routing policy (resolveInstanceForTab).
func (o *Orchestrator) proxyResolvedTab(w http.ResponseWriter, r *http.Request, inst *bridge.Instance, tabID string) {
	activity.EnrichRequest(r, activity.Update{
		InstanceID:  inst.ID,
		ProfileID:   inst.ProfileID,
		ProfileName: inst.ProfileName,
		TabID:       tabID,
	})
	targetURL, buildErr := o.instancePathURLFromBridge(inst, r.URL.Path, r.URL.RawQuery)
	if buildErr != nil {
		httpx.Error(w, 502, buildErr)
		return
	}
	o.proxyToSelectedInstance(w, r, targetURL, inst.ID)
}

func (o *Orchestrator) proxyToInstance(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	o.mu.RLock()
	inst, ok := o.instances[id]
	o.mu.RUnlock()

	if !ok {
		httpx.Error(w, 404, fmt.Errorf("instance %q not found", id))
		return
	}
	if !o.authorizeSessionInstance(w, r, inst) {
		return
	}

	if inst.Status != "running" {
		httpx.Error(w, 503, fmt.Errorf("instance %q is not running (status: %s)", id, inst.Status))
		return
	}
	activity.EnrichRequest(r, activity.Update{
		InstanceID:  inst.ID,
		ProfileID:   inst.ProfileID,
		ProfileName: inst.ProfileName,
	})

	targetPath := r.URL.Path
	if len(targetPath) > len("/instances/"+id) {
		targetPath = targetPath[len("/instances/"+id):]
	} else {
		targetPath = ""
	}

	targetURL, err := o.instancePathURL(inst, targetPath, r.URL.RawQuery)
	if err != nil {
		httpx.Error(w, 502, err)
		return
	}
	o.proxyToSelectedInstance(w, r, targetURL, inst.ID)
}

func (o *Orchestrator) proxyToURL(w http.ResponseWriter, r *http.Request, targetURL *url.URL) {
	instanceID := ""
	if inst := o.proxyTargetInstance(targetURL); inst != nil {
		instanceID = inst.ID
	}
	o.proxyToSelectedInstance(w, r, targetURL, instanceID)
}

func (o *Orchestrator) proxyToSelectedInstance(w http.ResponseWriter, r *http.Request, targetURL *url.URL, instanceID string) {
	// Snapshot the selected registration under the lock to check that the target
	// URL has the same origin as the registered instance URL.
	var targetInst *InstanceInternal
	if instanceID != "" {
		o.mu.RLock()
		if inst := o.instances[instanceID]; inst != nil {
			snapshot := *inst
			targetInst = &snapshot
		}
		o.mu.RUnlock()
		if targetInst == nil {
			httpx.Error(w, http.StatusNotFound, fmt.Errorf("instance %q not found", instanceID))
			return
		}
		baseURL, err := o.parseHTTPInstanceURL(targetInst.URL, targetInst.Port)
		if err != nil || !sameOrigin(baseURL, targetURL) {
			httpx.Error(w, http.StatusBadGateway, fmt.Errorf("target does not match selected instance %q", instanceID))
			return
		}
	} else {
		targetInst = o.proxyTargetInstance(targetURL)
		if targetInst == nil {
			httpx.Error(w, http.StatusBadGateway, fmt.Errorf("target has no unique registered instance"))
			return
		}
	}
	if !o.authorizeSessionInstance(w, r, targetInst) {
		return
	}
	if key, owned := workspace.WorkspaceKeyFromRequest(r); owned {
		if handle, resolved := r.Context().Value(ownedTabHandleKey{}).(string); resolved {
			if o.bindings == nil {
				writeSessionResourceNotFound(w)
				return
			}
			binding, ok := o.bindings.ResolveOwned(key, handle)
			if !ok || binding.InstanceID != targetInst.ID || binding.TargetID != r.PathValue("id") || targetInst.Status != "running" || !instanceIsActive(targetInst) {
				writeSessionResourceNotFound(w)
				return
			}
		}
	}
	if r.Method == http.MethodGet && targetURL.Path == "/tabs" {
		if tabs, authenticated := o.sessionOwnedTabs(r, targetInst.ID, r.URL.Query().Get("fresh") == "1"); authenticated {
			httpx.JSON(w, http.StatusOK, map[string]any{"tabs": tabs})
			return
		}
	}
	options := iproxy.InstanceForwardOptions{
		Transport: o.client.Transport,
		BridgePreferenceKey: func() *workspace.BridgePreferenceKey {
			if targetInst.bridgePreferenceKey == nil {
				return nil
			}
			o.mu.RLock()
			defer o.mu.RUnlock()
			current := o.instances[targetInst.ID]
			if current == nil || current.bridgePreferenceKey != targetInst.bridgePreferenceKey ||
				current.Status != "running" || current.cmd == nil || !instanceIsActive(current) {
				return nil
			}
			return current.bridgePreferenceKey
		},
		AllowedURL: func(u *url.URL) bool {
			o.mu.RLock()
			defer o.mu.RUnlock()
			current := o.instances[targetInst.ID]
			if current == nil {
				return false
			}
			baseURL, err := o.parseHTTPInstanceURL(current.URL, current.Port)
			return err == nil && sameOrigin(baseURL, u) && sameOrigin(targetURL, u)
		},
		OnResponseHeaders: func(origReq *http.Request, resp *http.Response) {
			var targetInstanceID string
			if targetInst != nil {
				targetInstanceID = targetInst.ID
			}
			o.handleProxyResponseHeaders(origReq, resp, targetInstanceID)
		},
		OnResponseBody: o.enrichAndRewriteProxyResponse,
	}
	if _, owned := workspace.WorkspaceKeyFromRequest(r); owned {
		iproxy.ForwardWorkspaceToInstance(w, r, targetURL, options)
		return
	}
	iproxy.ForwardToInstance(w, r, targetURL, options)
}

func (o *Orchestrator) authorizeSessionInstance(w http.ResponseWriter, r *http.Request, inst *InstanceInternal) bool {
	sess, authenticated := workspace.WorkspaceKeyFromRequest(r)
	if !authenticated {
		return true
	}
	if inst == nil || strings.TrimSpace(inst.ProfileID) == "" || inst.ProfileID != sess.ProfileID {
		writeSessionResourceNotFound(w)
		return false
	}
	return true
}

func workspaceOwnsInstance(owner workspace.WorkspaceKey, inst *InstanceInternal) bool {
	return inst != nil && owner.ProfileID != "" && owner.WorkspaceID != "" && inst.ProfileID == owner.ProfileID && inst.workspaceOwner == owner
}

func writeSessionResourceNotFound(w http.ResponseWriter) {
	httpx.Error(w, http.StatusNotFound, fmt.Errorf("resource not found"))
}

func sessionAdminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, authenticated := workspace.WorkspaceKeyFromRequest(r); authenticated {
			writeSessionResourceNotFound(w)
			return
		}
		next(w, r)
	}
}

func (o *Orchestrator) sessionOwnedTabs(r *http.Request, instanceID string, fresh bool) ([]bridge.InstanceTab, bool) {
	sess, authenticated := workspace.WorkspaceKeyFromRequest(r)
	if !authenticated {
		return nil, false
	}
	principal, ok := principalFor(sess.ProfileID, sess.WorkspaceID)
	if !ok || o.bindings == nil {
		return []bridge.InstanceTab{}, true
	}
	// The front door executes this inventory read locally; the child lookup below only enriches it.
	activity.MarkWorkspaceActionDispatched(r)
	bindings := o.bindings.OwnedTabs(principal)
	inventory := make(map[string][]bridge.InstanceTab)
	result := make([]bridge.InstanceTab, 0, len(bindings))
	for _, binding := range bindings {
		if instanceID != "" && binding.InstanceID != instanceID {
			continue
		}
		o.mu.RLock()
		inst := o.instances[binding.InstanceID]
		o.mu.RUnlock()
		if inst == nil || inst.ProfileID != sess.ProfileID || inst.Status != "running" || !instanceIsActive(inst) {
			continue
		}
		tabs, cached := inventory[inst.ID]
		if !cached {
			tabs = o.workspaceInstanceTabs(r, inst, sess, fresh)
			inventory[inst.ID] = tabs
		}
		for _, tab := range tabs {
			if tab.ID == binding.TargetID {
				tab.ID = binding.Handle
				result = append(result, tab)
				break
			}
		}
	}
	return result, true
}

// workspaceInstanceTabs queries only the selected bridge with the validated pair.
func (o *Orchestrator) workspaceInstanceTabs(r *http.Request, inst *InstanceInternal, key workspace.WorkspaceKey, fresh bool) []bridge.InstanceTab {
	query := ""
	if fresh {
		query = "fresh=1"
	}
	target, err := o.instancePathURL(inst, "/tabs", query)
	if err != nil {
		return nil
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)
	if err != nil {
		return nil
	}
	resp, err := apiclient.DoWorkspaceRequest(o.client, req, key)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var result struct{ Tabs []bridge.InstanceTab }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&result); err != nil {
		return nil
	}
	for i := range result.Tabs {
		result.Tabs[i].InstanceID = inst.ID
	}
	return result.Tabs
}

// ProxyToTarget proxies a shorthand dashboard request to a registered instance URL.
// It rejects workspace requests that specify an owned tab handle on this route.
func (o *Orchestrator) ProxyToTarget(w http.ResponseWriter, r *http.Request, target string) {
	if _, owned := workspace.WorkspaceKeyFromRequest(r); owned {
		handle, err := extractOwnedTabID(r)
		if err != nil {
			httpx.Error(w, httpx.StatusForJSONDecodeError(err), err)
			return
		}
		if handle != "" {
			writeSessionResourceNotFound(w)
			return
		}
	}
	targetURL, err := url.Parse(target)
	if err != nil {
		httpx.Error(w, 502, fmt.Errorf("proxy error: %w", err))
		return
	}
	if targetURL.RawQuery == "" {
		targetURL.RawQuery = r.URL.RawQuery
	}
	o.proxyToURL(w, r, targetURL)
}

func (o *Orchestrator) findRunningInstanceByTabID(tabID string) (*InstanceInternal, error) {
	o.mu.RLock()
	instances := make([]*InstanceInternal, 0, len(o.instances))
	for _, inst := range o.instances {
		if inst.Status == "running" && instanceIsActive(inst) {
			instances = append(instances, inst)
		}
	}
	o.mu.RUnlock()

	for _, inst := range instances {
		tabs, err := o.fetchOwnedTabs(inst)
		if err != nil {
			continue
		}
		for _, tab := range tabs {
			if tab.ID == tabID {
				return inst, nil
			}
		}
	}
	return nil, fmt.Errorf("tab %q not found", tabID)
}

func (o *Orchestrator) handleProxyScreencast(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	o.mu.RLock()
	inst, ok := o.instances[id]
	o.mu.RUnlock()
	if !ok || inst.Status != "running" {
		httpx.Error(w, 404, fmt.Errorf("instance not found or not running"))
		return
	}
	if !o.authorizeSessionInstance(w, r, inst) {
		return
	}
	activity.EnrichRequest(r, activity.Update{
		InstanceID:  inst.ID,
		ProfileID:   inst.ProfileID,
		ProfileName: inst.ProfileName,
	})

	targetURL, err := o.instancePathURL(inst, "/screencast", r.URL.RawQuery)
	if err != nil {
		httpx.Error(w, 502, err)
		return
	}

	o.proxyToSelectedInstance(w, r, targetURL, inst.ID)
}

func (o *Orchestrator) buildInstancePathURL(rawURL, port, path, rawQuery string) (*url.URL, error) {
	baseURL, err := o.parseHTTPInstanceURL(rawURL, port)
	if err != nil {
		return nil, err
	}
	return &url.URL{
		Scheme:   baseURL.Scheme,
		Host:     baseURL.Host,
		Path:     path,
		RawQuery: rawQuery,
	}, nil
}

func (o *Orchestrator) instancePathURL(inst *InstanceInternal, path, rawQuery string) (*url.URL, error) {
	if inst == nil {
		return nil, fmt.Errorf("instance not found")
	}
	return o.buildInstancePathURL(inst.URL, inst.Port, path, rawQuery)
}

func (o *Orchestrator) instancePathURLFromBridge(inst *bridge.Instance, path, rawQuery string) (*url.URL, error) {
	if inst == nil {
		return nil, fmt.Errorf("instance not found")
	}
	return o.buildInstancePathURL(inst.URL, inst.Port, path, rawQuery)
}

func (o *Orchestrator) parseHTTPInstanceURL(rawURL, port string) (*url.URL, error) {
	if rawURL == "" && port != "" {
		rawURL = "http://localhost:" + port
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid instance URL %q: %w", rawURL, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("instance %q is not an HTTP bridge", rawURL)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("invalid instance URL %q", rawURL)
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return nil, fmt.Errorf("instance URL %q must not include a path", rawURL)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("instance URL %q must not include userinfo", rawURL)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("instance URL %q must not include query or fragment", rawURL)
	}
	return parsed, nil
}

func (o *Orchestrator) proxyTargetInstance(targetURL *url.URL) *InstanceInternal {
	if targetURL == nil {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	var selected *InstanceInternal
	for _, inst := range o.instances {
		baseURL, err := o.parseHTTPInstanceURL(inst.URL, inst.Port)
		if err != nil || !sameOrigin(baseURL, targetURL) {
			continue
		}
		if selected != nil {
			return nil // A URL alone cannot select one of two credential domains.
		}
		snapshot := *inst
		selected = &snapshot
	}
	return selected
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func (o *Orchestrator) applyInstanceAuth(req *http.Request, _ *InstanceInternal) {
	if req != nil {
		req.Header.Del("X-Pinchtab-Proxy-Authorization")
		req.Header.Del("Authorization")
	}
}

// ResolveTabInstance resolves an active workspace-owned tab handle for scheduler dispatch.
func (o *Orchestrator) ResolveTabInstance(key workspace.WorkspaceKey, handle string) (*url.URL, string, error) {
	if strings.TrimSpace(key.ProfileID) == "" || strings.TrimSpace(key.WorkspaceID) == "" {
		return nil, "", fmt.Errorf("profileId and workspaceId are required")
	}
	binding, ok := o.bindings.ResolveOwned(key, handle)
	if !ok {
		return nil, "", fmt.Errorf("tab %q not found", handle)
	}
	o.mu.RLock()
	var inst InstanceInternal
	if current := o.instances[binding.InstanceID]; current != nil {
		inst = *current
	}
	o.mu.RUnlock()
	if inst.ProfileID != key.ProfileID || inst.Status != "running" || !instanceIsActive(&inst) {
		return nil, "", fmt.Errorf("tab %q not found", handle)
	}
	base, err := o.parseHTTPInstanceURL(inst.URL, "")
	if _, portErr := parsePortNumber(inst.Port); portErr != nil || err != nil ||
		base.Scheme != "http" || !isAllowedProbeHost(base.Hostname()) || base.Port() != inst.Port {
		return nil, "", fmt.Errorf("tab %q has no valid local bridge endpoint", handle)
	}
	current, ok := o.bindings.ResolveOwned(key, handle)
	if !ok || current != binding {
		return nil, "", fmt.Errorf("tab %q not found", handle)
	}
	return base, binding.TargetID, nil
}

func classifyLaunchError(err error) int {
	msg := err.Error()
	if strings.Contains(msg, "cannot contain") || strings.Contains(msg, "cannot be empty") {
		return 400
	}
	if strings.Contains(msg, "already") || strings.Contains(msg, "in use") {
		return 409
	}
	return 500
}

// enrichAndRewriteProxyResponse records bridge response activity and replaces an owned
// target tab ID with the opaque handle exposed to the authenticated principal.
func (o *Orchestrator) enrichAndRewriteProxyResponse(origReq *http.Request, body []byte) []byte {
	var resp struct {
		TabID string `json:"tabId"`
		URL   string `json:"url"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return body
	}
	update := activity.Update{}
	if resp.TabID != "" {
		update.TabID = resp.TabID
	}
	if resp.URL != "" {
		update.URL = resp.URL
	}
	if update.TabID != "" || update.URL != "" {
		activity.EnrichRequest(origReq, update)
	}
	principal, ok := principalForRequest(origReq)
	if !ok || resp.TabID == "" || o.bindings == nil {
		return body
	}
	binding, ok := o.bindings.ResolveTargetOwned(principal, resp.TabID)
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		return body
	}
	if ok {
		payload["tabId"] = binding.Handle
	} else if handle, found := origReq.Context().Value(ownedTabHandleKey{}).(string); found && resp.TabID == origReq.PathValue("id") {
		// Successful close releases the binding before the body is rewritten.
		payload["tabId"] = handle
	} else {
		delete(payload, "tabId")
	}
	if replacement, ok := payload["replacementTabId"].(string); ok && replacement != "" {
		if owned, found := o.bindings.ResolveTargetOwned(principal, replacement); found {
			payload["replacementTabId"] = owned.Handle
		} else {
			delete(payload, "replacementTabId")
		}
	}
	rewritten, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return rewritten
}

func (o *Orchestrator) handleProxyResponseHeaders(origReq *http.Request, resp *http.Response, targetInstanceID string) {
	if o == nil || origReq == nil || resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return
	}
	closedTab := closedTabID(origReq, resp)
	if o.instanceMgr != nil && closedTab != "" {
		o.instanceMgr.InvalidateTab(closedTab)
	}
	if o.bindings != nil && targetInstanceID != "" {
		if principal, ok := principalForRequest(origReq); ok && strings.EqualFold(strings.TrimSpace(resp.Header.Get(activity.HeaderPTTabCreated)), "true") {
			if targetID := strings.TrimSpace(resp.Header.Get(activity.HeaderPTTabID)); targetID != "" {
				if binding, bound := o.bindings.BindTab(principal, targetInstanceID, targetID); bound {
					resp.Header.Set(activity.HeaderPTTabID, binding.Handle)
				}
			}
		}
		if closedTab != "" {
			o.bindings.ReleaseTab(closedTab)
		}
	}
	if o.tabsCache != nil && targetInstanceID != "" && tabsCacheRequestAffectsTabs(origReq, resp) {
		o.tabsCache.Invalidate(targetInstanceID)
	}
}

func closedTabID(req *http.Request, resp *http.Response) string {
	if req == nil || resp == nil || req.Method != http.MethodPost {
		return ""
	}
	path := strings.TrimSpace(req.URL.Path)
	if path != "/close" && (!strings.HasPrefix(path, "/tabs/") || !strings.HasSuffix(path, "/close")) {
		return ""
	}
	if tabID := strings.TrimSpace(resp.Header.Get(activity.HeaderPTTabID)); tabID != "" {
		return tabID
	}
	return tabClosePathID(req)
}

func tabsCacheRequestAffectsTabs(req *http.Request, resp *http.Response) bool {
	if req == nil {
		return false
	}
	if resp != nil && strings.TrimSpace(resp.Header.Get(activity.HeaderPTTabID)) != "" {
		return true
	}
	if req.Method != http.MethodPost {
		return false
	}
	path := strings.TrimSpace(req.URL.Path)
	if subpath := instanceRouteSubpath(path); subpath != "" {
		path = subpath
	}
	return tabMutatingRoute(path)
}

func tabMutatingRoute(path string) bool {
	switch path {
	case "/tab", "/close", "/navigate", "/reload", "/back", "/forward":
		return true
	}
	if !strings.HasPrefix(path, "/tabs/") {
		return false
	}
	for _, verb := range []string{"/close", "/navigate", "/reload", "/back", "/forward"} {
		if strings.HasSuffix(path, verb) {
			return true
		}
	}
	return false
}

func instanceRouteSubpath(path string) string {
	if !strings.HasPrefix(path, "/instances/") {
		return ""
	}
	rest := strings.TrimPrefix(path, "/instances/")
	_, subpath, ok := strings.Cut(rest, "/")
	if !ok || subpath == "" {
		return ""
	}
	return "/" + subpath
}

func tabClosePathID(r *http.Request) string {
	if r == nil || r.Method != http.MethodPost {
		return ""
	}
	if !strings.HasPrefix(r.URL.Path, "/tabs/") || !strings.HasSuffix(r.URL.Path, "/close") {
		return ""
	}
	return strings.TrimSpace(r.PathValue("id"))
}

func (o *Orchestrator) singleRunningInstance() *InstanceInternal {
	o.mu.RLock()
	defer o.mu.RUnlock()

	var only *InstanceInternal
	for _, inst := range o.instances {
		if inst.Status != "running" || !instanceIsActive(inst) {
			continue
		}
		if only != nil {
			return nil
		}
		only = inst
	}
	return only
}
