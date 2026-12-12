package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/authn"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/httpx"
)

var (
	metricRequestsTotal   uint64
	metricRequestsFailed  uint64
	metricRequestLatencyN uint64
	metricRateLimited     uint64
	metricStaleRefRetries uint64
)

const (
	defaultCSP              = "default-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'; form-action 'self'; img-src 'self' data: blob:; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self' ws: wss:"
	strictTransportSecurity = "max-age=31536000"
)

// requestLogLevel maps the answered status onto a severity an operator can route on. Every
// request used to log at Info, so a server returning 500s looked exactly like a healthy one
// to any level-based alert, dashboard or log shipper — `grep level=ERROR` found nothing.
//
// A recorded reason raises the level on its own. Some endpoints answer 200 while
// reporting a failure inside the envelope — a batch or macro run whose steps all
// failed — and keying only on the status made those runs log as healthy traffic.
func requestLogLevel(status int, reasonRecorded bool) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400, reasonRecorded:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

// requestFailed is the one definition of "this request failed" for the recording
// channels: the status, or a reason the handler published beside a success status.
// The producer that wrote the response is the only thing that knows the second
// case, which is why it is a recorded fact rather than something re-derived here.
//
// "A reason was recorded" means EITHER field, matching what RecordFailureReason
// accepts: it publishes when a code or a message is present, so keying this on the
// message alone left a producer that carried only a code recorded on the wire and
// uncounted here.
func requestFailed(sw *httpx.StatusWriter) bool {
	return sw.Code >= 400 || sw.FailureCode != "" || sw.FailureMessage != ""
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &httpx.StatusWriter{ResponseWriter: w, Code: 200, StripFailureHeaders: !IsTrustedInternalProxy(r)}
		next.ServeHTTP(sw, r)
		ms := uint64(time.Since(start).Milliseconds())
		atomic.AddUint64(&metricRequestsTotal, 1)
		atomic.AddUint64(&metricRequestLatencyN, ms)
		if requestFailed(sw) {
			atomic.AddUint64(&metricRequestsFailed, 1)
			recordFailureEvent(FailureEvent{
				Time:      time.Now(),
				RequestID: w.Header().Get(httpx.RequestIDHeader),
				Method:    r.Method,
				Path:      r.URL.Path,
				Status:    sw.Code,
				Type:      "http_error",
				Code:      sw.FailureCode,
				Message:   sw.FailureMessage,
			})
		}
		attrs := []any{
			"requestId", w.Header().Get(httpx.RequestIDHeader),
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.Code,
			"ms", ms,
		}
		if sw.FailureMessage != "" {
			attrs = append(attrs, "code", sw.FailureCode, "error", sw.FailureMessage)
		}
		slog.Log(r.Context(), requestLogLevel(sw.Code, requestFailed(sw)), "request", attrs...)
	})
}

// SecurityHeadersMiddleware and every other middleware here take the publication
// point rather than a config, and resolve it PER REQUEST. A middleware is built
// once at startup and serves for the life of the process, so one that closed over
// the boot *RuntimeConfig would enforce boot values forever: a save publishes a
// new value and never writes the old object. That froze trustProxyHeaders,
// cookieSecure and sessions.dashboard.requireElevation while the dashboard
// reported the save applied.
func SecurityHeadersMiddleware(live *config.Live, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := live.Get()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", defaultCSP)
		trustProxy := cfg != nil && cfg.TrustProxyHeaders
		if authn.RequestIsHTTPS(r, trustProxy) {
			w.Header().Set("Strict-Transport-Security", strictTransportSecurity)
		}
		next.ServeHTTP(w, r)
	})
}

// WorkspacePairMiddleware accepts explicit ownership at local ingress, not client authentication.
// Pair-less requests carry no owner; owned routes must require a workspace key.
func WorkspacePairMiddleware(next http.Handler) http.Handler {
	return WorkspacePairIngressMiddleware(RequireValidWorkspacePairMiddleware(next))
}

