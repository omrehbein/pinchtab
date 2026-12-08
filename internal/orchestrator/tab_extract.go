package orchestrator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/pinchtab/pinchtab/internal/httpx"
)

// maxBodyPeek caps legacy, unauthenticated selector inspection. Authenticated
// routing uses extractOwnedTabID and never skips an uninspectable selector body.
const maxBodyPeek = 64 * 1024

// TabIDSource identifies where the explicit tab id was found.
type TabIDSource string

const (
	TabIDSourceNone  TabIDSource = ""
	TabIDSourcePath  TabIDSource = "path"
	TabIDSourceQuery TabIDSource = "query"
	TabIDSourceBody  TabIDSource = "body"
)

// ExtractExplicitTabID inspects the request for a caller-supplied tab id in
// (in order) the routed path value `id`, the `tabId` query parameter, and
// finally a JSON body containing a `tabId` field. The first non-empty value
// wins.
//
// Body inspection is restricted to requests whose Content-Type begins with
// `application/json` and whose declared Content-Length is positive and at
// most maxBodyPeek bytes. Streaming, multipart, oversized, or
// unknown-length bodies are skipped — the body is left untouched. After a
// successful peek, the body is rewound so downstream handlers see it intact.
func ExtractExplicitTabID(r *http.Request) (string, TabIDSource) {
	if r == nil {
		return "", TabIDSourceNone
	}
	if id := strings.TrimSpace(r.PathValue("id")); id != "" {
		return id, TabIDSourcePath
	}
	if id := strings.TrimSpace(r.URL.Query().Get("tabId")); id != "" {
		return id, TabIDSourceQuery
	}
	if id := peekBodyTabID(r); id != "" {
		return id, TabIDSourceBody
	}
	return "", TabIDSourceNone
}

func ExtractRequestedBrowser(r *http.Request) string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get("browser"))
}

// extractOwnedTabID inspects every selector before authenticated tab
// routing. Uninspectable bodies must not reach the profile fallback.
func extractOwnedTabID(r *http.Request) (string, error) {
	var tabID string
	selectID := func(value string) error {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		if tabID != "" && tabID != value {
			return fmt.Errorf("conflicting tabId selectors")
		}
		tabID = value
		return nil
	}
	if err := selectID(r.PathValue("id")); err != nil {
		return "", err
	}
	query := r.URL.Query()
	for _, value := range query["tabId"] {
		if err := selectID(value); err != nil {
			return "", err
		}
	}
	if !isUploadTabRequest(r) && r.Body != nil && r.Body != http.NoBody {
		original := r.Body
		body, err := io.ReadAll(io.LimitReader(original, httpx.DefaultMaxJSONBodyBytes+1))
		r.Body = httpx.ReplayBody(body, original)
		if err != nil {
			return "", fmt.Errorf("read request body: %w", err)
		}
		if len(body) > httpx.DefaultMaxJSONBodyBytes {
			return "", &http.MaxBytesError{Limit: httpx.DefaultMaxJSONBodyBytes}
		}
		if len(bytes.TrimSpace(body)) != 0 {
			var payload map[string]json.RawMessage
			if err := json.Unmarshal(body, &payload); err != nil {
				return "", fmt.Errorf("invalid JSON body: %w", err)
			}
			if err := normalizeBodyTabIDs(payload, selectID); err != nil {
				return "", err
			}
			// Re-encode so duplicate keys, escaped strings and case aliases cannot
			// make the downstream decoder select a different tab.
			body, err = json.Marshal(payload)
			if err != nil {
				return "", err
			}
			r.Body = httpx.ReplayBody(body, original)
			r.ContentLength = int64(len(body))
			r.Header.Set("Content-Length", fmt.Sprint(len(body)))
		}
	}
	if len(query["tabId"]) > 0 {
		query.Set("tabId", tabID)
		r.URL.RawQuery = query.Encode()
	}
	return tabID, nil
}

// Upload selects its tab only from the path/query; its file payload has a separate cap.
func isUploadTabRequest(r *http.Request) bool {
	return r.URL.Path == "/upload" || (r.PathValue("id") != "" && strings.HasSuffix(r.URL.Path, "/upload"))
}

func normalizeBodyTabIDs(payload map[string]json.RawMessage, selectID func(string) error) error {
	for key, raw := range payload {
		if strings.EqualFold(key, "tabId") {
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return fmt.Errorf("invalid tabId")
			}
			if err := selectID(value); err != nil {
				return err
			}
			payload[key], _ = json.Marshal(strings.TrimSpace(value))
		}
		if strings.EqualFold(key, "actions") || strings.EqualFold(key, "steps") {
			var steps []map[string]json.RawMessage
			if err := json.Unmarshal(raw, &steps); err != nil {
				return fmt.Errorf("invalid %s", key)
			}
			for _, step := range steps {
				if err := normalizeBodyTabIDs(step, selectID); err != nil {
					return err
				}
			}
			payload[key], _ = json.Marshal(steps)
		}
	}
	return nil
}

func peekBodyTabID(r *http.Request) string {
	return peekBodyStringField(r, "tabId")
}

func peekBodyStringField(r *http.Request, field string) string {
	if r == nil || !httpx.MayHaveBody(r) || r.ContentLength > maxBodyPeek {
		return ""
	}
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		return ""
	}
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	if !strings.EqualFold(strings.TrimSpace(ct), "application/json") {
		return ""
	}

	original := r.Body
	buf, err := io.ReadAll(io.LimitReader(original, maxBodyPeek+1))
	r.Body = httpx.ReplayBody(buf, original)
	if err != nil || len(buf) > maxBodyPeek {
		return ""
	}

	var probe map[string]any
	if err := json.Unmarshal(buf, &probe); err != nil {
		return ""
	}
	raw, ok := probe[field]
	if !ok {
		return ""
	}
	value, ok := raw.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}
