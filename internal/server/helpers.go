package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/pinchtab/pinchtab/internal/api/types"
)

// ProbeHealth is the single transport for /health-style readiness probes: it
// issues a GET with the given timeout and headers and returns the status code +
// body. reachable is false when the server could not be contacted at all.
// Callers interpret the status/body for their own readiness semantics, so the
// CLI's local-status, protected-listener, and background-marker probes share one
// request/client construction instead of drifting per copy.
func ProbeHealth(url string, timeout time.Duration, headers map[string]string) (statusCode int, body []byte, reachable bool) {
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, false
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, false
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b, true
}

// HealthProbe is one /health probe outcome with the three states kept apart —
// unreachable, reachable but unhealthy, and healthy — plus the body, so a caller
// can quote the reason the server gave instead of guessing at it. Which status
// codes count as healthy is the caller's rule, not this type's.
type HealthProbe struct {
	Reachable  bool
	StatusCode int
	Body       []byte
}

// Reason returns the server-supplied reason from a health body, or "" when the
// body is absent or is not the expected JSON shape (a non-PinchTab listener).
func (p HealthProbe) Reason() string {
	var payload struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(p.Body, &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.Reason)
}

// ProbeHealthWithToken is ProbeHealth with the token turned into an
// Authorization header and the three states kept in one value.
func ProbeHealthWithToken(url string, timeout time.Duration, token string) HealthProbe {
	headers := map[string]string{}
	if auth := AuthorizationHeaderValue(token); auth != "" {
		headers["Authorization"] = auth
	}
	status, body, reachable := ProbeHealth(url, timeout, headers)
	return HealthProbe{Reachable: reachable, StatusCode: status, Body: body}
}

func AuthorizationHeaderValue(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if strings.HasPrefix(token, "ses_") {
		return "Agent " + token
	}
	return "Bearer " + token
}

func CheckPinchTabRunning(port, token string) bool {
	probe := ProbeHealthWithToken(fmt.Sprintf("http://localhost:%s/health", port), 500*time.Millisecond, token)
	return probe.Reachable && probe.StatusCode == 200
}

// LocalListenerState classifies the exact loopback dashboard endpoint.
type LocalListenerState uint8

const (
	LocalListenerUnknown LocalListenerState = iota
	LocalListenerAbsent
	LocalListenerIncompatible
	LocalListenerReady
)

// LocalListenerProbe keeps evidence of socket occupancy separate from HTTP health.
type LocalListenerProbe struct {
	State    LocalListenerState
	Occupied bool
	Health   HealthProbe
	Err      error
}

// ProbeLocalPinchTabListener checks the dashboard on a literal loopback host:port.
// Only connection refusal indicates absence; this does not reserve the port or
// prove that a tracked process has exited.
func ProbeLocalPinchTabListener(ctx context.Context, address string, timeout time.Duration) LocalListenerProbe {
	endpoint, err := netip.ParseAddrPort(address)
	if err != nil || endpoint.Port() == 0 || !endpoint.Addr().IsLoopback() || endpoint.Addr().Zone() != "" {
		return LocalListenerProbe{Err: fmt.Errorf("expected a literal loopback host:port, got %q", address)}
	}
	if timeout <= 0 {
		return LocalListenerProbe{Err: fmt.Errorf("health probe timeout must be positive")}
	}

	var connected atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, "http://"+address+"/health", nil)
	if err != nil {
		return LocalListenerProbe{Err: err}
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		result := LocalListenerProbe{Occupied: connected.Load(), Err: err}
		const wsaConnRefused = syscall.Errno(10061)
		if !result.Occupied && (errors.Is(err, syscall.ECONNREFUSED) ||
			(runtime.GOOS == "windows" && errors.Is(err, wsaConnRefused))) {
			result.State = LocalListenerAbsent
		}
		return result
	}
	defer func() { _ = resp.Body.Close() }()

	result := LocalListenerProbe{Occupied: true, Health: HealthProbe{Reachable: true, StatusCode: resp.StatusCode}}
	const maxHealthBytes = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHealthBytes+1))
	if err != nil {
		result.Err = err
		return result
	}
	if len(body) > maxHealthBytes {
		result.Err = fmt.Errorf("health response exceeds %d bytes", maxHealthBytes)
		return result
	}
	result.Health.Body = body
	result.State = LocalListenerIncompatible
	if resp.StatusCode != http.StatusOK {
		return result
	}
	var health struct {
		Mode         string `json:"mode"`
		Status       string `json:"status"`
		Version      string `json:"version"`
		Uptime       *int64 `json:"uptime"`
		AuthRequired bool   `json:"authRequired"`
	}
	if err := json.Unmarshal(body, &health); err != nil {
		result.Err = err
		return result
	}
	if health.Mode == types.ModeDashboard && types.HealthStatusServing(health.Status) &&
		strings.TrimSpace(health.Version) != "" && health.Uptime != nil && *health.Uptime >= 0 && !health.AuthRequired {
		result.State = LocalListenerReady
	}
	return result
}

// RequestShutdown asks the authenticated server to stop without inferring process exit from its port.
func RequestShutdown(port, token string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%s/shutdown", port)
	req, err := http.NewRequest("POST", url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if auth := AuthorizationHeaderValue(token); auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("shutdown request: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("shutdown returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// RequestLocalShutdown asks the local server to stop without confirming process exit.
func RequestLocalShutdown(port string) error {
	endpoint, err := netip.ParseAddrPort("127.0.0.1:" + port)
	if err != nil || endpoint.Port() == 0 {
		return fmt.Errorf("invalid shutdown port %q", port)
	}
	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	url := fmt.Sprintf("http://127.0.0.1:%s/shutdown", port)
	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("shutdown request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("shutdown returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// ShutdownServer sends POST /shutdown to a running server and waits for it to exit.
func ShutdownServer(port, token string) error {
	if err := RequestShutdown(port, token); err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if !CheckPinchTabRunning(port, token) {
			return nil
		}
	}
	return fmt.Errorf("server did not exit within 10s")
}

func MetricFloat(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case uint64:
		return float64(v)
	default:
		return 0
	}
}

func MetricInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case uint64:
		return int(v)
	default:
		return 0
	}
}