type workspacePairIngressKey struct{}

type workspacePairIngress struct {
	key        workspace.WorkspaceKey
	present    bool
	valid      bool
	preference []string
}

// WorkspacePairIngressMiddleware captures the pair and strips reserved headers before activity reads them.
// It neither grants ownership nor rejects requests; compose it with RequireValidWorkspacePairMiddleware.
func WorkspacePairIngressMiddleware(next http.Handler) http.Handler {
	return workspacePairIngressMiddleware(false, next)
}

// BridgeWorkspacePairIngressMiddleware retains only the envelope for verification after registry validation.
func BridgeWorkspacePairIngressMiddleware(next http.Handler) http.Handler {
	return workspacePairIngressMiddleware(true, next)
}

func workspacePairIngressMiddleware(bridge bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, present, valid := workspacePairHeaders(r.Header)
		pair := workspacePairIngress{key: key, present: present, valid: valid}
		if bridge {
			pair.preference = r.Header.Values(workspace.BridgePreferenceHeader)
		}
		stripPinchtabHeaders(r.Header)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), workspacePairIngressKey{}, pair)))
	})
}

// RequireValidWorkspacePairMiddleware applies the captured pair after rate limiting and CORS preflight.
// A missing ingress stage is rejected; a captured request without a pair still carries no owner.
func RequireValidWorkspacePairMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pair, captured := r.Context().Value(workspacePairIngressKey{}).(workspacePairIngress)
		key, present, valid := pair.key, pair.present, captured && pair.valid
		if current, ok := workspace.WorkspaceKeyFromRequest(r); ok && (!present || current != key) {
			valid = false
		}
		if valid && present {
			if owned, ok := workspace.WithWorkspaceKey(r, key); ok {
				activity.EnrichRequest(owned, activity.Update{ProfileID: key.ProfileID, WorkspaceID: key.WorkspaceID})
				next.ServeHTTP(w, owned)
				return
			}
		} else if valid {
			next.ServeHTTP(w, r)
			return
		}
		httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_invalid", "provide one profile ID and one workspace ID", false, nil)
	})
}

// WorkspaceRouteMiddleware runs after pair validation and before dispatch.
// Dashboard routes validate registration; bridge routes validate the bound profile.
func WorkspaceRouteMiddleware(owns func(workspace.WorkspaceKey) bool, next http.Handler) http.Handler {
	return workspaceRouteMiddleware(func(_ http.ResponseWriter, r *http.Request, key workspace.WorkspaceKey) (*http.Request, bool) {
		return r, owns != nil && owns(key)
	}, next)
}

// RegisteredWorkspaceRouteMiddleware marks the pair after front-door registry validation.
func RegisteredWorkspaceRouteMiddleware(lookup func(workspace.WorkspaceKey) (workspace.Workspace, bool), next http.Handler) http.Handler {
	return workspaceRouteMiddleware(func(_ http.ResponseWriter, r *http.Request, key workspace.WorkspaceKey) (*http.Request, bool) {
		if lookup == nil {
			return r, false
		}
		entry, ok := lookup(key)
		if !ok {
			return r, false
		}
		activity.MarkRegisteredWorkspace(r)
		return workspace.WithBrowserPreference(r, entry.Browser), true
	}, next)
}

func BridgeWorkspaceRouteMiddleware(owns func(workspace.WorkspaceKey) bool, preferenceKey *workspace.BridgePreferenceKey, next http.Handler) http.Handler {
	return workspaceRouteMiddleware(func(w http.ResponseWriter, r *http.Request, owner workspace.WorkspaceKey) (*http.Request, bool) {
		if owns == nil || !owns(owner) {
			return r, false
		}
		pair, _ := r.Context().Value(workspacePairIngressKey{}).(workspacePairIngress)
		browser, hop := preferenceKey.ReadEnvelope(r, owner, r.Header.Get(httpx.RequestIDHeader), pair.preference)
		return hop.BindDispatch(workspace.WithBrowserPreference(r, browser), w.Header()), true
	}, next)
}

