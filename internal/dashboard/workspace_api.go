package dashboard

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/authn"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/remedy"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// WorkspaceAPI manages profile-scoped identities and their authentication credentials.
type WorkspaceAPI struct {
	store             *workspace.Store
	browsersAvailable []string
	principalTabIDs   func(string, string) []string
	profileExists     func(string) bool
}

func NewWorkspaceAPI(store *workspace.Store, browsersAvailable []string) *WorkspaceAPI {
	return &WorkspaceAPI{store: store, browsersAvailable: browsersAvailable}
}
func (a *WorkspaceAPI) SetPrincipalTabSource(source func(string, string) []string) {
	if a != nil {
		a.principalTabIDs = source
	}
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
		mux.HandleFunc(pattern, a.whileEnabled(a.handlerFor(pattern)))
	}
}
func (a *WorkspaceAPI) whileEnabled(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.store.Enabled() {
			hint, action := workspace.DisabledGuidance(a.store.DisabledBy(), true)
			httpx.ErrorCode(w, http.StatusNotFound, workspace.CodeDisabled, workspace.MsgDisabled, false, remedy.Details(hint, action))
			return
		}
		next(w, r)
	}
}
func (a *WorkspaceAPI) handlerFor(pattern string) http.HandlerFunc {
	pattern = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(pattern, "/workspaces", "/agents"), "{workspaceId}", "{agentId}"), "/workspace/me", "/agent/me")
	switch pattern {
	case "POST /profiles/{profileId}/agents":
		return a.handleRegister
	case "GET /profiles/{profileId}/agents":
		return a.handleList
	case "GET /profiles/{profileId}/agents/{agentId}":
		return a.handleGet
	case "POST /profiles/{profileId}/agents/{agentId}/credentials":
		return a.handleIssueCredential
	case "GET /profiles/{profileId}/agents/{agentId}/credentials":
		return a.handleListCredentials
	case "POST /profiles/{profileId}/agents/{agentId}/credentials/{credentialId}/revoke":
		return a.handleRevokeCredential
	case "GET /agent/me":
		return a.handleMe
	default:
		panic("unhandled agent route: " + pattern)
	}
}

