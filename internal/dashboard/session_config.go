package dashboard

import (
	"path/filepath"

	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/pinchtab/pinchtab/internal/browsersession"
	"github.com/pinchtab/pinchtab/internal/config"
)

const dashboardSessionStateFile = "dashboard-auth-sessions.json"

// Keep the established path so existing credentials are imported without moving data.
const agentSessionStateFile = "sessions.json"

func BrowserSessionConfig(runtime *config.RuntimeConfig) browsersession.Config {
	if runtime == nil {
		return browsersession.Config{}
	}
	return browserSessionConfig(runtime, filepath.Join(runtime.StateDir, dashboardSessionStateFile))
}

func browserSessionConfig(runtime *config.RuntimeConfig, persistPath string) browsersession.Config {
	return browsersession.Config{
		IdleTimeout:                   runtime.Sessions.Dashboard.IdleTimeout,
		MaxLifetime:                   runtime.Sessions.Dashboard.MaxLifetime,
		ElevationWindow:               runtime.Sessions.Dashboard.ElevationWindow,
		Persist:                       runtime.Sessions.Dashboard.Persist,
		PersistPath:                   persistPath,
		PersistElevationAcrossRestart: runtime.Sessions.Dashboard.PersistElevationAcrossRestart,
	}
}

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
