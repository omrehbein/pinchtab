package main

import "github.com/pinchtab/pinchtab/internal/config"

func loadConfig() *config.RuntimeConfig {
	return config.Load()
}

// loadConfigDeferringDiagnostics is loadConfig for the commands that resolve a log
// level: the returned diagnostics stay unemitted until resolveLogLevel has run,
// so a debug level asked for in the config file can show the load of that file.
// The caller must pass them to config.EmitLoadDiagnostics.
func loadConfigDeferringDiagnostics() (*config.RuntimeConfig, []config.LoadDiagnostic) {
	return config.LoadDeferringDiagnostics()
}

func loadLocalConfig() *config.RuntimeConfig {
	return config.Load()
}
