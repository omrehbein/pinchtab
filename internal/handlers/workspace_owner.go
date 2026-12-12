package handlers

import (
	"net/http"

	"github.com/pinchtab/pinchtab/internal/workspace"
)

// WorkspaceOwner resolves ownership from the workspace context.
func WorkspaceOwner(r *http.Request) (workspace.WorkspaceKey, bool) {
	return workspace.WorkspaceKeyFromRequest(r)
}
