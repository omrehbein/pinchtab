package workspace

import (
	"context"
	"net/http"
	"strings"
)

type workspaceKeyContextKey struct{}

// WithWorkspaceKey stores a validated workspace pair on the request context.
// It returns nil and false when the request or pair is invalid.
func WithWorkspaceKey(r *http.Request, key WorkspaceKey) (*http.Request, bool) {
	if r == nil || !validWorkspaceKey(key) {
		return nil, false
	}
	return r.WithContext(context.WithValue(r.Context(), workspaceKeyContextKey{}, key)), true
}

// WorkspaceKeyFromRequest returns only the validated pair stored on the request context.
func WorkspaceKeyFromRequest(r *http.Request) (WorkspaceKey, bool) {
	if r != nil {
		if key, ok := r.Context().Value(workspaceKeyContextKey{}).(WorkspaceKey); ok && validWorkspaceKey(key) {
			return key, true
		}
	}
	return WorkspaceKey{}, false
}

func validWorkspaceKey(key WorkspaceKey) bool {
	return strings.TrimSpace(key.ProfileID) != "" && strings.TrimSpace(key.WorkspaceID) != ""
}

type contextKey struct{}

// WithCredential stores an authenticated credential on the request context.
func WithCredential(r *http.Request, sess *Credential) *http.Request {
	if r == nil || sess == nil {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), contextKey{}, sess))
}

// FromRequest returns the authenticated credential stored on the request context.
func FromRequest(r *http.Request) (*Credential, bool) {
	if r == nil {
		return nil, false
	}
	sess, ok := r.Context().Value(contextKey{}).(*Credential)
	return sess, ok && sess != nil
}
