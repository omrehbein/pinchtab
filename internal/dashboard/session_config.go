package dashboard

import (
	"path/filepath"

	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/pinchtab/pinchtab/internal/config"
)

// Workspace pairs are stored separately from legacy credential files.
const agentSessionStateFile = "workspace-pairs.json"

// WorkspaceConfig maps the runtime config onto the agent session store's
// settings. persistPath is passed in rather than rebuilt from StateDir: the
// store's config is replaced wholesale, so recomputing it would relocate live
// sessions mid-run if server.stateDir were edited.
func WorkspaceConfig(runtime *config.RuntimeConfig, persistPath string) workspace.Config {
	if runtime == nil {
		return workspace.Config{PersistPath: persistPath}
	}
	return workspace.Config{Enabled: runtime.Workspaces.Enabled, Mode: runtime.Workspaces.Mode, PersistPath: persistPath}
}

// WorkspaceStatePath is where the agent session store persists at boot.
func WorkspaceStatePath(runtime *config.RuntimeConfig) string {
	if runtime == nil {
		return ""
	}
	return filepath.Join(runtime.StateDir, agentSessionStateFile)
}
