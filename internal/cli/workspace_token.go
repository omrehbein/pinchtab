package cli

import "github.com/pinchtab/pinchtab/internal/cli/apiclient"

// WorkspaceTokenFromEnv accepts the legacy name only when it does not conflict.
func WorkspaceTokenFromEnv() (string, error) {
	return apiclient.WorkspaceTokenFromEnv()
}
