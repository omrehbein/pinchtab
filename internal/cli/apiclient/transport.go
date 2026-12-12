package apiclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pinchtab/pinchtab/internal/activity"
	"github.com/pinchtab/pinchtab/internal/api/types"
	"github.com/pinchtab/pinchtab/internal/workspace"
	"golang.org/x/net/http/httpguts"
)

// request describes a single API call. body is a JSON payload (nil = no body;
// Content-Type is set only when body is non-nil). headers are extra per-call
// headers applied after the standard client headers.
type request struct {
	method  string
	url     string
	query   url.Values
	body    map[string]any
	headers map[string]string
	base    string
	quiet   bool
	vocab   *vocabCapture
}

type vocabCapture struct {
	implicit bool
}

type RequestOption func(*request)

// CaptureVocab persists a successful response's vocabulary token keyed by the tab
// the server resolved (the X-PinchTab-Tab-Id header), not by how the caller spelled
// --tab. When implicit (no --tab), the resolved tab also becomes the store's
// current pointer, so a later implicit action echoes that tab's token. The token
// is delivered as a response header so it survives every snapshot format,
// including the compact text the CLI defaults to.
func CaptureVocab(implicit bool) RequestOption {
	return func(r *request) { r.vocab = &vocabCapture{implicit: implicit} }
}

func WithQuery(params url.Values) RequestOption {
	return func(r *request) { r.query = params }
}

func WithBody(body map[string]any) RequestOption {
	return func(r *request) { r.body = body }
}

func WithHeaders(headers map[string]string) RequestOption {
	return func(r *request) { r.headers = headers }
}

func Quiet() RequestOption {
	return func(r *request) { r.quiet = true }
}

func newRequest(method, base, path string, opts ...RequestOption) request {
	r := request{method: method, base: base}
	for _, opt := range opts {
		opt(&r)
	}
	r.url = buildURL(base, path, r.query)
	return r
}

func buildURL(base, path string, params url.Values) string {
	u := base + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	return u
}

// doRequest builds and executes the request and reads the body. It does NOT
// interpret the status code or print anything — callers apply their own
// error/render policy.
func doRequest(client *http.Client, token string, r request) (int, []byte, error) {
	req, err := r.httpRequest()
	if err != nil {
		return 0, nil, err
	}
	if err := setClientHeaders(req, token); err != nil {
		return 0, nil, err
	}
	r.applyHeaders(req)
	return r.readResponse(client.Do(req))
}

func (r request) httpRequest() (*http.Request, error) {
	var bodyReader io.Reader
	if r.body != nil {
		data, err := json.Marshal(r.body)
		if err != nil {
			return nil, fmt.Errorf("encode request body for %s: %w", r.url, err)
		}
		bodyReader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(r.method, r.url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (r request) applyHeaders(req *http.Request) {
	for key, value := range r.headers {
		req.Header.Set(key, value)
	}
}

func (r request) readResponse(resp *http.Response, err error) (int, []byte, error) {
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// A short read is a failed request, never a body: a connection dropping
	// mid-response would otherwise reach the caller as a fragment carrying its
	// status, and the CLI would parse or print the fragment as the answer.
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read response from %s: %w", r.url, err)
	}
	if r.vocab != nil && resp.StatusCode < http.StatusBadRequest {
		storeVocabToken(r.base, resp.Header.Get(vocabTabIDHeader), resp.Header.Get(vocabHeader), r.vocab.implicit)
	}
	return resp.StatusCode, body, nil
}

// DoWorkspaceRequest sends a resource request with one validated workspace pair.
// The caller supplies a trusted HTTP client and destination. A custom Transport
// must not add credentials or change the destination.
func DoWorkspaceRequest(client *http.Client, req *http.Request, key workspace.WorkspaceKey) (*http.Response, error) {
	if strings.TrimSpace(key.ProfileID) == "" || strings.TrimSpace(key.WorkspaceID) == "" {
		return nil, fmt.Errorf("profileId and workspaceId are required")
	}
	if !validWorkspaceHeaderValue(key.ProfileID) || !validWorkspaceHeaderValue(key.WorkspaceID) {
		return nil, fmt.Errorf("profileId and workspaceId must be valid workspace header values")
	}
	return doClientRequest(client, req, &key)
}

// DoGlobalRequest sends a discovery or health request to the literal endpoint
// without workspace ownership. The same trusted Transport requirement applies.
func DoGlobalRequest(client *http.Client, req *http.Request) (*http.Response, error) {
	return doClientRequest(client, req, nil)
}

func validWorkspaceHeaderValue(value string) bool {
	return value == strings.TrimSpace(value) && !strings.Contains(value, ",") &&
		utf8.ValidString(value) && httpguts.ValidHeaderFieldValue(value)
}

func doClientRequest(client *http.Client, req *http.Request, key *workspace.WorkspaceKey) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("request URL is required")
	}
	if req.URL.User != nil {
		return nil, fmt.Errorf("request URL must not contain user credentials")
	}
	out := req.Clone(req.Context())
	stripReservedClientHeaders(out.Header)
	stripReservedClientHeaders(out.Trailer)
	if out.Header == nil {
		out.Header = make(http.Header)
	}
	out.Header.Set(types.HeaderSource, "client")
	if key != nil {
		out.Header.Set(activity.HeaderPTProfileID, key.ProfileID)
		out.Header.Set(activity.HeaderWorkspaceID, key.WorkspaceID)
	}

	if client == nil {
		client = http.DefaultClient
	}
	safeClient := *client
	safeClient.Jar = nil
	safeClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return safeClient.Do(out)
}

func stripReservedClientHeaders(headers http.Header) {
	for name := range headers {
		switch http.CanonicalHeaderKey(name) {
		case "Authorization", "Proxy-Authorization", "Cookie", activity.HeaderWorkspaceID, activity.HeaderCredentialID:
			delete(headers, name)
		default:
			if strings.HasPrefix(http.CanonicalHeaderKey(name), types.HeaderPrefix) {
				delete(headers, name)
			}
		}
	}
}

// ResolveWorkspaceToken preserves exact credential bytes and rejects conflicting aliases.
func ResolveWorkspaceToken(values ...string) (string, error) {
	var selected string
	for _, value := range values {
		if value == "" {
			continue
		}
		if selected != "" && selected != value {
			return "", fmt.Errorf("conflicting workspace credentials")
		}
		selected = value
	}
	return selected, nil
}

// WorkspaceTokenFromEnv resolves the primary token and legacy input aliases once.
func WorkspaceTokenFromEnv() (string, error) {
	return ResolveWorkspaceToken(os.Getenv("BROWSER_WORKSPACE_TOKEN"), os.Getenv("PINCHTAB_AGENT_TOKEN"), os.Getenv("PINCHTAB_SESSION"))
}
func setClientHeaders(req *http.Request, token string) error {
	workspaceToken, err := WorkspaceTokenFromEnv()
	if err != nil {
		return err
	}
	req.Header.Set(types.HeaderSource, "client")
	if token == "" {
		return nil
	}
	if token == workspaceToken || strings.HasPrefix(token, "ses_") {
		req.Header.Set("Authorization", "Workspace "+token)
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return nil
}
