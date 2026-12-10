package workspace

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Workspace is the profile-scoped owner of browser tabs, independent of credentials.
type Workspace struct {
	ProfileID   string    `json:"profileId"`
	WorkspaceID string    `json:"workspaceId"`
	Label       string    `json:"label,omitempty"`
	Browser     string    `json:"browser,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	Status      string    `json:"status"`
}

type WorkspaceKey struct{ ProfileID, WorkspaceID string }

// Register creates one identity per profile and agent. Repeated registration preserves it.
func (s *Store) Register(profileID, workspaceID, label, browser string) (Workspace, bool, error) {
	if s == nil || strings.TrimSpace(profileID) == "" || strings.TrimSpace(workspaceID) == "" {
		return Workspace{}, false, fmt.Errorf("profileId and agentId are required")
	}
	s.mu.Lock()
	key := WorkspaceKey{profileID, workspaceID}
	if current, ok := s.workspaces[key]; ok {
		s.mu.Unlock()
		return current, false, nil
	}
	identity := Workspace{ProfileID: profileID, WorkspaceID: workspaceID, Label: strings.TrimSpace(label), Browser: strings.TrimSpace(browser), CreatedAt: s.now().UTC(), Status: StatusActive}
	s.workspaces[key] = identity
	job, persist := s.snapshotLocked()
	s.mu.Unlock()
	if persist {
		s.writeSnapshot(job)
	}
	return identity, true, nil
}

func (s *Store) GetWorkspace(profileID, workspaceID string) (Workspace, bool) {
	if s == nil {
		return Workspace{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	identity, ok := s.workspaces[WorkspaceKey{profileID, workspaceID}]
	return identity, ok
}

func (s *Store) ListWorkspaces(profileID string) []Workspace {
	identities := []Workspace{}
	if s == nil {
		return identities
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, identity := range s.workspaces {
		if key.ProfileID == profileID {
			identities = append(identities, identity)
		}
	}
	sort.Slice(identities, func(i, j int) bool { return identities[i].WorkspaceID < identities[j].WorkspaceID })
	return identities
}

// IssueCredential authenticates an existing identity without changing its tab ownership.
func (s *Store) IssueCredential(profileID, workspaceID string) (string, string, error) {
	identity, ok := s.GetWorkspace(profileID, workspaceID)
	if !ok {
		return "", "", fmt.Errorf("agent not found")
	}
	return s.Create(identity.WorkspaceID, identity.ProfileID, identity.Label, identity.Browser)
}
