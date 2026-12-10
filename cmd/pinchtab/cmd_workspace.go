package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/pinchtab/pinchtab/internal/cli/apiclient"
	"github.com/pinchtab/pinchtab/internal/cli/output"
	"github.com/pinchtab/pinchtab/internal/server"
	"github.com/spf13/cobra"
)

type CredentialIssueResult struct {
	ID          string `json:"credentialId"`
	WorkspaceID string `json:"workspaceId"`
	ProfileID   string `json:"profileId"`
	Token       string `json:"token"`
	Status      string `json:"status"`
}

type credentialMetadataResponse struct {
	ProfileID   string                         `json:"profileId"`
	WorkspaceID string                         `json:"workspaceId"`
	Credentials []credentialMetadataProjection `json:"credentials"`
}

type credentialMetadataProjection struct {
	ID     string `json:"credentialId"`
	Status string `json:"status"`
}

type credentialMetadataDTO struct {
	ID          string          `json:"credentialId"`
	WorkspaceID string          `json:"workspaceId"`
	ProfileID   string          `json:"profileId"`
	Status      string          `json:"status"`
	Token       json.RawMessage `json:"token"`
	AgentID     json.RawMessage `json:"agentId"`
}

func printCredentialIssued(result CredentialIssueResult) {
	fmt.Println(result.Token)
	if result.ID != "" {
		output.Hint("credential id " + result.ID + " — revoke with: pinchtab workspace revoke --profile-id " + result.ProfileID + " " + result.WorkspaceID + " " + result.ID)
	}
}

func init() {
	workspaceCmd := &cobra.Command{Use: "workspace", Aliases: []string{"agent"}, Short: "Manage profile workspaces and credentials", GroupID: "primary"}
	workspaceCmd.PersistentFlags().String("profile-id", "", "Profile ID for workspace administration")
	collection := func(cmd *cobra.Command) string {
		profileID, _ := cmd.Flags().GetString("profile-id")
		if profileID == "" {
			profileID, _ = cmd.InheritedFlags().GetString("profile-id")
		}
		if profileID == "" {
			fmt.Fprintln(os.Stderr, "Error: --profile-id is required")
			os.Exit(1)
		}
		return "/profiles/" + url.PathEscape(profileID) + "/workspaces"
	}
	infoCmd := &cobra.Command{Use: "info [workspace-id]", Short: "Show own workspace identity or a profile workspace", Args: cobra.MaximumNArgs(1), Run: func(cmd *cobra.Command, args []string) {
		path := "/workspace/me"
		if len(args) == 1 {
			path = collection(cmd) + "/" + url.PathEscape(args[0])
		}
		runCLI(func(rt cliRuntime) { apiclient.DoGet(rt.client, rt.base, rt.token, path, nil) })
	}}
	listCmd := &cobra.Command{Use: "list", Short: "List unique workspaces in a profile", Run: func(cmd *cobra.Command, args []string) {
		path := collection(cmd)
		runCLI(func(rt cliRuntime) { apiclient.DoGet(rt.client, rt.base, rt.token, path, nil) })
	}}
	createCmd := &cobra.Command{Use: "create", Short: "Register a profile workspace and issue a credential", Run: func(cmd *cobra.Command, args []string) {
		workspaceID, _ := cmd.Flags().GetString("workspace-id")
		legacyID, _ := cmd.Flags().GetString("agent-id")
		if cmd.Flags().Changed("workspace-id") && cmd.Flags().Changed("agent-id") && workspaceID != legacyID {
			fmt.Fprintln(os.Stderr, "Error: --workspace-id and --agent-id contain conflicting owner identities")
			os.Exit(1)
		}
		if !cmd.Flags().Changed("workspace-id") {
			workspaceID = legacyID
		}
		if workspaceID == "" {
			fmt.Fprintln(os.Stderr, "Error: --workspace-id is required")
			os.Exit(1)
		}
		path := collection(cmd)
		label, _ := cmd.Flags().GetString("label")
		browser, _ := cmd.Flags().GetString("browser")
		body := map[string]any{"workspaceId": workspaceID}
		if label != "" {
			body["label"] = label
		}
		if browser != "" {
			body["browser"] = browser
		}
		runCLIEnsuringServerNoBrowser("workspace create", func(rt cliRuntime) {
			status, raw, _ := apiclient.DoPostQuietWithStatus(rt.client, rt.base, rt.token, path, body)
			if status >= 400 {
				exitWorkspaceUnavailable(raw)
				apiclient.ExitWithAPIError(status, raw)
			}
			issueWorkspaceCredential(rt, cmd, path+"/"+url.PathEscape(workspaceID)+"/credentials")
		})
	}}
	createCmd.Flags().String("workspace-id", "", "Workspace ID (required)")
	createCmd.Flags().String("agent-id", "", "Legacy alias for --workspace-id")
	createCmd.Flags().String("label", "", "Optional human-readable label")
	createCmd.Flags().String("browser", "", "Optional browser binding")
	addJSONFlag(createCmd)
	credentialCmd := &cobra.Command{Use: "credential <workspace-id>", Short: "Issue another credential for an existing profile workspace", Args: cobra.ExactArgs(1), Run: func(cmd *cobra.Command, args []string) {
		path := collection(cmd) + "/" + url.PathEscape(args[0]) + "/credentials"
		runCLI(func(rt cliRuntime) { issueWorkspaceCredential(rt, cmd, path) })
	}}
	addJSONFlag(credentialCmd)
	credentialsCmd := &cobra.Command{
		Use:           "credentials <workspace-id>",
		Short:         "List credential metadata for a profile workspace",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			profileID, _ := cmd.Flags().GetString("profile-id")
			if profileID == "" {
				profileID, _ = cmd.InheritedFlags().GetString("profile-id")
			}
			return readWorkspaceCredentials(cmd, profileID, args[0])
		},
	}
	revokeCmd := &cobra.Command{Use: "revoke <workspace-id> <credential-id>", Short: "Revoke one profile workspace credential", Args: cobra.ExactArgs(2), Run: func(cmd *cobra.Command, args []string) {
		path := collection(cmd) + "/" + url.PathEscape(args[0]) + "/credentials/" + url.PathEscape(args[1]) + "/revoke"
		runCLI(func(rt cliRuntime) { apiclient.DoPost(rt.client, rt.base, rt.token, path, nil) })
	}}
	workspaceCmd.AddCommand(infoCmd, listCmd, createCmd, credentialCmd, credentialsCmd, revokeCmd)
	rootCmd.AddCommand(workspaceCmd)
}

