package orchestrator

import (
	"net/http"
	"sort"

	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/routes"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// Allows reports whether the given capability is permitted by the orchestrator's
// current security settings. Centralises the per-capability dispatch so callers
// don't need their own switch over routes.Capability.
func (o *Orchestrator) Allows(cap routes.Capability) bool {
	switch cap {
	case routes.CapEvaluate:
		return o.AllowsEvaluate()
	case routes.CapMacro:
		return o.AllowsMacro()
	case routes.CapScreencast:
		return o.AllowsScreencast()
	case routes.CapDownload:
		return o.AllowsDownload()
	case routes.CapCookies:
		return o.AllowsCookies()
	case routes.CapUpload:
		return o.AllowsUpload()
	case routes.CapStateExport:
		return o.AllowsStateExport()
	case routes.CapNetworkIntercept:
		return o.AllowsNetworkIntercept()
	case routes.CapMemory:
		return o.AllowsMemory()
	default:
		return false
	}
}

func registerCapabilityRoute(mux *http.ServeMux, route string, enabled bool, feature, setting, code string, next http.HandlerFunc) {
	if enabled {
		mux.HandleFunc(route, next)
		return
	}
	mux.HandleFunc(route, httpx.DisabledEndpointHandler(feature, setting, code))
}

func registerAdminCapabilityRoute(mux *http.ServeMux, route string, enabled bool, feature, setting, code string, next http.HandlerFunc) {
	handler := next
	if !enabled {
		handler = httpx.DisabledEndpointHandler(feature, setting, code)
	}
	mux.HandleFunc(route, sessionAdminOnly(handler))
}

// RegisterHandlersNoLaunch registers all orchestrator handlers except
// local instance launch endpoints (start, launch). Used by the no-instance strategy.
func (o *Orchestrator) RegisterHandlersNoLaunch(mux *http.ServeMux) {
	o.registerHandlers(mux, true)
}

func (o *Orchestrator) RegisterHandlers(mux *http.ServeMux) {
	o.registerHandlers(mux, false)
}

func (o *Orchestrator) registerHandlers(mux *http.ServeMux, skipLaunch bool) {
	if !skipLaunch {
		mux.HandleFunc("POST /profiles/{id}/start", sessionAdminOnly(o.handleStartByID))
	}
	mux.HandleFunc("POST /profiles/{id}/stop", sessionAdminOnly(o.handleStopByID))
	mux.HandleFunc("GET /profiles/{id}/instance", sessionAdminOnly(o.handleProfileInstance))

	mux.HandleFunc("GET /instances", o.handleList)
	mux.HandleFunc("GET /instances/{id}", o.handleGetInstance)
	mux.HandleFunc("GET /instances/tabs", o.handleAllTabs)
	mux.HandleFunc("GET /instances/metrics", sessionAdminOnly(o.handleAllMetrics))
	// The front door answers the bare /metrics with its OWN counters, so an
	// instance's request counters need a path of their own; without it, moving
	// /metrics to the front door would just make the other layer invisible.
	mux.HandleFunc("GET /instances/{id}/metrics", sessionAdminOnly(o.proxyToInstance))
	if !skipLaunch {
		mux.HandleFunc("POST /instances/start", o.handleStartInstance)
		mux.HandleFunc("POST /instances/launch", sessionAdminOnly(o.handleLaunchByName))
	}
	mux.HandleFunc("POST /instances/attach", sessionAdminOnly(o.handleAttachInstance))
	mux.HandleFunc("POST /instances/attach-bridge", sessionAdminOnly(o.handleAttachBridge))
	if !skipLaunch {
		mux.HandleFunc("POST /instances/{id}/start", o.handleStartByInstanceID)
	}
	mux.HandleFunc("POST /instances/{id}/restart", sessionAdminOnly(o.handleRestartByInstanceID))
	mux.HandleFunc("POST /instances/{id}/stop", o.handleStopByInstanceID)
	mux.HandleFunc("GET /instances/{id}/logs", sessionAdminOnly(o.handleLogsByID))
	mux.HandleFunc("GET /instances/{id}/logs/stream", sessionAdminOnly(o.handleLogsStreamByID))
	mux.HandleFunc("GET /instances/{id}/tabs", o.handleInstanceTabs)
	mux.HandleFunc("POST /instances/{id}/tabs/open", sessionAdminOnly(o.handleInstanceTabOpen))
	mux.HandleFunc("POST /instances/{id}/tab", sessionAdminOnly(o.proxyToInstance))
	// Disposable, cookie-authenticated CLI runs access their isolated child
	// through these routes because a child's loopback URL is not reachable by
	// remote clients.
	mux.HandleFunc("POST /instances/{id}/close", sessionAdminOnly(o.proxyToInstance))
	cookiesMeta, _ := routes.Meta(routes.CapCookies)
	registerAdminCapabilityRoute(mux, "POST /instances/{id}/cookies", o.Allows(routes.CapCookies), cookiesMeta.Label, cookiesMeta.Setting, cookiesMeta.DisabledCode, o.proxyToInstance)
	mux.HandleFunc("POST /instances/{id}/audit", sessionAdminOnly(o.proxyToInstance))
	mux.HandleFunc("POST /instances/{id}/scrape", sessionAdminOnly(o.proxyToInstance))
	screencastMeta, _ := routes.Meta(routes.CapScreencast)
	registerAdminCapabilityRoute(mux, "GET /instances/{id}/proxy/screencast", o.Allows(routes.CapScreencast), screencastMeta.Label, screencastMeta.Setting, screencastMeta.DisabledCode, o.handleProxyScreencast)
	registerAdminCapabilityRoute(mux, "GET /instances/{id}/screencast", o.Allows(routes.CapScreencast), screencastMeta.Label, screencastMeta.Setting, screencastMeta.DisabledCode, o.proxyToInstance)

	// Tab operations - generic proxy (all route to the appropriate instance).
	// Sourced from the shared route catalogue to stay in sync with bridge and strategy.
	for _, route := range routes.TabScopedRoutes() {
		mux.HandleFunc(route, o.proxyTabRequest)
	}
	for cap, eps := range routes.TabScopedCapabilityRoutes() {
		meta, ok := routes.Meta(cap)
		if !ok {
			continue
		}
		enabled := o.Allows(cap)
		for _, ep := range eps {
			registerCapabilityRoute(mux, ep.TabRoute(), enabled, meta.Label, meta.Setting, meta.DisabledCode, o.proxyTabRequest)
		}
	}

	// Cache operations - per-instance (browser-wide shorthands are in strategy routes)
	mux.HandleFunc("POST /instances/{id}/cache/clear", sessionAdminOnly(o.proxyToInstance))
	mux.HandleFunc("GET /instances/{id}/cache/status", sessionAdminOnly(o.proxyToInstance))
}

func (o *Orchestrator) handleList(w http.ResponseWriter, r *http.Request) {
	owner, owned := workspace.WorkspaceKeyFromRequest(r)
	if !owned {
		httpx.JSON(w, http.StatusOK, o.List())
		return
	}
	instances := make([]bridge.Instance, 0)
	o.mu.RLock()
	for _, inst := range o.instances {
		if workspaceOwnsInstance(owner, inst) {
			instances = append(instances, workspaceInstanceView(inst))
		}
	}
	o.mu.RUnlock()
	sort.Slice(instances, func(i, j int) bool {
		if !instances[i].StartTime.Equal(instances[j].StartTime) {
			return instances[i].StartTime.Before(instances[j].StartTime)
		}
		return instances[i].ID < instances[j].ID
	})
	httpx.JSON(w, http.StatusOK, instances)
}

func (o *Orchestrator) handleAllTabs(w http.ResponseWriter, r *http.Request) {
	fresh := r.URL.Query().Get("fresh") == "1"
	if tabs, authenticated := o.sessionOwnedTabs(r, "", fresh); authenticated {
		httpx.JSON(w, 200, tabs)
		return
	}
	httpx.JSON(w, 200, o.allTabs(fresh))
}

func (o *Orchestrator) handleAllMetrics(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, 200, o.AllMetrics())
}
