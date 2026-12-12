package dashboard

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// WorkspaceAPI manages profile-scoped workspace resources.
type WorkspaceAPI struct {
	store             *workspace.Store
	browsersAvailable []string
	profileExists     func(string) bool
}

func NewWorkspaceAPI(store *workspace.Store, browsersAvailable []string) *WorkspaceAPI {
	return &WorkspaceAPI{store: store, browsersAvailable: browsersAvailable}
}
func (a *WorkspaceAPI) SetProfileExists(source func(string) bool) {
	if a != nil {
		a.profileExists = source
	}
}

func (a *WorkspaceAPI) RegisterHandlers(mux *http.ServeMux) {
	if a == nil || a.store == nil || !a.store.Enabled() {
		return
	}
	for _, pattern := range workspace.RoutePatterns() {
		if handler := a.handlerFor(pattern); handler != nil {
			mux.HandleFunc(pattern, a.whileEnabled(handler))
		}
	}
}
func (a *WorkspaceAPI) whileEnabled(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.store.Enabled() {
			httpx.ErrorCode(w, http.StatusNotFound, workspace.CodeDisabled, workspace.MsgDisabled, false, nil)
			return
		}
		next(w, r)
	}
}
func (a *WorkspaceAPI) handlerFor(pattern string) http.HandlerFunc {
	switch pattern {
	case "POST /profiles/{profileId}/workspaces":
		return a.handleRegister
	case "GET /profiles/{profileId}/workspaces":
		return a.handleList
	case "GET /profiles/{profileId}/workspaces/{workspaceId}":
		return a.handleGet
	case "GET /workspace/me":
		return a.handleMe
	default:
		return nil
	}
}

func (a *WorkspaceAPI) validateProfile(w http.ResponseWriter, profileID string) bool {
	if strings.TrimSpace(profileID) == "" || a.profileExists == nil || !a.profileExists(profileID) {
		httpx.ErrorCode(w, http.StatusNotFound, "profile_not_found", "profile not found", false, nil)
		return false
	}
	return true
}
func (a *WorkspaceAPI) handleRegister(w http.ResponseWriter, r *http.Request) {
	profileID := r.PathValue("profileId")
	if !a.validateProfile(w, profileID) {
		return
	}
	var req struct {
		WorkspaceID string `json:"workspaceId"`
		Label       string `json:"label"`
		Browser     string `json:"browser"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		httpx.ErrorCode(w, http.StatusBadRequest, "bad_request", "invalid workspace registration", false, nil)
		return
	}
	if strings.TrimSpace(req.WorkspaceID) == "" {
		httpx.ErrorCode(w, http.StatusBadRequest, "missing_workspace_id", "workspaceId is required", false, nil)
		return
	}
	if req.Browser != "" {
		if _, err := config.ParseBrowser(req.Browser, a.browsersAvailable); err != nil {
			httpx.ErrorCode(w, http.StatusBadRequest, "invalid_browser", err.Error(), false, nil)
			return
		}
	}
	identity, created, err := a.store.Register(profileID, req.WorkspaceID, req.Label, req.Browser)
	if err != nil {
		httpx.ErrorCode(w, http.StatusInternalServerError, "register_failed", "failed to register workspace", false, nil)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, workspaceDTO{Workspace: identity})
}
func (a *WorkspaceAPI) handleList(w http.ResponseWriter, r *http.Request) {
	profileID := r.PathValue("profileId")
	if !a.validateProfile(w, profileID) {
		return
	}
	items := []workspaceDTO{}
	for _, item := range a.store.ListWorkspaces(profileID) {
		items = append(items, workspaceDTO{Workspace: item})
	}
	httpx.JSON(w, http.StatusOK, items)
}
func (a *WorkspaceAPI) handleGet(w http.ResponseWriter, r *http.Request) {
	key := workspace.WorkspaceKey{ProfileID: r.PathValue("profileId"), WorkspaceID: r.PathValue("workspaceId")}
	if !a.validateProfile(w, key.ProfileID) {
		return
	}
	if strings.TrimSpace(key.WorkspaceID) == "" {
		httpx.ErrorCode(w, http.StatusNotFound, "workspace_not_found", "workspace not found", false, nil)
		return
	}
	a.writeWorkspace(w, key)
}
func (a *WorkspaceAPI) handleMe(w http.ResponseWriter, r *http.Request) {
	key, ok := workspace.WorkspaceKeyFromRequest(r)
	if !ok {
		httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_required", "profileId and workspaceId are required", false, nil)
		return
	}
	if !a.validateProfile(w, key.ProfileID) {
		return
	}
	a.writeWorkspace(w, key)
}
func (a *WorkspaceAPI) writeWorkspace(w http.ResponseWriter, key workspace.WorkspaceKey) {
	identity, ok := a.store.GetWorkspace(key.ProfileID, key.WorkspaceID)
	if !ok {
		httpx.ErrorCode(w, http.StatusNotFound, "workspace_not_found", "workspace not found", false, nil)
		return
	}
	httpx.JSON(w, http.StatusOK, workspaceDTO{Workspace: identity})
}
