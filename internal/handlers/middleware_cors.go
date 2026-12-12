package handlers

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/httpx"
)

func CorsMiddleware(live *config.Live, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := live.Get()
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Values("Origin")
		allowedOrigin := corsAllowedOrigin(cfg, r)
		if len(origin) != 0 && allowedOrigin == "" {
			httpx.ErrorCode(w, http.StatusForbidden, "cors_forbidden", "same-origin browser request required", false, nil)
			return
		}
		if allowedOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, "+activity.HeaderPTProfileID+", "+activity.HeaderWorkspaceID)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func corsAllowedOrigin(cfg *config.RuntimeConfig, r *http.Request) string {
	origins := r.Header.Values("Origin")
	if cfg == nil || len(origins) != 1 {
		return ""
	}
	origin := strings.TrimSpace(origins[0])
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || origin != parsed.Scheme+"://"+parsed.Host {
		return ""
	}
	if sameOriginRequest(origin, r, cfg.TrustProxyHeaders) {
		return origin
	}
	return ""
}
