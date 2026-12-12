package workspace

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	BridgePreferenceEnv      = "PINCHTAB_BRIDGE_PREFERENCE_KEY"
	BridgePreferenceHeader   = "X-PinchTab-Bridge-Preference"
	bridgePreferenceLifetime = 15 * time.Second
)

// BridgePreferenceKey verifies metadata only. It grants no route or workspace access.
type BridgePreferenceKey struct{ value [32]byte }

func NewBridgePreferenceKey() *BridgePreferenceKey {
	key := new(BridgePreferenceKey)
	_, _ = rand.Read(key.value[:]) // crypto/rand.Read never returns an error on supported Go versions.
	return key
}

func (k *BridgePreferenceKey) BootstrapValue() string {
	return base64.RawURLEncoding.EncodeToString(k.value[:])
}

func ParseBridgePreferenceKey(value string) *BridgePreferenceKey {
	key := new(BridgePreferenceKey)
	if len(value) != base64.RawURLEncoding.EncodedLen(len(key.value)) {
		return nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != len(key.value) {
		return nil
	}
	copy(key.value[:], decoded)
	return key
}

// BridgeHop binds a response attestation to one internally generated request.
type BridgeHop struct {
	key      *BridgePreferenceKey
	envelope string
}

func (k *BridgePreferenceKey) SetHeader(r *http.Request, owner WorkspaceKey, requestID, browser string) BridgeHop {
	if k == nil || requestID == "" {
		return BridgeHop{}
	}
	if len(browser) > 256 {
		browser = ""
	}
	var nonce [16]byte
	_, _ = rand.Read(nonce[:])
	payload := strconv.FormatInt(time.Now().Add(bridgePreferenceLifetime).Unix(), 10) + "." +
		base64.RawURLEncoding.EncodeToString(nonce[:]) + "." + base64.RawURLEncoding.EncodeToString([]byte(browser))
	mac := k.sign("request", owner.ProfileID, owner.WorkspaceID, r.Method, r.Host, r.URL.RequestURI(), requestID, payload)
	envelope := payload + "." + base64.RawURLEncoding.EncodeToString(mac)
	r.Header.Set(BridgePreferenceHeader, envelope)
	return BridgeHop{key: k, envelope: envelope}
}

// ReadEnvelope verifies only metadata and is called after workspace validation.
func (k *BridgePreferenceKey) ReadEnvelope(r *http.Request, owner WorkspaceKey, requestID string, values []string) (string, BridgeHop) {
	if k == nil || requestID == "" || len(values) != 1 || len(values[0]) > 512 {
		return "", BridgeHop{}
	}
	parts := strings.Split(values[0], ".")
	if len(parts) != 4 {
		return "", BridgeHop{}
	}
	expiration, encodedNonce, encodedBrowser, encodedMAC := parts[0], parts[1], parts[2], parts[3]
	expires, err := strconv.ParseInt(expiration, 10, 64)
	now := time.Now()
	if err != nil || expires <= now.Unix() || expires > now.Add(bridgePreferenceLifetime).Unix() {
		return "", BridgeHop{}
	}
	nonce, err := base64.RawURLEncoding.DecodeString(encodedNonce)
	if err != nil || len(nonce) != 16 {
		return "", BridgeHop{}
	}
	browser, err := base64.RawURLEncoding.DecodeString(encodedBrowser)
	if err != nil || len(browser) > 256 {
		return "", BridgeHop{}
	}
	mac, err := base64.RawURLEncoding.DecodeString(encodedMAC)
	payload := values[0][:len(values[0])-len(encodedMAC)-1]
	if err != nil || !hmac.Equal(mac, k.sign("request", owner.ProfileID, owner.WorkspaceID, r.Method, r.Host, r.URL.RequestURI(), requestID, payload)) {
		return "", BridgeHop{}
	}
	return string(browser), BridgeHop{key: k, envelope: values[0]}
}

func (h BridgeHop) BindDispatch(r *http.Request, header http.Header) *http.Request {
	if h.key == nil {
		return r
	}
	return r.WithContext(withActionDispatch(r.Context(), func() {
		header.Set(BridgePreferenceHeader, base64.RawURLEncoding.EncodeToString(h.key.sign("action-dispatched", h.envelope)))
	}))
}

// VerifyDispatch consumes only the response to this hop, from the same child generation.
func (h BridgeHop) VerifyDispatch(current *BridgePreferenceKey, values []string) bool {
	if h.key == nil || h.key != current || len(values) != 1 || len(values[0]) != base64.RawURLEncoding.EncodedLen(sha256.Size) {
		return false
	}
	mac, err := base64.RawURLEncoding.DecodeString(values[0])
	return err == nil && hmac.Equal(mac, h.key.sign("action-dispatched", h.envelope))
}

func (k *BridgePreferenceKey) sign(fields ...string) []byte {
	mac := hmac.New(sha256.New, k.value[:])
	var size [8]byte
	for _, field := range fields {
		binary.BigEndian.PutUint64(size[:], uint64(len(field)))
		_, _ = mac.Write(size[:])
		_, _ = io.WriteString(mac, field)
	}
	return mac.Sum(nil)
}
