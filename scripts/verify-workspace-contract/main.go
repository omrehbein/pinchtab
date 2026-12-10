// Run with go run ./scripts/verify-workspace-contract. This is an in-process contract smoke, not a unit-test suite.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/pinchtab/pinchtab/internal/workspace"

	"github.com/pinchtab/pinchtab/internal/cli"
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
	// Isolate credential inputs from the launching process; restore exact values on exit.
	for _, name := range []string{"BROWSER_WORKSPACE_TOKEN", "PINCHTAB_AGENT_TOKEN", "PINCHTAB_SESSION"} {
		value, present := os.LookupEnv(name)
		defer func() {
			if present {
				require(os.Setenv(name, value) == nil, "restore credential environment")
			} else {
				require(os.Unsetenv(name) == nil, "restore absent credential environment")
			}
		}()
		require(os.Unsetenv(name) == nil, "isolate credential environment")
	}
	dir, err := os.MkdirTemp("", "workspace-contract-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	if len(os.Args) > 1 {
		verifyCLIWorkspaceAliases(os.Args[1], dir)
	}
	path := filepath.Join(dir, "credentials.json")
	hash := sha256.Sum256([]byte("legacy-secret"))
	legacy := map[string]any{"sessions": []any{map[string]any{"id": "legacy-id", "agentId": "shared", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "active"}}}
	data, _ := json.Marshal(legacy)
	if err := os.WriteFile(path, data, 0600); err != nil {
		panic(err)
	}
	cfg := workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: path}
	store := workspace.NewStore(cfg)
	old, ok := store.AuthenticateWithoutTouch("legacy-secret")
	require(ok && old.WorkspaceID == "shared", "legacy credential import")
	bindings := orchestrator.NewBindings(nil)
	binding, ok := bindings.BindTab(workspace.WorkspaceKey{ProfileID: "p1", WorkspaceID: "shared"}, "instance", "target")
	require(ok, "bind tab")
	api := dashboard.NewWorkspaceAPI(store, []string{"chrome"})
	api.SetProfileExists(func(id string) bool { return id == "p1" || id == "p2" || id == "agents" || id == "agents-team" })
	api.SetPrincipalTabSource(bindings.PrincipalTabIDs)
	mux := http.NewServeMux()
	api.RegisterHandlers(mux)
	runtime := &config.RuntimeConfig{Token: "admin-secret"}
	handler := handlers.AuthMiddlewareWithSessions(config.NewLive(runtime), nil, store, mux)
	request := func(method, path, token, body string) (int, []byte) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	code, _ := request("POST", "/profiles/p1/agents", "Bearer admin-secret", `{"agentId":"shared"}`)
	require(code == 200, "idempotent legacy identity registration")
	code, _ = request("POST", "/profiles/p2/agents", "Bearer admin-secret", `{"agentId":"shared"}`)
	require(code == 201, "same agent in second profile")
	issue := func(profile string) map[string]any {
		code, body := request("POST", "/profiles/"+profile+"/agents/shared/credentials", "Bearer admin-secret", "")
		require(code == 201, "credential issuance")
		var value map[string]any
		require(json.Unmarshal(body, &value) == nil, "credential JSON")
		require(value["token"] != "" && value["credentialId"] != "", "credential fields")
		return value
	}
	first, second, other := issue("p1"), issue("p1"), issue("p2")
	code, body := request("GET", "/agent/me", "Agent "+first["token"].(string), "")
	require(code == 200, "agent authentication")
	var me map[string]any
	json.Unmarshal(body, &me)
	require(me["profileId"] == "p1" && me["agentId"] == "shared" && me["credentialId"] == first["credentialId"], "identity separate from credential")
	code, _ = request("GET", "/agent/me", "Session "+first["token"].(string), "")
	require(code == 200, "legacy scheme compatibility")
	code, _ = request("GET", "/profiles/p1/agents", "Agent "+first["token"].(string), "")
	require(code == 403, "agent cannot manage identities")
	code, _ = request("POST", "/profiles/p2/agents/shared/credentials/"+first["credentialId"].(string)+"/revoke", "Bearer admin-secret", "")
	require(code == 404, "cross-profile credential revoke denied")
	code, body = request("POST", "/profiles/p1/agents/shared/credentials/"+first["credentialId"].(string)+"/revoke", "Bearer admin-secret", "")
	require(code == 200 && strings.Contains(string(body), binding.Handle), "revocation preserves principal tab")
	code, _ = request("GET", "/agent/me", "Agent "+first["token"].(string), "")
	require(code == 401, "revoked credential rejected")
	code, _ = request("GET", "/agent/me", "Agent "+second["token"].(string), "")
	require(code == 200, "second credential survives")
	code, body = request("GET", "/profiles/p1/agents", "Bearer admin-secret", "")
	require(code == 200, "list agents")
	var identities []workspace.Workspace
	json.Unmarshal(body, &identities)
	require(len(identities) == 1, "credentials do not duplicate identity")
	_, ok = bindings.ResolveOwned(workspace.WorkspaceKey{ProfileID: "p1", WorkspaceID: "shared"}, binding.Handle)
	require(ok, "same principal shares tab")
	_, ok = bindings.ResolveOwned(workspace.WorkspaceKey{ProfileID: "p2", WorkspaceID: "shared"}, binding.Handle)
	require(!ok, "profile tab isolation")
	_, ok = bindings.ResolveOwned(workspace.WorkspaceKey{ProfileID: "p1", WorkspaceID: "another"}, binding.Handle)
	require(!ok, "agent tab isolation")
	restored := workspace.NewStore(cfg)
	_, ok = restored.AuthenticateWithoutTouch(first["token"].(string))
	require(!ok, "revocation survives restart")
	_, ok = restored.AuthenticateWithoutTouch(second["token"].(string))
	require(ok, "credential survives restart")
	_, ok = restored.AuthenticateWithoutTouch(other["token"].(string))
	require(ok, "second profile survives restart")
	_, ok = restored.GetWorkspace("p1", "shared")
	require(ok, "identity survives restart")
	code, body = request("GET", "/profiles/p1/agents/shared/credentials", "Bearer admin-secret", "")
	require(code == 200 && !strings.Contains(string(body), "tokenHash") && !strings.Contains(string(body), second["token"].(string)), "credential list hides secrets")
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
	conflictPath := filepath.Join(dir, "mixed-credentials.json")
	canonicalHash := sha256.Sum256([]byte("canonical-secret"))
	conflicting := map[string]any{
		"sessions":    []any{map[string]any{"id": "same-id", "agentId": "shared", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "active"}},
		"credentials": []any{map[string]any{"credentialId": "same-id", "agentId": "shared", "profileId": "p1", "tokenHash": hex.EncodeToString(canonicalHash[:]), "status": "revoked"}},
	}
	mixed, _ := json.Marshal(conflicting)
	require(os.WriteFile(conflictPath, mixed, 0600) == nil, "prepare mixed credentials")
	merged := workspace.NewStore(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: conflictPath})
	_, ok = merged.AuthenticateWithoutTouch("legacy-secret")
	require(!ok, "canonical credential supersedes legacy token index")
	const exactToken = " primary-token "
	require(os.Setenv("BROWSER_WORKSPACE_TOKEN", exactToken) == nil, "set primary process token")
	primary, resolveErr := cli.WorkspaceTokenFromEnv()
	require(resolveErr == nil && primary == exactToken, "primary token preserves exact bytes")
	require(os.Setenv("PINCHTAB_AGENT_TOKEN", exactToken) == nil, "set equal agent alias")
	require(os.Setenv("PINCHTAB_SESSION", exactToken) == nil, "set equal session alias")
	primary, resolveErr = cli.WorkspaceTokenFromEnv()
	require(resolveErr == nil && primary == exactToken, "equal primary and legacy aliases accepted")
	require(os.Setenv("PINCHTAB_SESSION", "different-token") == nil, "set conflicting legacy alias")
	primary, resolveErr = cli.WorkspaceTokenFromEnv()
	require(resolveErr != nil && primary == "" && !strings.Contains(resolveErr.Error(), exactToken) && !strings.Contains(resolveErr.Error(), "different-token"), "conflict rejects without credential disclosure")
	require(os.Unsetenv("BROWSER_WORKSPACE_TOKEN") == nil, "clear primary process token")
	require(os.Setenv("PINCHTAB_AGENT_TOKEN", "canonical-token") == nil, "set canonical process token")
	require(os.Setenv("PINCHTAB_SESSION", "legacy-token") == nil, "set legacy process token")
	_, err = cli.WorkspaceTokenFromEnv()
	require(err != nil, "conflicting environment credentials rejected")
	require(os.Unsetenv("PINCHTAB_AGENT_TOKEN") == nil, "clear canonical process token")
	resolved, err := cli.WorkspaceTokenFromEnv()
	require(err == nil && resolved == "legacy-token", "legacy environment compatibility")

	// Primary endpoints address the same exact owner pair as compatibility routes.
	code, body = request("POST", "/profiles/p1/workspaces", "Bearer admin-secret", `{"workspaceId":"shared","agentId":"shared"}`)
	require(code == 200 && strings.Contains(string(body), "workspaceId") && !strings.Contains(string(body), "agentId"), "primary registration and DTO")
	code, _ = request("POST", "/profiles/p1/workspaces", "Bearer admin-secret", `{"workspaceId":"shared","agentId":"different"}`)
	require(code == 400, "conflicting identity aliases rejected")
	code, _ = request("POST", "/profiles/p1/workspaces", "Bearer admin-secret", `{"workspaceId":" exact "}`)
	require(code == 201, "exact owner registration")
	exact, found := store.GetWorkspace("p1", " exact ")
	require(found && exact.WorkspaceID == " exact ", "owner value not trimmed")
	_, found = store.GetWorkspace("p1", "exact")
	require(!found, "trimmed owner is distinct")
	code, body = request("GET", "/workspace/me", "Workspace "+second["token"].(string), "")
	require(code == 200 && strings.Contains(string(body), "workspaceId"), "primary authentication and self inspection")
	code, _ = request("GET", "/profiles/p1/workspaces", "Workspace "+second["token"].(string), "")
	require(code == 403, "primary credential cannot manage")
	code, body = request("GET", "/profiles/p1/workspaces/shared/credentials", "Bearer admin-secret", "")
	require(code == 200 && !strings.Contains(string(body), "tokenHash") && !strings.Contains(string(body), "agentId"), "primary credential DTO hides aliases and secrets")
	var precedence config.FileConfig
	require(json.Unmarshal([]byte(`{"workspaces":{"enabled":false},"agents":{"enabled":true,"mode":"off"},"sessions":{"agent":{"mode":"preferred"}}}`), &precedence) == nil, "field-aware policy decode")
	require(!precedence.Workspaces.WorkspaceEnabled() && precedence.Workspaces.Mode == "off", "field-aware precedence")
	for _, invalid := range []string{`{"workspaces":{"mode":""}}`, `{"workspaces":{"mode":null}}`, `{"workspaces":{"enabled":null}}`, `{"workspaces":{"enabled":"true"}}`} {
		var value config.FileConfig
		require(json.Unmarshal([]byte(invalid), &value) != nil, "invalid explicit policy rejected")
	}
	// An older reader sees fresh revocations from the compatibility projections.
	snapshot, err := os.ReadFile(path)
	require(err == nil, "read current snapshot")
	var projection map[string]json.RawMessage
	require(json.Unmarshal(snapshot, &projection) == nil && projection["workspaces"] != nil && projection["agents"] != nil, "canonical and legacy workspace snapshots")
	downgraded := map[string]json.RawMessage{"agents": projection["agents"], "sessions": projection["sessions"]}
	downgradeBytes, _ := json.Marshal(downgraded)
	downgradePath := filepath.Join(dir, "downgrade.json")
	require(os.WriteFile(downgradePath, downgradeBytes, 0600) == nil, "write legacy-only projection")
	rollbackStore := workspace.NewStore(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: downgradePath})
	_, ok = rollbackStore.Authenticate(first["token"].(string))
	require(!ok, "downgrade retains revoked status")
	require(rollbackStore.Revoke(second["credentialId"].(string)), "revoke in downgraded projection")
	upgraded := workspace.NewStore(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: downgradePath})
	_, ok = upgraded.Authenticate(second["token"].(string))
	require(!ok, "re-upgrade retains subsequent revocation")
	require(len(bindings.PrincipalTabIDs("p1", "shared")) == 1, "all revocations preserve tabs")

	legacyImportPath := filepath.Join(dir, "legacy-order.json")
	legacyRecords := []any{
		map[string]any{"id": "later", "agentId": "owner", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "active", "createdAt": "2026-02-01T00:00:00Z", "label": "later"},
		map[string]any{"id": "earlier", "agentId": "owner", "profileId": "p1", "tokenHash": hex.EncodeToString(canonicalHash[:]), "status": "active", "createdAt": "2026-01-01T00:00:00Z", "label": "earlier"},
		map[string]any{"id": "legacy-owner", "agentId": " ", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "revoked"},
	}
	legacyBytes, _ := json.Marshal(map[string]any{"sessions": legacyRecords})
	require(os.WriteFile(legacyImportPath, legacyBytes, 0600) == nil, "prepare oldest import records")
	imported := workspace.NewStore(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: legacyImportPath})
	earliest, found := imported.GetWorkspace("p1", "owner")
	require(found && earliest.Label == "earlier" && earliest.CreatedAt.Format("2006-01-02") == "2026-01-01", "credential-only owner uses earliest timestamp irrespective of order")
	_, found = imported.GetWorkspace("p1", "legacy-owner")
	require(found, "oldest blank owner falls back to exact credential ID")
	imported.UpdateConfig(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: legacyImportPath})
	imported = workspace.NewStore(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: legacyImportPath})
	_, found = imported.GetWorkspace("p1", "legacy-owner")
	require(found, "legacy blank-owner import survives save and restart")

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
	require(legacyPolicy["enabled"] == false && legacyPolicy["mode"] == "off" && legacyPolicy["idleTimeoutSec"] == float64(17) && legacyPolicy["maxLifetimeSec"] == float64(29), "legacy authentication projections current and lifetime values preserved")
	require(preserved["agents"].(map[string]any)["enabled"] == false, "agents rollback policy current")
	var unsupported config.FileConfig
	require(json.Unmarshal([]byte(`{"workspaces":{"mode":"required"}}`), &unsupported) == nil && len(config.ValidateFileConfig(&unsupported)) > 0, "required policy remains unsupported")

	// User-controlled owner names never select a legacy response adapter.
	for _, profileID := range []string{"agents", "agents-team", "p1"} {
		base := "/profiles/" + profileID
		code, body = request("POST", base+"/workspaces", "Bearer admin-secret", `{"workspaceId":"agents-owned"}`)
		require(code == 201 && !strings.Contains(string(body), `"agentId"`), "primary registration excludes legacy alias for "+profileID)
		for _, path := range []string{base + "/workspaces", base + "/workspaces/agents-owned"} {
			code, body = request("GET", path, "Bearer admin-secret", "")
			require(code == 200 && !strings.Contains(string(body), `"agentId"`), "primary inspection excludes legacy alias for "+path)
		}
		code, body = request("POST", base+"/workspaces/agents-owned/credentials", "Bearer admin-secret", "")
		require(code == 201 && !strings.Contains(string(body), `"agentId"`), "primary issuance excludes legacy alias")
		code, body = request("GET", base+"/workspaces/agents-owned/credentials", "Bearer admin-secret", "")
		require(code == 200 && !strings.Contains(string(body), `"agentId"`), "primary credential list excludes legacy alias")
		code, body = request("GET", base+"/agents/agents-owned", "Bearer admin-secret", "")
		require(code == 200 && strings.Contains(string(body), `"agentId":"agents-owned"`), "legacy inspection keeps alias")
		code, body = request("POST", base+"/agents/agents-owned/credentials", "Bearer admin-secret", "")
		require(code == 201 && strings.Contains(string(body), `"agentId":"agents-owned"`), "legacy credential issuance keeps alias")
	}

	// Explicit invalid primary identities cannot fall back to a valid legacy alias.
	for _, primary := range []string{"null", `""`, `" "`, "7", "{}"} {
		code, _ = request("POST", "/profiles/p1/workspaces", "Bearer admin-secret", `{"workspaceId":`+primary+`,"agentId":"null-fallback"}`)
		require(code == 400, "invalid primary registration rejected: "+primary)
		_, exists := store.GetWorkspace("p1", "null-fallback")
		require(!exists, "invalid primary registration does not create alias owner")
		record := map[string]any{"credentialId": "invalid-primary", "workspaceId": json.RawMessage(primary), "agentId": "legacy-fallback", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "active"}
		encoded, _ := json.Marshal(map[string]any{"credentials": []any{record}})
		invalidPath := filepath.Join(dir, "invalid-primary.json")
		require(os.WriteFile(invalidPath, encoded, 0600) == nil, "prepare explicit primary credential")
		invalidStore := workspace.NewStore(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: invalidPath})
		_, authenticated := invalidStore.Authenticate("legacy-secret")
		require(!authenticated && len(invalidStore.List()) == 0, "invalid primary credential cannot select legacy owner: "+primary)
		legacyRecord := map[string]any{"id": "invalid-primary", "agentId": "legacy-fallback", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "active"}
		encoded, _ = json.Marshal(map[string]any{"credentials": []any{record}, "sessions": []any{legacyRecord}})
		require(os.WriteFile(invalidPath, encoded, 0600) == nil, "prepare invalid primary with active legacy projection")
		invalidStore = workspace.NewStore(workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: invalidPath})
		_, authenticated = invalidStore.Authenticate("legacy-secret")
		require(!authenticated && len(invalidStore.List()) == 0, "invalid primary suppresses active legacy projection: "+primary)
	}
	for _, reversed := range []bool{false, true} {
		duplicates := []any{
			map[string]any{"credentialId": "duplicate-a", "workspaceId": "owner-a", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "active"},
			map[string]any{"credentialId": "duplicate-b", "workspaceId": "owner-b", "profileId": "p2", "tokenHash": hex.EncodeToString(hash[:]), "status": "revoked"},
			map[string]any{"credentialId": "duplicate-c", "workspaceId": "owner-c", "profileId": "p1", "tokenHash": hex.EncodeToString(hash[:]), "status": "active"},
		}
		if reversed {
			duplicates[0], duplicates[2] = duplicates[2], duplicates[0]
		}
		encoded, _ := json.Marshal(map[string]any{"credentials": duplicates})
		duplicatePath := filepath.Join(dir, "duplicate-hashes.json")
		require(os.WriteFile(duplicatePath, encoded, 0600) == nil, "prepare duplicate token hashes")
		duplicateConfig := workspace.Config{Enabled: true, Mode: workspace.ModePreferred, PersistPath: duplicatePath}
		duplicateStore := workspace.NewStore(duplicateConfig)
		_, authenticated := duplicateStore.Authenticate("legacy-secret")
		require(!authenticated, "duplicate hash cannot select owner by record order")
		for _, credential := range duplicateStore.List() {
			require(credential.Status == workspace.StatusRevoked, "all ambiguous credentials revoked")
		}
		duplicateStore.UpdateConfig(duplicateConfig)
		savedDuplicates, err := os.ReadFile(duplicatePath)
		require(err == nil, "read persisted duplicate revocations")
		var duplicateSnapshot map[string]json.RawMessage
		require(json.Unmarshal(savedDuplicates, &duplicateSnapshot) == nil, "decode duplicate snapshot")
		for _, name := range []string{"credentials", "sessions"} {
			var records []map[string]any
			require(json.Unmarshal(duplicateSnapshot[name], &records) == nil && len(records) == 3, "all duplicate credentials persisted in "+name)
			for _, record := range records {
				require(record["status"] == workspace.StatusRevoked, "persisted compatibility projection revokes ambiguous hash")
			}
		}
		duplicateStore = workspace.NewStore(duplicateConfig)
		_, authenticated = duplicateStore.Authenticate("legacy-secret")
		require(!authenticated, "duplicate hash remains revoked after persistence round trip")
	}
	fmt.Println("PASS: malformed primary suppresses legacy projection and duplicate token hashes remain revoked across reload")
	code, body = request("POST", "/profiles/p1/workspaces", "Bearer admin-secret", `{"agentId":"absent-primary"}`)
	require(code == 201 && strings.Contains(string(body), `"workspaceId":"absent-primary"`), "absent primary registration retains legacy fallback")
	fmt.Println("PASS: explicit null/invalid primary identities never select legacy aliases; absent primary remains compatible")

	fmt.Println("PASS: registered routes select aliases independently of agents-prefixed profile and workspace values")

	fmt.Println("PASS: legacy blank-owner fallback and earliest credential-only owner synthesis survive round trip")

	fmt.Println("PASS: primary Workspace routes/auth/DTOs, exact owner values, conflicting aliases, policy precedence/invalid values, downgrade/re-upgrade revocation")

	fmt.Println("PASS: config backward read/save, explicit disabled policy, legacy import, agent API, auth schemes, credential separation, revocation, persistence, profile and agent tab isolation")
}
