package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/pinchtab/pinchtab/internal/server"
)

// healthSnapshot is the subset of the /health response the landing banner and
// `pinchtab health` care about.
type healthSnapshot struct {
	Status          string   `json:"status"`
	Mode            string   `json:"mode"`
	Version         string   `json:"version"`
	RestartRequired bool     `json:"restartRequired"`
	RestartReasons  []string `json:"restartReasons"`
	Security        *struct {
		Level                     string   `json:"level"`
		AllowedDomains            []string `json:"allowedDomains"`
		IDPIEnabled               bool     `json:"idpiEnabled"`
		EnabledSensitiveEndpoints []string `json:"enabledSensitiveEndpoints"`
		GuardsDown                bool     `json:"guardsDown"`
	} `json:"security"`
}

type healthSnapshotState string

const (
	healthSnapshotStopped      healthSnapshotState = "stopped"
	healthSnapshotRunning      healthSnapshotState = "running"
	healthSnapshotIncompatible healthSnapshotState = "incompatible listener"
	healthSnapshotUnknown      healthSnapshotState = "unknown listener state"
)

func formatAllowedDomains(domains []string) string {
	if len(domains) == 0 {
		return "all"
	}
	for _, d := range domains {
		if strings.TrimSpace(d) == "*" {
			return "all"
		}
	}
	return strings.Join(domains, ", ")
}

// fetchHealthSnapshot probes the literal loopback dashboard endpoint with a bounded timeout.
func fetchHealthSnapshot(port string) (*healthSnapshot, healthSnapshotState) {
	probe := server.ProbeLocalPinchTabListener(context.Background(), fmt.Sprintf("127.0.0.1:%s", port), 500*time.Millisecond)
	switch probe.State {
	case server.LocalListenerAbsent:
		return nil, healthSnapshotStopped
	case server.LocalListenerIncompatible:
		return nil, healthSnapshotIncompatible
	case server.LocalListenerReady:
		var snap healthSnapshot
		if err := json.Unmarshal(probe.Health.Body, &snap); err != nil {
			return nil, healthSnapshotUnknown
		}
		return &snap, healthSnapshotRunning
	default:
		return nil, healthSnapshotUnknown
	}
}
