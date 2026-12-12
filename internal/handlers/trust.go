package handlers

import (
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/api/types"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// IsTrustedInternalProxy is retained for request logging; inbound headers cannot establish trust.
func IsTrustedInternalProxy(_ *http.Request) bool { return false }

// workspacePairHeaders reads exactly one value for each ownership header.
// A comma is rejected because intermediaries can combine duplicate fields.
func workspacePairHeaders(h http.Header) (key workspace.WorkspaceKey, present, valid bool) {
	var profiles, workspaces int
	valid = true
	for name, values := range h {
		switch {
		case strings.EqualFold(name, activity.HeaderPTAgentID):
			present, valid = true, false
		case strings.EqualFold(name, activity.HeaderPTProfileID):
			present = true
			profiles++
			if len(values) == 1 {
				key.ProfileID = values[0]
			} else {
				valid = false
			}
		case strings.EqualFold(name, activity.HeaderWorkspaceID):
			present = true
			workspaces++
			if len(values) == 1 {
				key.WorkspaceID = values[0]
			} else {
				valid = false
			}
		}
	}
	if !present {
		return key, false, true
	}
	return key, true, valid && profiles == 1 && workspaces == 1 &&
		validWorkspacePairHeaderValue(key.ProfileID) && validWorkspacePairHeaderValue(key.WorkspaceID)
}

func validWorkspacePairHeaderValue(value string) bool {
	return value != "" && value == strings.TrimSpace(value) && !strings.ContainsAny(value, ",\r\n")
}

func stripPinchtabHeaders(h http.Header) {
	for name := range h {
		if strings.EqualFold(name, activity.HeaderWorkspaceID) ||
			strings.HasPrefix(http.CanonicalHeaderKey(name), types.HeaderPrefix) {
			delete(h, name)
		}
	}
}
