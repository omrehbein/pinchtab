package server

import (
	"net/http"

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
	return handlers.WorkspacePairIngressMiddleware(
		handlers.RequestIDMiddleware(
			handlers.ClientIPMiddleware(live, activity.Middleware(
				recorder,
				"server",
				handlers.SecurityHeadersMiddleware(live,
					handlers.LoggingMiddleware(handlers.RateLimitMiddleware(handlers.CorsMiddleware(live, handlers.BrowserOriginMiddleware(live, handlers.RequireValidWorkspacePairMiddleware(ownedRoutes))))),
				),
			)),
		),
	)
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
