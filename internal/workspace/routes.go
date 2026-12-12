package workspace

import "slices"

// routePatterns defines the shared mux patterns for workspace resources. The dashboard
// registers the live handlers, and the server uses the same patterns to register refusals
// when workspaces are disabled or unavailable in bridge mode.
var routePatterns = []string{
	"POST /profiles/{profileId}/workspaces",
	"GET /profiles/{profileId}/workspaces",
	"GET /profiles/{profileId}/workspaces/{workspaceId}",
	"GET /workspace/me",
}

// RoutePatterns returns the family's mux patterns. The copy is deliberate: a caller that
// mutated the slice would silently unmount a route in one mode only.
func RoutePatterns() []string {
	return slices.Clone(routePatterns)
}

// The workspace API and the server share this code and message for disabled workspaces.
const (
	CodeDisabled = "workspaces_disabled"
	MsgDisabled  = "workspaces are not enabled on this server"

	SettingEnabled = "workspaces.enabled"
	SettingMode    = "workspaces.mode"
)
