package server

import (
	"net/http"

	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/handlers"
)

// frontDoorOpenAPIScope describes the forwarded catalogue and the native workspace surface.
const frontDoorOpenAPIScope = "Browser-automation API reachable through the pinchtab server front door; requests are forwarded to the active instance. Native workspace resources: POST and GET /profiles/{profileId}/workspaces, GET /profiles/{profileId}/workspaces/{workspaceId}, and GET /workspace/me. Other orchestrator management routes under /instances/ and /profiles/ are not enumerated in this document."

// frontDoorOpenAPIRoutes is the single source of truth for API-discovery routes
// registered specially on the front door rather than through the route catalogue.
var frontDoorOpenAPIRoutes = []string{
	"GET /openapi.json",
	"GET /help",
}

// registerFrontDoorOpenAPI answers GET /openapi.json and its /help alias on the
// front door, which otherwise fall through to the mux's plain-text 404. It reads
// the live config per request so capability states track a dashboard save, and
// builds the same document the bridge serves from the shared route catalogue —
// one generator, two ports — carrying the scope note.
func registerFrontDoorOpenAPI(mux *http.ServeMux, live *config.Live) {
	serve := func(w http.ResponseWriter, _ *http.Request) {
		(&handlers.Handlers{Config: live.Get()}).ServeOpenAPI(w, frontDoorOpenAPIScope)
	}
	for _, route := range frontDoorOpenAPIRoutes {
		mux.HandleFunc(route, serve)
	}
}
