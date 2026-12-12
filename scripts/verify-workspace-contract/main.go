// Run with go run ./scripts/verify-workspace-contract. This is an in-process contract smoke, not a unit-test suite.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/pinchtab/pinchtab/internal/config"
	"github.com/pinchtab/pinchtab/internal/dashboard"
	"github.com/pinchtab/pinchtab/internal/handlers"
	"github.com/pinchtab/pinchtab/internal/orchestrator"
)

func require(ok bool, message string) {
	if !ok {
		panic(message)
	}
}
func main() {
	dir, err := os.MkdirTemp("", "workspace-contract-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if len(os.Args) > 1 {
		verifyCLIWorkspace(os.Args[1], dir)
	}
	store, err := workspace.NewPairStore(dir)
	require(err == nil, "open pair store")
	bindings := orchestrator.NewBindings(nil)
	binding, ok := bindings.BindTab(workspace.WorkspaceKey{ProfileID: "p1", WorkspaceID: "shared"}, "instance", "target")
	require(ok, "bind tab")
	api := dashboard.NewWorkspaceAPI(store, []string{"chrome"})
	api.SetProfileExists(func(id string) bool { return id == "p1" || id == "p2" || id == "agents" || id == "agents-team" })
	mux := http.NewServeMux()
	api.RegisterHandlers(mux)
	handler := handlers.WorkspacePairMiddleware(mux)
	request := func(method, path, profile, owner, body string) (int, []byte) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if profile != "" {
			req.Header.Set("X-PinchTab-Profile-Id", profile)
		}
		if owner != "" {
			req.Header.Set("X-Browser-Workspace-Id", owner)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	code, body := request("POST", "/profiles/p1/workspaces", "", "", `{"workspaceId":"shared"}`)
	require(code == http.StatusCreated && strings.Contains(string(body), `"workspaceId":"shared"`), "register workspace")
	code, _ = request("POST", "/profiles/p1/workspaces", "", "", `{"workspaceId":"shared"}`)
	require(code == http.StatusOK, "repeat registration")
	code, body = request("POST", "/profiles/p1/workspaces", "", "", `{"workspaceId":" exact "}`)
	require(code == http.StatusCreated && strings.Contains(string(body), `"workspaceId":" exact "`), "register exact workspace identity")
	exact, found := store.GetWorkspace("p1", " exact ")
	require(found && exact.WorkspaceID == " exact ", "preserve exact workspace identity")
	_, found = store.GetWorkspace("p1", "exact")
	require(!found, "trimmed workspace identity is distinct")
	code, _ = request("GET", "/profiles/p1/workspaces/exact", "", "", "")
	require(code == http.StatusNotFound, "trimmed workspace route does not resolve exact identity")
	code, _ = request("POST", "/profiles/p2/workspaces", "", "", `{"workspaceId":"shared"}`)
	require(code == http.StatusCreated, "same workspace in second profile")
	code, body = request("GET", "/profiles/p1/workspaces", "", "", "")
	var identities []workspace.Workspace
	require(code == http.StatusOK && json.Unmarshal(body, &identities) == nil && len(identities) == 2 && identities[0].WorkspaceID == " exact " && identities[1].WorkspaceID == "shared", "list profile workspaces")
	code, body = request("GET", "/profiles/p1/workspaces/shared", "", "", "")
	var detail workspace.Workspace
	require(code == http.StatusOK && json.Unmarshal(body, &detail) == nil && detail.ProfileID == "p1" && detail.WorkspaceID == "shared", "workspace detail")
	code, body = request("GET", "/workspace/me", "p1", "shared", "")
	var me workspace.Workspace
	require(code == http.StatusOK && json.Unmarshal(body, &me) == nil && me.ProfileID == "p1" && me.WorkspaceID == "shared", "pair self inspection")
	code, _ = request("GET", "/workspace/me", "", "", "")
	require(code == http.StatusBadRequest, "self inspection requires pair")
	code, _ = request("GET", "/workspace/me", "p1", "missing", "")
	require(code == http.StatusNotFound, "unknown pair rejected")
	_, ok = bindings.ResolveOwned(workspace.WorkspaceKey{ProfileID: "p1", WorkspaceID: "shared"}, binding.Handle)
	require(ok, "same pair owns tab")
	_, ok = bindings.ResolveOwned(workspace.WorkspaceKey{ProfileID: "p2", WorkspaceID: "shared"}, binding.Handle)
	require(!ok, "profile tab isolation")
	_, ok = bindings.ResolveOwned(workspace.WorkspaceKey{ProfileID: "p1", WorkspaceID: "another"}, binding.Handle)
	require(!ok, "workspace tab isolation")
	restored, err := workspace.NewPairStore(dir)
	require(err == nil, "restore pair store")
	exact, found = restored.GetWorkspace("p1", " exact ")
	require(found && exact.WorkspaceID == " exact ", "exact identity survives restart")
	_, found = restored.GetWorkspace("p1", "exact")
	require(!found, "trimmed identity remains distinct after restart")
	_, ok = restored.GetWorkspace("p1", "shared")
	require(ok, "first pair survives restart")
	_, ok = restored.GetWorkspace("p2", "shared")
	require(ok, "second pair survives restart")
	var legacyConfig config.FileConfig
	require(json.Unmarshal([]byte(`{"sessions":{"agent":{"enabled":false,"mode":"off"}}}`), &legacyConfig) == nil, "legacy config read")
	require(!legacyConfig.Workspaces.WorkspaceEnabled() && legacyConfig.Workspaces.Mode == "off", "legacy disabled preserved")
	var mixedConfig config.FileConfig
	require(json.Unmarshal([]byte(`{"agents":{"enabled":false,"mode":"off"},"sessions":{"agent":{"enabled":true,"mode":"preferred"}}}`), &mixedConfig) == nil, "mixed config read")
	require(!mixedConfig.Workspaces.WorkspaceEnabled() && mixedConfig.Workspaces.Mode == "off", "canonical explicit values win")
	configPath := filepath.Join(dir, "config.json")
	require(os.WriteFile(configPath, []byte(`{"sessions":{"agent":{"enabled":false,"mode":"off"}}}`), 0600) == nil, "prepare legacy config")
	require(config.SaveFileConfig(&legacyConfig, configPath) == nil, "save migrated config")
	saved, err := os.ReadFile(configPath)
	require(err == nil, "read migrated config")
	var savedConfig map[string]json.RawMessage
	require(json.Unmarshal(saved, &savedConfig) == nil, "migrated config JSON")
	require(savedConfig["agents"] != nil, "canonical agent policy emitted")
	var sessionConfig map[string]json.RawMessage
	json.Unmarshal(savedConfig["sessions"], &sessionConfig)
	require(sessionConfig["agent"] != nil, "legacy policy preserved for rollback")
	var precedence config.FileConfig
	require(json.Unmarshal([]byte(`{"workspaces":{"enabled":false},"agents":{"enabled":true,"mode":"off"},"sessions":{"agent":{"mode":"preferred"}}}`), &precedence) == nil, "field-aware policy decode")
	require(!precedence.Workspaces.WorkspaceEnabled() && precedence.Workspaces.Mode == "off", "field-aware precedence")
	for _, invalid := range []string{`{"workspaces":{"mode":""}}`, `{"workspaces":{"mode":null}}`, `{"workspaces":{"enabled":null}}`, `{"workspaces":{"enabled":"true"}}`} {
		var value config.FileConfig
		require(json.Unmarshal([]byte(invalid), &value) != nil, "invalid explicit policy rejected")
	}
	// Existing obsolete lifetime values survive saves but never enter active policy.
	preservedPath := filepath.Join(dir, "preserved-config.json")
	require(os.WriteFile(preservedPath, []byte(`{"sessions":{"agent":{"enabled":true,"mode":"preferred","idleTimeoutSec":17,"maxLifetimeSec":29}},"workspaces":{"enabled":false,"mode":"off"}}`), 0600) == nil, "prepare rollback config")
	preservedInput, err := os.ReadFile(preservedPath)
	require(err == nil, "read original policy")
	var preservedConfig config.FileConfig
	err = json.Unmarshal(preservedInput, &preservedConfig)
	require(err == nil && !preservedConfig.Workspaces.WorkspaceEnabled(), "primary disabled policy wins")
	require(config.SaveFileConfig(&preservedConfig, preservedPath) == nil, "save rollback config")
	preservedBytes, err := os.ReadFile(preservedPath)
	require(err == nil, "read rollback config")
	var preserved map[string]any
	require(json.Unmarshal(preservedBytes, &preserved) == nil, "decode rollback config")
	legacyPolicy := preserved["sessions"].(map[string]any)["agent"].(map[string]any)
	require(legacyPolicy["enabled"] == true && legacyPolicy["mode"] == "preferred" && legacyPolicy["idleTimeoutSec"] == float64(17) && legacyPolicy["maxLifetimeSec"] == float64(29), "legacy session policy and lifetime values preserved")
	workspacePolicy := preserved["workspaces"].(map[string]any)
	require(workspacePolicy["enabled"] == false && workspacePolicy["mode"] == "off", "workspace policy current")
	agentPolicy := preserved["agents"].(map[string]any)
	require(agentPolicy["enabled"] == false && agentPolicy["mode"] == "off", "agents policy projection current")
	var unsupported config.FileConfig
	require(json.Unmarshal([]byte(`{"workspaces":{"mode":"required"}}`), &unsupported) == nil && len(config.ValidateFileConfig(&unsupported)) > 0, "required policy remains unsupported")

	fmt.Println("PASS: pair registration, list, detail, self inspection, restoration and binding isolation")
	fmt.Println("PASS: config backward read/save, policy precedence and validation")
}
