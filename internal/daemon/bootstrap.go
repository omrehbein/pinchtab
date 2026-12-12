package daemon

import (
	"os"

	"github.com/pinchtab/pinchtab/internal/config"
)

type ConfigBootstrapStatus string

const (
	ConfigCreated  ConfigBootstrapStatus = "created"
	ConfigVerified ConfigBootstrapStatus = "verified"
)

func EnsureConfig(port int) (string, *config.FileConfig, ConfigBootstrapStatus, error) {
	if err := validateInstallationPort(port); err != nil {
		return "", nil, "", err
	}
	fileCfg, configPath, err := config.LoadFileConfig()
	if err != nil {
		return "", nil, "", err
	}
	if fileExists(configPath) {
		return configPath, fileCfg, ConfigVerified, nil
	}
	if err := config.SaveFileConfig(fileCfg, configPath); err != nil {
		return "", nil, "", err
	}
	return configPath, fileCfg, ConfigCreated, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
