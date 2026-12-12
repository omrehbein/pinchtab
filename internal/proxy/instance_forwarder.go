// Package proxy forwards managed-instance traffic through the standard reverse proxy.
package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/api/types"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

type InstanceForwardOptions struct {
	Transport           http.RoundTripper
	AllowedURL          func(*url.URL) bool
	RequestHeaders      http.Header // Legacy ForwardToInstance only.
	BridgePreferenceKey func() *workspace.BridgePreferenceKey
	OnResponseHeaders   func(*http.Request, *http.Response)
	OnResponseBody      func(*http.Request, []byte) []byte
}

// ForwardToInstance keeps legacy headers until both ends of the hop switch together.
func ForwardToInstance(w http.ResponseWriter, request *http.Request, targetURL *url.URL, options InstanceForwardOptions) {
	if _, owned := workspace.WorkspaceKeyFromRequest(request); owned {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("workspace request requires workspace forwarding"))
		return
	}
	forwardToInstance(w, request, targetURL, options, nil)
}

// ForwardWorkspaceToInstance forwards an already authorized workspace operation.
// The pair selects the workspace; the caller must independently validate the destination.
func ForwardWorkspaceToInstance(w http.ResponseWriter, request *http.Request, targetURL *url.URL, options InstanceForwardOptions) {
	key, ok := workspace.WorkspaceKeyFromRequest(request)
	if !ok {
		httpx.ErrorCode(w, http.StatusBadRequest, "workspace_pair_required", "profileId and workspaceId are required", false, nil)
		return
	}
	if options.AllowedURL == nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("invalid proxy target"))
		return
	}
	forwardToInstance(w, request, targetURL, options, &key)
}

