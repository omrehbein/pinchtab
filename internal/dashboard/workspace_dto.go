package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/workspace"
)

// Legacy aliases exist only in transport DTOs, never in the owner model.
type workspaceDTO struct {
	workspace.Workspace
	AgentID string `json:"agentId,omitempty"`
}
type credentialDTO struct {
	workspace.Credential
	AgentID string `json:"agentId,omitempty"`
}

func legacyOwnerID(r *http.Request, id string) string {
	if strings.Contains(r.Pattern, "/profiles/{profileId}/agents") || r.Pattern == "GET /agent/me" {
		return id
	}
	return ""
}
func workspaceResponse(value workspace.Workspace, r *http.Request) workspaceDTO {
	return workspaceDTO{Workspace: value, AgentID: legacyOwnerID(r, value.WorkspaceID)}
}
func requestWorkspaceID(r *http.Request) string {
	if value := r.PathValue("workspaceId"); value != "" {
		return value
	}
	return r.PathValue("agentId")
}
func registrationWorkspaceID(primary json.RawMessage, legacy *string) (string, error) {
	if len(primary) != 0 {
		var value string
		if err := json.Unmarshal(primary, &value); err != nil || strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("workspaceId must be a nonempty string")
		}
		if legacy != nil && value != *legacy {
			return "", fmt.Errorf("workspaceId and agentId must match")
		}
		return value, nil
	}
	if legacy != nil {
		return *legacy, nil
	}
	return "", nil
}
