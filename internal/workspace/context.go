package workspace

import (
	"context"
	"net/http"
	"strings"
	"sync"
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

type actionDispatchContextKey struct{}

func withActionDispatch(ctx context.Context, mark func()) context.Context {
	return context.WithValue(ctx, actionDispatchContextKey{}, sync.OnceFunc(mark))
}

// CarryActionDispatch copies the request marker to a browser tab context without
// changing the tab context's cancellation or lifetime.
func CarryActionDispatch(dst, request context.Context) context.Context {
	if mark, ok := request.Value(actionDispatchContextKey{}).(func()); ok {
		return context.WithValue(dst, actionDispatchContextKey{}, mark)
	}
	return dst
}

// MarkActionDispatch records entry into the selected executor, not its result.
func MarkActionDispatch(ctx context.Context) {
	if mark, ok := ctx.Value(actionDispatchContextKey{}).(func()); ok {
		mark()
	}
}

type browserPreferenceContextKey struct{}

// WithBrowserPreference carries the registry's preference, not an explicit browser argument.
func WithBrowserPreference(r *http.Request, browser string) *http.Request {
	if browser == "" {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), browserPreferenceContextKey{}, browser))
}

func BrowserPreferenceFromRequest(r *http.Request) string {
	if browser, ok := r.Context().Value(browserPreferenceContextKey{}).(string); ok {
		return browser
	}
	if sess, ok := FromRequest(r); ok {
		return sess.Browser
	}
	return ""
}

type contextKey struct{}

// FromRequest returns the authenticated credential stored on the request context.
func FromRequest(r *http.Request) (*Credential, bool) {
	if r == nil {
		return nil, false
	}
	sess, ok := r.Context().Value(contextKey{}).(*Credential)
	return sess, ok && sess != nil
}
