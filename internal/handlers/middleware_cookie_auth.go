package handlers

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/pinchtab/pinchtab/internal/authn"
)

func cookieOriginAllowed(r *http.Request, trustProxy bool) bool {
	if isWebSocketUpgrade(r) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		return origin != "" && sameOriginRequest(origin, r, trustProxy)
	}

	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return sameOriginRequest(origin, r, trustProxy)
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		return sameOriginRequest(referer, r, trustProxy)
	}
	return false
}

func sameOriginRequest(origin string, r *http.Request, trustProxy ...bool) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	trust := len(trustProxy) > 0 && trustProxy[0]
	return strings.EqualFold(parsed.Scheme, authn.RequestScheme(r, trust)) && strings.EqualFold(parsed.Host, authn.RequestHost(r, trust))
}

func isWebSocketUpgrade(r *http.Request) bool {
	if r == nil {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return false
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}
