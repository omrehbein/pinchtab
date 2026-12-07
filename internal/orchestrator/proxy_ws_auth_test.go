package orchestrator

import (
	"net/http"
	"testing"

	"github.com/pinchtab/pinchtab/internal/config"
)

// The legacy WebSocket proxy credential must never survive, including when
// no instance token is configured. The forwarder now authenticates with
// Authorization directly through the trusted overlay.
func TestApplyInstanceAuthDropsClientSuppliedWSAuthorization(t *testing.T) {
	const header = "X-Pinchtab-Proxy-Authorization"

	tests := []struct {
		name          string
		instanceToken string
		childToken    string
		want          string
	}{
		{name: "no tokens configured", want: ""},
		{name: "instance token wins", instanceToken: "real-token", want: "Bearer real-token"},
		{name: "child token used", childToken: "child-token", want: "Bearer child-token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := orchWithConfig(&config.RuntimeConfig{Token: tt.childToken})
			inst := &InstanceInternal{authToken: tt.instanceToken}

			req, err := http.NewRequest(http.MethodGet, "http://instance/screencast", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set(header, "Bearer attacker-supplied")

			o.applyInstanceAuth(req, inst)

			if got := req.Header.Get(header); got != "" {
				t.Errorf("%s = %q, want empty", header, got)
			}
			if got := req.Header.Get("Authorization"); got != tt.want {
				t.Errorf("Authorization = %q, want %q", got, tt.want)
			}
		})
	}
}