func forwardToInstance(w http.ResponseWriter, request *http.Request, targetURL *url.URL, options InstanceForwardOptions, pair *workspace.WorkspaceKey) {
	if targetURL == nil {
		httpx.Error(w, http.StatusBadGateway, fmt.Errorf("proxy error: missing target URL"))
		return
	}
	if targetURL.Scheme != "http" && targetURL.Scheme != "https" || targetURL.Host == "" ||
		targetURL.User != nil ||
		options.AllowedURL != nil && !options.AllowedURL(targetURL) {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("invalid proxy target"))
		return
	}
	if _, err := url.ParseQuery(targetURL.RawQuery); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("invalid proxy query: %w", err))
		return
	}
	upgrade := request.Header.Get("Upgrade")
	if upgrade != "" && (!strings.EqualFold(upgrade, "websocket") || request.Method != http.MethodGet) {
		httpx.Error(w, http.StatusBadRequest, fmt.Errorf("unsupported proxy upgrade"))
		return
	}

	// Only registered SSE routes and WebSocket upgrades outlive the finite HTTP budget.
	websocket := strings.EqualFold(upgrade, "websocket")
	streamPath := request.URL.Path
	if strings.HasPrefix(streamPath, "/instances/") {
		_, subpath, ok := strings.Cut(strings.TrimPrefix(streamPath, "/instances/"), "/")
		if ok {
			streamPath = "/" + subpath
		}
	}
	sse := request.Method == http.MethodGet && streamPath == targetURL.Path &&
		(streamPath == "/network/stream" || streamPath == "/network/export/stream" ||
			strings.HasPrefix(streamPath, "/tabs/") &&
				(strings.HasSuffix(streamPath, "/network/stream") ||
					strings.HasSuffix(streamPath, "/network/export/stream")))
	stream := websocket || sse
	if sse {
		// The upstream stream outlives the server-wide write timeout.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	}
	if !stream {
		ctx, cancel := context.WithTimeout(request.Context(), httpx.MaxNavigationHTTPDuration)
		defer cancel()
		request = request.WithContext(ctx)
	}
	finalURL := *targetURL
	if request.Header == nil {
		request = request.Clone(request.Context())
		request.Header = make(http.Header)
	}
	// Forward only the ID resolved by the front door, never a raw client-supplied fallback.
	resolvedID := request.Header.Get(httpx.RequestIDHeader)
	var hop workspace.BridgeHop
	proxy := &httputil.ReverseProxy{
		Transport:     options.Transport,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			// The destination is already resolved: SetURL would join paths and queries again.
			pr.Out.URL = &finalURL
			pr.Out.Host = finalURL.Host
			filtered := make(http.Header)
			for name, values := range pr.Out.Header {
				key := strings.ToLower(name)
				if httpx.IsHopByHopHeader(name) || key == "authorization" || key == "cookie" ||
					key == "forwarded" || key == "x-forwarded-for" || key == "x-forwarded-host" ||
					key == "x-forwarded-proto" || key == "x-real-ip" || key == "x-request-id" ||
					strings.HasPrefix(key, strings.ToLower(types.HeaderPrefix)) ||
					strings.EqualFold(name, activity.HeaderWorkspaceID) || strings.EqualFold(name, "X-PinchTab-Credential-Id") ||
					websocket && key != "origin" && key != "user-agent" &&
						key != "sec-websocket-key" && key != "sec-websocket-version" &&
						key != "sec-websocket-protocol" && key != "sec-websocket-extensions" {
					continue
				}
				filtered[name] = append([]string(nil), values...)
			}
			pr.Out.Header = filtered
			if websocket {
				pr.Out.Header.Set("Connection", "Upgrade")
				pr.Out.Header.Set("Upgrade", "websocket")
			}
			if resolvedID != "" {
				pr.Out.Header.Set(httpx.RequestIDHeader, resolvedID)
			}
			if pair != nil {
				pr.Out.Header.Set(activity.HeaderPTProfileID, pair.ProfileID)
				pr.Out.Header.Set(activity.HeaderWorkspaceID, pair.WorkspaceID)
				if options.BridgePreferenceKey != nil {
					hop = options.BridgePreferenceKey().SetHeader(pr.Out, *pair, resolvedID, workspace.BrowserPreferenceFromRequest(request))
				}
				return
			}
			// Legacy RequestHeaders originate from the orchestrator, never the inbound request.
			for name, values := range options.RequestHeaders {
				if httpx.IsHopByHopHeader(name) || strings.EqualFold(name, workspace.BridgePreferenceHeader) || strings.EqualFold(name, "Cookie") ||
					strings.EqualFold(name, "Forwarded") || strings.HasPrefix(strings.ToLower(name), "X-Forwarded-") ||
					strings.EqualFold(name, "X-Real-Ip") || strings.EqualFold(name, httpx.RequestIDHeader) {
					continue
				}
				pr.Out.Header[name] = append([]string(nil), values...)
			}
		},
		ModifyResponse: func(response *http.Response) error {
			attestation := response.Header.Values(workspace.BridgePreferenceHeader)
			response.Header.Del(workspace.BridgePreferenceHeader)
			if pair != nil && options.BridgePreferenceKey != nil && hop.VerifyDispatch(options.BridgePreferenceKey(), attestation) {
				activity.MarkWorkspaceActionDispatched(request)
			}
			recordInstanceFailureReason(w, response)
			enrichInstanceActivity(request, response.Header)
			if options.OnResponseHeaders != nil {
				options.OnResponseHeaders(request, response)
			}
			if request.Method != http.MethodHead && options.OnResponseBody != nil && isSmallInstanceJSON(response) {
				body, err := io.ReadAll(io.LimitReader(response.Body, response.ContentLength))
				if err != nil {
					return err
				}
				if int64(len(body)) != response.ContentLength {
					return io.ErrUnexpectedEOF
				}
				_ = response.Body.Close()
				body = options.OnResponseBody(request, body)
				response.ContentLength = int64(len(body))
				response.Header.Set("Content-Length", fmt.Sprintf("%d", len(body)))
				response.Body = io.NopCloser(bytes.NewReader(body))
			}
			for name := range response.Header {
				if httpx.OuterChainOwnsResponseHeader(name) || strings.EqualFold(name, "X-PinchTab-Internal-Token") ||
					response.StatusCode != http.StatusSwitchingProtocols && httpx.IsHopByHopHeader(name) ||
					pair != nil && (strings.EqualFold(name, activity.HeaderPTProfileID) ||
						strings.EqualFold(name, activity.HeaderWorkspaceID) || strings.EqualFold(name, "X-PinchTab-Credential-Id") ||
						strings.EqualFold(name, activity.HeaderPTTabCreated)) {
					delete(response.Header, name)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			httpx.Problem(w, http.StatusBadGateway, "backend_unavailable", "instance unreachable", true, nil)
		},
	}
	proxy.ServeHTTP(w, request)
}

func isSmallInstanceJSON(response *http.Response) bool {
	return strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") &&
		response.ContentLength >= 0 && response.ContentLength <= 64<<10
}

func recordInstanceFailureReason(w http.ResponseWriter, response *http.Response) {
	if code := strings.TrimSpace(response.Header.Get(httpx.FailureCodeHeader)); code != "" {
		httpx.RecordFailureReason(w, code, response.Header.Get(httpx.FailureMessageHeader))
	}
}

func enrichInstanceActivity(request *http.Request, headers http.Header) {
	if tabID := strings.TrimSpace(headers.Get(activity.HeaderPTTabID)); tabID != "" {
		activity.EnrichRequest(request, activity.Update{TabID: tabID})
	}
}