func issueWorkspaceCredential(rt cliRuntime, cmd *cobra.Command, path string) {
	status, raw, _ := apiclient.DoPostQuietWithStatus(rt.client, rt.base, rt.token, path, nil)
	if status >= 400 {
		exitWorkspaceUnavailable(raw)
		apiclient.ExitWithAPIError(status, raw)
	}
	var result CredentialIssueResult
	if err := json.Unmarshal(raw, &result); err != nil || result.Token == "" {
		fmt.Fprintln(os.Stderr, "Error: failed to parse workspace credential response")
		os.Exit(1)
	}
	if result.Status != "active" {
		fmt.Fprintf(os.Stderr, "Error: credential is %s\n", result.Status)
		os.Exit(1)
	}
	if jsonOutput, _ := cmd.Flags().GetBool("json"); jsonOutput {
		apiclient.PrintAndDecode(raw)
		return
	}
	printCredentialIssued(result)
}

func workspaceCredentialsRuntime() (cliRuntime, error) {
	for _, name := range []string{"BROWSER_WORKSPACE_TOKEN", "PINCHTAB_AGENT_TOKEN", "PINCHTAB_SESSION"} {
		if os.Getenv(name) != "" {
			return cliRuntime{}, fmt.Errorf("%s must be unset for workspace credentials", name)
		}
	}
	token := os.Getenv("PINCHTAB_TOKEN")
	if token == "" {
		return cliRuntime{}, errors.New("PINCHTAB_TOKEN is required for workspace credentials")
	}
	cfg := loadConfig()
	base, err := resolveBaseURL(resolveDefaultCLIBase(cfg))
	if err != nil {
		return cliRuntime{}, err
	}
	return cliRuntime{client: newCLIHTTPClient(resolveCLIAgentID()), base: base, token: token}, nil
}

func readWorkspaceCredentials(cmd *cobra.Command, profileID, workspaceID string) error {
	if strings.TrimSpace(profileID) == "" {
		return errors.New("--profile-id is required")
	}
	if strings.TrimSpace(workspaceID) == "" {
		return errors.New("workspace-id is required")
	}
	rt, err := workspaceCredentialsRuntime()
	if err != nil {
		return err
	}
	path := "/profiles/" + url.PathEscape(profileID) + "/workspaces/" + url.PathEscape(workspaceID) + "/credentials"
	status, raw, err := apiclient.DoGetQuietE(rt.client, rt.base, rt.token, path, nil, apiclient.WithHeaders(map[string]string{"Authorization": "Bearer " + rt.token}))
	if err != nil {
		return errors.New("workspace credentials request failed")
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("workspace credentials request failed with HTTP %d", status)
	}
	var credentials []credentialMetadataDTO
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&credentials); err != nil || credentials == nil {
		return errors.New("invalid workspace credentials response")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("invalid workspace credentials response")
	}
	result := credentialMetadataResponse{ProfileID: profileID, WorkspaceID: workspaceID, Credentials: make([]credentialMetadataProjection, 0, len(credentials))}
	seen := make(map[string]struct{}, len(credentials))
	for _, credential := range credentials {
		id := strings.TrimSpace(credential.ID)
		if credential.Token != nil || credential.AgentID != nil || id == "" || credential.ProfileID != profileID || credential.WorkspaceID != workspaceID || (credential.Status != "active" && credential.Status != "revoked") {
			return errors.New("invalid workspace credentials response")
		}
		if _, duplicate := seen[id]; duplicate {
			return errors.New("invalid workspace credentials response")
		}
		seen[id] = struct{}{}
		result.Credentials = append(result.Credentials, credentialMetadataProjection{ID: credential.ID, Status: credential.Status})
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
}

// workspaceUnavailableAdvice keeps unavailable-policy and bridge remedies distinct.
// Legacy error codes remain wire compatibility inputs.
func workspaceUnavailableAdvice(rawBody []byte) (message, hint, remedy string, ok bool) {
	var resp struct {
		Code    string `json:"code"`
		Error   string `json:"error"`
		Details struct {
			Hint   string `json:"hint"`
			Remedy string `json:"remedy"`
		} `json:"details"`
	}
	if json.Unmarshal(rawBody, &resp) != nil {
		return "", "", "", false
	}
	switch resp.Code {
	case server.CodeSessionsUnavailableInBridgeMode, server.CodeSessionsDisabled:
		return resp.Error, resp.Details.Hint, resp.Details.Remedy, true
	}
	return "", "", "", false
}

func exitWorkspaceUnavailable(rawBody []byte) {
	message, hint, remedy, ok := workspaceUnavailableAdvice(rawBody)
	if !ok {
		return
	}
	fmt.Fprintf(os.Stderr, "Error: %s\n", message)
	if hint != "" {
		output.Hint(hint)
	}
	if remedy != "" {
		output.Hint(remedy)
	}
	os.Exit(1)
}
