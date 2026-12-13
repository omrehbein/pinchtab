package server

import (
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/handlers"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/routes"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// FrontDoorHandler is the orchestrator front door's whole middleware chain. It
// takes the publication point rather than a config: the chain is built once and
// serves for the life of the process, so a captured *RuntimeConfig would freeze
// every setting it reads at its boot value while the dashboard reported saves as
// applied. ConfigAPI publishes successful saves to the shared config.Live, so
// subsequent reads by the front door and other consumers see the new config.
//
// It is a named function rather than an expression inside RunDashboard because
// the counters live in the middleware and the rejections that were invisible happen
// ABOVE the mux: proving they are counted needs the real chain, and the isolated
// middleware already behaved correctly, which is why nothing caught this.
func FrontDoorHandler(
	live *config.Live,
	recorder activity.Recorder,
	store *workspace.Store,
	mux http.Handler,
) http.Handler {
	ownedRoutes := handlers.RegisteredWorkspaceRouteMiddleware(func(key workspace.WorkspaceKey) (workspace.Workspace, bool) {
		return store.GetWorkspace(key.ProfileID, key.WorkspaceID)
	}, mux)
	pairValidated := handlers.RequireValidWorkspacePairMiddleware(ownedRoutes)
	originGuarded := handlers.BrowserOriginMiddleware(live, pairValidated)
	browserRequests := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isDirectDashboardActivityNavigation(r) {
			pairValidated.ServeHTTP(w, r)
			return
		}
		originGuarded.ServeHTTP(w, r)
	})
	return handlers.WorkspacePairIngressMiddleware(
		handlers.RequestIDMiddleware(
			handlers.ClientIPMiddleware(live, activity.Middleware(
				recorder,
				"server",
				handlers.SecurityHeadersMiddleware(live,
					handlers.LoggingMiddleware(handlers.RateLimitMiddleware(handlers.CorsMiddleware(live, browserRequests))),
				),
			)),
		),
	)
}

// isDirectDashboardActivityNavigation recognizes address-bar navigation to the
// static shell only. The APIs and streams still use the ordinary origin guard.
func isDirectDashboardActivityNavigation(r *http.Request) bool {
	if r.Method != http.MethodGet || r.URL.Path != "/dashboard/activity" || r.URL.EscapedPath() != "/dashboard/activity" {
		return false
	}
	for key := range r.Header {
		if strings.EqualFold(key, "Origin") || strings.EqualFold(key, "Referer") || strings.EqualFold(key, "Upgrade") {
			return false
		}
	}
	exact := func(key, value string) bool {
		values := r.Header.Values(key)
		return len(values) == 1 && values[0] == value
	}
	return exact("Sec-Fetch-Site", "none") && exact("Sec-Fetch-Mode", "navigate") && exact("Sec-Fetch-Dest", "document")
}

// registerFrontDoorMetrics serves the front door's own counters at /metrics,
// including rejections before dispatch and unmatched routes. Instance counters
// are served separately through GET /instances/{id}/metrics.
func registerFrontDoorMetrics(mux *http.ServeMux) {
	for _, route := range routes.FrontDoorLocalRoutes() {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			httpx.JSON(w, http.StatusOK, handlers.DiagnosticsSnapshot(handlers.LayerFrontDoor))
		})
	}
}
