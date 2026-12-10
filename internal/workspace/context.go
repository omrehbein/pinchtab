package workspace

import (
	"context"
	"net/http"
)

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
