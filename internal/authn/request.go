package authn

import "net/http"

// ClientIP returns the client IP for audit and rate-limiting decisions: the
// value ResolveClientIP put on the request context, or the immediate peer
// address when nothing resolved one.
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if resolved, ok := r.Context().Value(clientIPKey{}).(resolvedClientIP); ok {
		return resolved.value
	}
	return peerIP(r)
}
