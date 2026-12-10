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

// verifyCLIWorkspaceAliases exercises the real CLI against a bounded fake endpoint.
// It never launches the browser server or reads the operator's configuration.
func verifyCLIWorkspaceAliases(binary, dir string) {
	binary, err := filepath.Abs(binary)
	require(err == nil, "resolve isolated CLI binary")
	configPath := filepath.Join(dir, "cli-config.json")
	require(os.WriteFile(configPath, []byte(`{"server":{"port":"1","token":"smoke-admin"}}`), 0600) == nil, "write isolated CLI config")
	env := make([]string, 0, len(os.Environ()))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "PINCHTAB_") || upper == "BROWSER_WORKSPACE_TOKEN" {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "PINCHTAB_CONFIG="+configPath, "PINCHTAB_TOKEN=smoke-admin", "PINCHTAB_PORT=1")
	for _, scenario := range []struct {
		name, command string
		flags         []string
		owner         string
	}{
		{"empty-primary", "workspace", []string{"--workspace-id=", "--agent-id=legacy-owner"}, ""},
		{"empty-legacy", "workspace", []string{"--workspace-id=primary-owner", "--agent-id="}, ""},
		{"conflicting-aliases", "workspace", []string{"--workspace-id=primary-owner", "--agent-id=legacy-owner"}, ""},
		{"both-empty", "workspace", []string{"--workspace-id=", "--agent-id="}, ""},
		{"missing-owner", "workspace", nil, ""},
		{"primary-only", "workspace", []string{"--workspace-id=primary-owner"}, "primary-owner"},
		{"legacy-only-command-alias", "agent", []string{"--agent-id=legacy-owner"}, "legacy-owner"},
		{"equal-aliases", "workspace", []string{"--workspace-id=exact owner", "--agent-id=exact owner"}, "exact owner"},
	} {
		func() {
			var mu sync.Mutex
			requests, registrations, issues := 0, 0, 0
			valid := true
			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				requests++
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/health" {
					fmt.Fprint(w, `{"status":"ok"}`)
					return
				}
				valid = valid && r.Method == http.MethodPost && r.Header.Get("Authorization") == "Bearer smoke-admin"
				if r.URL.Path == "/profiles/smoke-profile/workspaces" {
					var payload map[string]any
					valid = valid && json.NewDecoder(r.Body).Decode(&payload) == nil && payload["workspaceId"] == scenario.owner
					_, legacy := payload["agentId"]
					valid = valid && !legacy
					registrations++
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, `{"profileId":"smoke-profile"}`)
					return
				}
				if r.URL.Path == "/profiles/smoke-profile/workspaces/"+scenario.owner+"/credentials" {
					issues++
					w.WriteHeader(http.StatusCreated)
					_ = json.NewEncoder(w).Encode(map[string]string{"credentialId": "credential-smoke", "workspaceId": scenario.owner, "profileId": "smoke-profile", "token": "ses_smoke", "status": "active"})
					return
				}
				valid = false
				http.NotFound(w, r)
			}))
			defer endpoint.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			args := []string{"--server", endpoint.URL, scenario.command, "create", "--profile-id=smoke-profile"}
			args = append(args, scenario.flags...)
			child := exec.CommandContext(ctx, binary, args...)
			child.Env = env
			output, runErr := child.CombinedOutput()
			mu.Lock()
			defer mu.Unlock()
			require(ctx.Err() == nil, scenario.name+": CLI deadline")
			if scenario.owner == "" {
				require(runErr != nil && requests == 0 && registrations == 0 && issues == 0, scenario.name+": invalid identity rejected before any request")
			} else {
				require(runErr == nil && valid && registrations == 1 && issues == 1, scenario.name+": exact owner registration and issuance")
				require(strings.TrimSpace(strings.SplitN(string(output), "\n", 2)[0]) != "", scenario.name+": command output")
			}
			fmt.Println("PASS: CLI workspace alias " + scenario.name)
		}()
	}
	verifyCLIWorkspaceCredentials(binary, env)
}