func workspaceRouteMiddleware(validate func(http.ResponseWriter, *http.Request, workspace.WorkspaceKey) (*http.Request, bool), next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, owned := workspace.WorkspaceKeyFromRequest(r)
		if IsGlobalWorkspaceRoute(r.Method, r.URL.Path) {
			if owned {
				httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_unexpected", "global route does not accept a workspace pair", false, nil)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if !owned {
			httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_required", "profileId and workspaceId are required", false, nil)
			return
		}
		r, owned = validate(w, r, key)
		if !owned {
			httpx.ErrorCode(w, http.StatusNotFound, "workspace_not_found", "workspace not found", false, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func IsGlobalWorkspaceRoute(method, path string) bool {
	switch method {
	case http.MethodGet, http.MethodHead:
		switch path {
		case "/", "/dashboard", "/dashboard/monitoring", "/dashboard/activity", "/dashboard/profiles", "/dashboard/agents", "/dashboard/settings", "/dashboard/favicon.png", "/health", "/health/background", "/help", "/openapi.json", "/metrics", "/api/metrics", "/api/config", "/api/events", "/profiles":
			return true
		}
		if strings.HasPrefix(path, "/dashboard/assets/") {
			return true
		}
	case http.MethodPost:
		switch path {
		case "/profiles", "/shutdown":
			return true
		}
	case http.MethodPut:
		if path == "/api/config" {
			return true
		}
	}
	parts := strings.Split(path, "/")
	if len(parts) < 4 || parts[1] != "profiles" || parts[2] == "" || parts[3] != "workspaces" {
		return false
	}
	return (len(parts) == 4 && (method == http.MethodGet || method == http.MethodPost)) ||
		(len(parts) == 5 && parts[4] != "" && method == http.MethodGet)
}

func BrowserOriginMiddleware(live *config.Live, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := live.Get()
		if (isWebSocketUpgrade(r) || r.Header.Get("Origin") != "" || r.Header.Get("Referer") != "" || r.Header.Get("Sec-Fetch-Site") != "") &&
			!cookieOriginAllowed(r, cfg != nil && cfg.TrustProxyHeaders) {
			httpx.ErrorCode(w, http.StatusForbidden, "origin_forbidden", "same-origin browser request required", false, map[string]any{"sameOriginRequired": true})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// StripInternalHeadersMiddleware strips reserved PinchTab headers without
// capturing workspace ownership. Workspace ingress uses
// WorkspacePairIngressMiddleware to capture the explicit pair before stripping.
func StripInternalHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stripPinchtabHeaders(r.Header)
		next.ServeHTTP(w, r)
	})
}

func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get(httpx.RequestIDHeader)
		if !usableRequestID(rid) {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			rid = hex.EncodeToString(b)
		}
		w.Header().Set(httpx.RequestIDHeader, rid)
		r.Header.Set(httpx.RequestIDHeader, rid)
		next.ServeHTTP(w, r)
	})
}

// maxRequestIDLen bounds an inbound correlation id. A UUID is 36 characters and
// a W3C traceparent 55, so this leaves room for every id a real client sends
// while keeping the header out of the "arbitrary payload" class — the server
// accepts 256 KiB of headers, and this value is copied into every audit and
// access log line for the request, into the dashboard activity stream, and onto
// the proxied hop.
const maxRequestIDLen = 128

// usableRequestID reports whether an inbound X-Request-Id may be adopted as this
// request's correlation id. Honouring a client's id is deliberate — it is what
// makes one request findable in the outer log and the instance log alike — but
// the id is adopted only when it is shaped like one. Anything else is replaced
// by a generated id rather than refused, because the correlation id is not
// something a request should fail on.
func usableRequestID(rid string) bool {
	if rid == "" || len(rid) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(rid); i++ {
		c := rid[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '-', c == '_', c == '.', c == ':':
		default:
			return false
		}
	}
	return true
}
