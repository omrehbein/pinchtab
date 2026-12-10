package handlers

import "strings"

// agentManagementPath recognizes only profile-scoped identity and credential routes.
func agentManagementPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 3 || parts[0] != "profiles" || parts[1] == "" || (parts[2] != "agents" && parts[2] != "workspaces") {
		return false
	}
	switch len(parts) {
	case 3:
		return true
	case 4:
		return parts[3] != ""
	case 5:
		return parts[3] != "" && parts[4] == "credentials"
	case 7:
		return parts[3] != "" && parts[4] == "credentials" && parts[5] != "" && parts[6] == "revoke"
	default:
		return false
	}
}
