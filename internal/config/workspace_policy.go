package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// applyWorkspacePolicy decodes the highest-precedence present value per field.
// Invalid explicit values never fall through to a legacy/default value.
func applyWorkspacePolicy(fc *FileConfig, data []byte) error {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	var sessions map[string]json.RawMessage
	if raw, ok := root["sessions"]; ok {
		_ = json.Unmarshal(raw, &sessions)
	}
	var selected = map[string]json.RawMessage{}
	for _, raw := range []json.RawMessage{sessions["agent"], root["agents"], root["workspaces"]} {
		if len(raw) == 0 {
			continue
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return fmt.Errorf("workspace policy must be an object: %w", err)
		}
		if fields == nil {
			return fmt.Errorf("workspace policy must be an object")
		}
		for _, key := range []string{"enabled", "mode"} {
			if value, ok := fields[key]; ok {
				selected[key] = value
			}
		}
	}
	if value, ok := selected["enabled"]; ok {
		var enabled bool
		if string(value) == "null" {
			return fmt.Errorf("workspaces.enabled must be a boolean")
		}
		if err := json.Unmarshal(value, &enabled); err != nil {
			return fmt.Errorf("workspaces.enabled: %w", err)
		}
		fc.Workspaces.Enabled = &enabled
	}
	if value, ok := selected["mode"]; ok {
		var mode string
		if err := json.Unmarshal(value, &mode); err != nil {
			return fmt.Errorf("workspaces.mode: %w", err)
		}
		if strings.TrimSpace(mode) == "" {
			return fmt.Errorf("workspaces.mode must be off or preferred")
		}
		fc.Workspaces.Mode = mode
	}
	return nil
}
