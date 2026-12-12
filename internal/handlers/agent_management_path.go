package handlers

import "strings"

// agentManagementPath recognizes only profile-scoped workspace resources.
func agentManagementPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return (len(parts) == 3 || len(parts) == 4) &&
		parts[0] == "profiles" && parts[1] != "" && parts[2] == "workspaces" &&
		(len(parts) == 3 || parts[3] != "")
}
