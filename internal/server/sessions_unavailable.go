package server

import (
	"net/http"

	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/remedy"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// Keep the refusal codes consumed by the workspace CLI.
const (
	CodeSessionsUnavailableInBridgeMode = "sessions_unavailable_bridge_mode"
	CodeSessionsDisabled                = workspace.CodeDisabled
)

// registerWorkspacesUnavailable mounts coded refusals only on workspace resource routes.
func registerWorkspacesUnavailable(mux *http.ServeMux, code, message string, details map[string]any) {
	handler := func(w http.ResponseWriter, _ *http.Request) {
		httpx.ErrorCode(w, http.StatusNotFound, code, message, false, details)
	}
	for _, pattern := range workspace.RoutePatterns() {
		switch pattern {
		case "POST /profiles/{profileId}/workspaces",
			"GET /profiles/{profileId}/workspaces",
			"GET /profiles/{profileId}/workspaces/{workspaceId}",
			"GET /workspace/me":
			mux.HandleFunc(pattern, handler)
		}
	}
}

// RegisterSessionsUnavailableInBridgeMode refuses workspace resource routes in bridge mode.
func RegisterSessionsUnavailableInBridgeMode(mux *http.ServeMux) {
	registerWorkspacesUnavailable(mux, CodeSessionsUnavailableInBridgeMode, "workspaces are unavailable in bridge mode",
		remedy.Details("use the full PinchTab server on its configured loopback port", remedy.None))
}

// RegisterSessionsDisabled refuses workspace resource routes when the server has no enabled workspace store.
func RegisterSessionsDisabled(mux *http.ServeMux) {
	registerWorkspacesUnavailable(mux, CodeSessionsDisabled, workspace.MsgDisabled, nil)
}
