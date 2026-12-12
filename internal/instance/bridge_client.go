package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/bridge"
	"github.com/pinchtab/pinchtab/internal/httpx"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// BridgeClient makes HTTP calls to a bridge instance.
// Each method targets a specific bridge endpoint.
type BridgeClient struct {
	client *http.Client

	// Only the legacy global discovery path uses this callback.
	authorizeDiscovery func(*http.Request)
}

func NewBridgeClient() *BridgeClient {
	return &BridgeClient{client: &http.Client{Timeout: httpx.MaxNavigationHTTPDuration}}
}

// NewBridgeClientWithAuth retains legacy global discovery until its caller migrates.
func NewBridgeClientWithAuth(authorize func(*http.Request)) *BridgeClient {
	bc := NewBridgeClient()
	bc.authorizeDiscovery = authorize
	return bc
}

// doOwned requires the request context from workspace ingress, never a default pair.
func (bc *BridgeClient) doOwned(req *http.Request) (*http.Response, error) {
	key, ok := workspace.WorkspaceKeyFromRequest(req)
	if !ok {
		return nil, fmt.Errorf("workspace pair required")
	}
	if req.URL.Scheme != "http" || req.URL.Hostname() != "localhost" || req.URL.User != nil {
		return nil, fmt.Errorf("invalid bridge target")
	}
	req.Header.Set(activity.HeaderPTProfileID, key.ProfileID)
	req.Header.Set(activity.HeaderWorkspaceID, key.WorkspaceID)
	client := *bc.client
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		first := via[0].URL
		if next.URL.Scheme != first.Scheme || !strings.EqualFold(next.URL.Host, first.Host) || next.URL.User != nil {
			return http.ErrUseLastResponse
		}
		if bc.client.CheckRedirect != nil {
			return bc.client.CheckRedirect(next, via)
		}
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		return nil
	}
	return client.Do(req)
}

// FetchTabs implements global TabFetcher discovery through a bridge's /tabs endpoint.
func (bc *BridgeClient) FetchTabs(instanceURL string) ([]bridge.InstanceTab, error) {
	req, err := http.NewRequest(http.MethodGet, instanceURL+"/tabs", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch tabs request: %w", err)
	}
	if bc.authorizeDiscovery != nil {
		bc.authorizeDiscovery(req)
	}
	resp, err := bc.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch tabs: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if err := statusError(resp, "fetch tabs"); err != nil {
		return nil, err
	}

	// Bridge returns {"tabs": [...]}
	var wrapper struct {
		Tabs []bridge.InstanceTab `json:"tabs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrapper); err != nil {
		return nil, fmt.Errorf("decode tabs: %w", err)
	}
	return wrapper.Tabs, nil
}

// CreateTab creates a new tab on a bridge instance. Returns the tab ID.
func (bc *BridgeClient) CreateTab(ctx context.Context, port, url string) (string, error) {
	// Create blank tab first to avoid waitFor issues
	body := `{"action":"new","url":"about:blank"}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bridgeURL(port, "/tab"), strings.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create tab request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := bc.doOwned(req)
	if err != nil {
		return "", fmt.Errorf("create tab: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if err := statusError(resp, "create tab"); err != nil {
		return "", err
	}

	var result struct {
		TabID string `json:"tabId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode create tab response: %w", err)
	}

	if url != "" && url != "about:blank" {
		if err := bc.NavigateTab(ctx, port, result.TabID, url); err != nil {
			return "", fmt.Errorf("navigate after create: %w", err)
		}
	}

	return result.TabID, nil
}

// NavigateTab navigates an existing tab to a URL
func (bc *BridgeClient) NavigateTab(ctx context.Context, port, tabID, url string) error {
	body := fmt.Sprintf(`{"url":%q,"waitFor":"dom"}`, url)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bridgeURL(port, "/tabs/"+tabID+"/navigate"), strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("navigate request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := bc.doOwned(req)
	if err != nil {
		return fmt.Errorf("navigate: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if err := statusError(resp, "navigate"); err != nil {
		return err
	}

	return nil
}

// CloseTab closes a tab on a bridge instance.
func (bc *BridgeClient) CloseTab(ctx context.Context, port, tabID string) error {
	body := fmt.Sprintf(`{"tabId":%q}`, tabID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bridgeURL(port, "/close"), strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("close tab request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := bc.doOwned(req)
	if err != nil {
		return fmt.Errorf("close tab: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if err := statusError(resp, "close tab"); err != nil {
		return err
	}
	return nil
}

// SnapshotTab calls GET /tabs/{tabID}/snapshot on the bridge to populate
// the snapshot cache. The response body is discarded.
func (bc *BridgeClient) SnapshotTab(ctx context.Context, port, tabID string) {
	url := bridgeURL(port, "/tabs/"+tabID+"/snapshot")
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return
	}
	resp, err := bc.doOwned(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

func bridgeURL(port, path string) string {
	return "http://localhost:" + port + path
}

// statusError returns a "<label>: status <code>: <body>" error when resp is not
// 200, or nil otherwise. Centralizes the status-check + error-body read that the
// typed bridge calls (fetch/create/navigate/close) each repeated. The caller
// still owns closing resp.Body.
func statusError(resp *http.Response, label string) error {
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("%s: status %d: %s", label, resp.StatusCode, body)
}
