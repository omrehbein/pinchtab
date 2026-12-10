package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// WorkspaceOwner resolves ownership only from authenticated access or a verified internal hop.
// The legacy owner header is accepted only at this trusted transport boundary.
func WorkspaceOwner(r *http.Request) (workspace.WorkspaceKey, bool) {
	if credential, ok := workspace.FromRequest(r); ok && credential != nil {
		owner := workspace.WorkspaceKey{ProfileID: credential.ProfileID, WorkspaceID: credential.WorkspaceID}
		return owner, owner.ProfileID != "" && owner.WorkspaceID != ""
	}
	if !IsTrustedInternalProxy(r) {
		return workspace.WorkspaceKey{}, false
	}
	owner := workspace.WorkspaceKey{ProfileID: r.Header.Get(activity.HeaderPTProfileID), WorkspaceID: r.Header.Get(activity.HeaderWorkspaceID)}
	legacy := r.Header.Get(activity.HeaderPTAgentID)
	if owner.WorkspaceID == "" {
		owner.WorkspaceID = legacy
	} else if legacy != "" && legacy != owner.WorkspaceID {
		return workspace.WorkspaceKey{}, false
	}
	return owner, strings.TrimSpace(owner.ProfileID) != "" && strings.TrimSpace(owner.WorkspaceID) != ""
}

// workspaceOwnerString is a collision-safe adapter for the bridge's existing string scope.
func workspaceOwnerString(owner workspace.WorkspaceKey) string {
	value, _ := json.Marshal([2]string{owner.ProfileID, owner.WorkspaceID})
	return string(value)
}