func verifyCLIWorkspaceCredentials(binary string, baseEnv []string) {
	credentialEnv := make([]string, 0, len(baseEnv))
	for _, entry := range baseEnv {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "PINCHTAB_TOKEN", "BROWSER_WORKSPACE_TOKEN", "PINCHTAB_AGENT_TOKEN", "PINCHTAB_SESSION":
			continue
		}
		credentialEnv = append(credentialEnv, entry)
	}
	const (
		profileID   = "profile/with space"
		workspaceID = "workspace/with space"
		operator    = "ses_operator_auth"
	)
	type scenario struct {
		name       string
		response   string
		status     int
		extraEnv   []string
		wantOutput string
		wantError  string
		wantGET    bool
	}
	validOutput := "{\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"credentials\":[{\"credentialId\":\"credential-active\",\"status\":\"active\"},{\"credentialId\":\"credential-revoked\",\"status\":\"revoked\"}]}\n"
	for _, tc := range []scenario{
		{name: "success", response: "[{\"credentialId\":\"credential-active\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"active\",\"label\":\"ignored metadata\",\"browser\":\"chrome\",\"createdAt\":\"2026-12-09T20:00:00Z\"},{\"credentialId\":\"credential-revoked\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"revoked\",\"createdAt\":\"2026-12-09T20:01:00Z\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantOutput: validOutput, wantGET: true},
		{name: "future-metadata", response: "[{\"credentialId\":\"credential-future\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"active\",\"futureMetadata\":{\"version\":2,\"features\":[\"one\",\"two\"]}}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantOutput: "{\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"credentials\":[{\"credentialId\":\"credential-future\",\"status\":\"active\"}]}\n", wantGET: true},
		{name: "empty-list", response: "[]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantOutput: "{\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"credentials\":[]}\n", wantGET: true},
		{name: "missing-operator-token", wantError: "PINCHTAB_TOKEN is required for workspace credentials\n"},
		{name: "workspace-token-alias", extraEnv: []string{"PINCHTAB_TOKEN=" + operator, "BROWSER_WORKSPACE_TOKEN=workspace-secret"}, wantError: "BROWSER_WORKSPACE_TOKEN must be unset for workspace credentials\n"},
		{name: "agent-token-alias", extraEnv: []string{"PINCHTAB_TOKEN=" + operator, "PINCHTAB_AGENT_TOKEN=workspace-secret"}, wantError: "PINCHTAB_AGENT_TOKEN must be unset for workspace credentials\n"},
		{name: "session-token-alias", extraEnv: []string{"PINCHTAB_TOKEN=" + operator, "PINCHTAB_SESSION=workspace-secret"}, wantError: "PINCHTAB_SESSION must be unset for workspace credentials\n"},
		{name: "null-not-list", response: "null", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "object-not-list", response: "{}", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "blank-id", response: "[{\"credentialId\":\" \",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"active\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "duplicate-id", response: "[{\"credentialId\":\"same\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"active\"},{\"credentialId\":\"same\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"revoked\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "unknown-status", response: "[{\"credentialId\":\"credential\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"expired\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "wrong-profile", response: "[{\"credentialId\":\"credential\",\"profileId\":\"other\",\"workspaceId\":\"workspace/with space\",\"status\":\"active\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "wrong-workspace", response: "[{\"credentialId\":\"credential\",\"profileId\":\"profile/with space\",\"workspaceId\":\"other\",\"status\":\"active\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "token-field", response: "[{\"credentialId\":\"credential\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"active\",\"token\":\"must-not-escape\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "server-owner-field", response: "[{\"credentialId\":\"credential\",\"profileId\":\"profile/with space\",\"workspaceId\":\"workspace/with space\",\"status\":\"active\",\"agentId\":\"legacy-owner\"}]", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "invalid workspace credentials response\n", wantGET: true},
		{name: "http-error", status: http.StatusTeapot, response: "server body must stay hidden", extraEnv: []string{"PINCHTAB_TOKEN=" + operator}, wantError: "workspace credentials request failed with HTTP 418\n", wantGET: true},
	} {
		func() {
			var mu sync.Mutex
			requests := 0
			validRequest := true
			endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				requests++
				validRequest = validRequest && r.Method == http.MethodGet && r.URL.EscapedPath() == "/profiles/profile%2Fwith%20space/workspaces/workspace%2Fwith%20space/credentials"
				validRequest = validRequest && r.Header.Get("Authorization") == "Bearer "+operator && r.ContentLength == 0
				w.Header().Set("Content-Type", "application/json")
				status := tc.status
				if status == 0 {
					status = http.StatusOK
				}
				w.WriteHeader(status)
				fmt.Fprint(w, tc.response)
			}))
			defer endpoint.Close()

			env := append([]string{}, credentialEnv...)
			env = append(env, tc.extraEnv...)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, binary, "--server", endpoint.URL, "workspace", "credentials", workspaceID, "--profile-id", profileID)
			child.Env = env
			var stdout, stderr strings.Builder
			child.Stdout = &stdout
			child.Stderr = &stderr
			runErr := child.Run()
			mu.Lock()
			defer mu.Unlock()
			require(ctx.Err() == nil, tc.name+": CLI deadline")
			if tc.wantError == "" {
				require(runErr == nil && stdout.String() == tc.wantOutput && stderr.String() == "", tc.name+": compact metadata output")
			} else {
				require(runErr != nil && stdout.String() == "" && stderr.String() == tc.wantError, tc.name+": fixed body-free error")
			}
			wantRequests := 0
			if tc.wantGET {
				wantRequests = 1
			}
			require(requests == wantRequests && (!tc.wantGET || validRequest), tc.name+": exact authenticated GET count")
			fmt.Println("PASS: CLI workspace credentials " + tc.name)
		}()
	}
}