// Management requires the server credential or the authenticated dashboard, never an agent-supplied identity.
func (a *WorkspaceAPI) authorizeManagement(w http.ResponseWriter, r *http.Request) bool {
	method := authn.CredentialsFromRequest(r).Method
	if method != authn.MethodHeader && method != authn.MethodCookie {
		httpx.ErrorCode(w, http.StatusForbidden, "agent_management_forbidden", "agent management requires server authentication", false, nil)
		return false
	}
	profileID := r.PathValue("profileId")
	if a.profileExists == nil || !a.profileExists(profileID) {
		httpx.ErrorCode(w, http.StatusNotFound, "profile_not_found", "profile not found", false, nil)
		return false
	}
	return true
}
func (a *WorkspaceAPI) managedWorkspace(w http.ResponseWriter, r *http.Request) (workspace.Workspace, bool) {
	if !a.authorizeManagement(w, r) {
		return workspace.Workspace{}, false
	}
	identity, ok := a.store.GetWorkspace(r.PathValue("profileId"), requestWorkspaceID(r))
	if !ok {
		httpx.ErrorCode(w, http.StatusNotFound, "agent_not_found", "agent not found in this profile", false, nil)
	}
	return identity, ok
}
func (a *WorkspaceAPI) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !a.authorizeManagement(w, r) {
		return
	}
	var req struct {
		WorkspaceID json.RawMessage `json:"workspaceId"`
		AgentID     *string         `json:"agentId"`
		Label       string          `json:"label"`
		Browser     string          `json:"browser"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		httpx.ErrorCode(w, 400, "bad_request", "invalid agent registration", false, nil)
		return
	}
	ownerID, err := registrationWorkspaceID(req.WorkspaceID, req.AgentID)
	if err != nil {
		httpx.ErrorCode(w, 400, "conflicting_workspace_id", err.Error(), false, nil)
		return
	}
	if strings.TrimSpace(ownerID) == "" {
		httpx.ErrorCode(w, 400, "missing_agent_id", "agentId is required", false, nil)
		return
	}
	if req.Browser != "" {
		if _, err := config.ParseBrowser(req.Browser, a.browsersAvailable); err != nil {
			httpx.ErrorCode(w, 400, "invalid_browser", err.Error(), false, nil)
			return
		}
	}
	identity, created, err := a.store.Register(r.PathValue("profileId"), ownerID, req.Label, req.Browser)
	if err != nil {
		httpx.ErrorCode(w, 500, "register_failed", "failed to register agent", false, nil)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, workspaceResponse(identity, r))
}
func (a *WorkspaceAPI) handleList(w http.ResponseWriter, r *http.Request) {
	if !a.authorizeManagement(w, r) {
		return
	}
	items := []workspaceDTO{}
	for _, item := range a.store.ListWorkspaces(r.PathValue("profileId")) {
		items = append(items, workspaceResponse(item, r))
	}
	httpx.JSON(w, 200, items)
}
func (a *WorkspaceAPI) handleGet(w http.ResponseWriter, r *http.Request) {
	identity, ok := a.managedWorkspace(w, r)
	if !ok {
		return
	}
	httpx.JSON(w, 200, workspaceResponse(identity, r))
}
func (a *WorkspaceAPI) handleIssueCredential(w http.ResponseWriter, r *http.Request) {
	identity, ok := a.managedWorkspace(w, r)
	if !ok {
		return
	}
	id, token, err := a.store.IssueCredential(identity.ProfileID, identity.WorkspaceID)
	if err != nil {
		httpx.ErrorCode(w, 500, "credential_issue_failed", "failed to issue agent credential", false, nil)
		return
	}
	credential, _ := a.store.Get(id)
	httpx.JSON(w, 201, struct {
		credentialDTO
		Token string `json:"token"`
	}{credentialDTO{Credential: *credential, AgentID: legacyOwnerID(r, identity.WorkspaceID)}, token})
}
func (a *WorkspaceAPI) handleListCredentials(w http.ResponseWriter, r *http.Request) {
	identity, ok := a.managedWorkspace(w, r)
	if !ok {
		return
	}
	credentials := []credentialDTO{}
	for _, credential := range a.store.List() {
		if credential.ProfileID == identity.ProfileID && credential.WorkspaceID == identity.WorkspaceID {
			credentials = append(credentials, credentialDTO{Credential: credential, AgentID: legacyOwnerID(r, credential.WorkspaceID)})
		}
	}
	httpx.JSON(w, 200, credentials)
}
func (a *WorkspaceAPI) handleRevokeCredential(w http.ResponseWriter, r *http.Request) {
	identity, ok := a.managedWorkspace(w, r)
	if !ok {
		return
	}
	id := r.PathValue("credentialId")
	credential, ok := a.store.Get(id)
	if !ok || credential.ProfileID != identity.ProfileID || credential.WorkspaceID != identity.WorkspaceID {
		httpx.ErrorCode(w, 404, "credential_not_found", "credential not found for this agent", false, nil)
		return
	}
	if !a.store.Revoke(id) {
		httpx.ErrorCode(w, 404, "credential_not_found", "credential not found for this agent", false, nil)
		return
	}
	remaining := []string{}
	if a.principalTabIDs != nil {
		remaining = append(remaining, a.principalTabIDs(identity.ProfileID, identity.WorkspaceID)...)
	}
	httpx.JSON(w, 200, map[string]any{"status": "ok", "credentialId": id, "remainingTabIds": remaining})
}
func (a *WorkspaceAPI) handleMe(w http.ResponseWriter, r *http.Request) {
	credential, ok := workspace.FromRequest(r)
	if authn.CredentialsFromRequest(r).Method != authn.MethodWorkspace || !ok {
		httpx.ErrorCode(w, 401, "agent_auth_required", "agent authentication required", false, nil)
		return
	}
	identity, ok := a.store.GetWorkspace(credential.ProfileID, credential.WorkspaceID)
	if !ok {
		httpx.ErrorCode(w, 401, "invalid_agent_credential", "agent identity is unavailable", false, nil)
		return
	}
	httpx.JSON(w, 200, struct {
		workspaceDTO
		CredentialID string `json:"credentialId"`
	}{workspaceResponse(identity, r), credential.ID})
}
