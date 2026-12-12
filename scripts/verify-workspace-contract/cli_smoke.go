package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// verifyCLIWorkspace exercises creation against an isolated endpoint.
func verifyCLIWorkspace(binary, dir string) {
	binary, err := filepath.Abs(binary)
	require(err == nil, "resolve isolated CLI binary")
	configPath := filepath.Join(dir, "cli-config.json")
	require(os.WriteFile(configPath, []byte("{}"), 0600) == nil, "write isolated CLI config")
	env := make([]string, 0, len(os.Environ()))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "PINCHTAB_") || upper == "BROWSER_WORKSPACE_TOKEN" {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "PINCHTAB_CONFIG="+configPath, "PINCHTAB_PORT=1")
	for _, scenario := range []struct {
		name  string
		flags []string
		owner string
	}{
		{"missing-owner", nil, ""}, {"empty-owner", []string{"--workspace-id="}, ""},
		{"primary-only", []string{"--workspace-id=primary-owner"}, "primary-owner"},
		{"exact-owner", []string{"--workspace-id= exact "}, " exact "},
	} {
		func() {
			var mu sync.Mutex
			requests := 0
			valid := true
			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				requests++
				valid = valid && r.Method == http.MethodPost && r.URL.Path == "/profiles/smoke-profile/workspaces"
				valid = valid && r.Header.Get("Authorization") == "" && r.Header.Get("X-PinchTab-Profile-Id") == "" && r.Header.Get("X-Browser-Workspace-Id") == ""
				var payload map[string]any
				valid = valid && json.NewDecoder(r.Body).Decode(&payload) == nil && len(payload) == 1 && payload["workspaceId"] == scenario.owner
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]string{"profileId": "smoke-profile", "workspaceId": scenario.owner})
			}))
			defer endpoint.Close()
			args := []string{"--server", endpoint.URL, "workspace", "create", "--profile-id", "smoke-profile"}
			args = append(args, scenario.flags...)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, binary, args...)
			child.Env = env
			output, runErr := child.CombinedOutput()
			mu.Lock()
			defer mu.Unlock()
			require(ctx.Err() == nil, scenario.name+": CLI deadline")
			if scenario.owner == "" {
				require(runErr != nil && requests == 0, scenario.name+": missing owner rejected before request")
			} else {
				require(runErr == nil && requests == 1 && valid, scenario.name+": exact workspace registration")
				require(strings.Contains(string(output), scenario.owner), scenario.name+": workspace output")
			}
			fmt.Println("PASS: CLI workspace " + scenario.name)
		}()
	}
}
