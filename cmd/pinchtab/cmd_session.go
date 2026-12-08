package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/pinchtab/pinchtab/internal/cli"
	"github.com/pinchtab/pinchtab/internal/cli/apiclient"
	"github.com/pinchtab/pinchtab/internal/cli/output"
	"github.com/pinchtab/pinchtab/internal/server"
	"github.com/spf13/cobra"
)

type sessionCreateResult struct {
	ID        string `json:"id"`
	AgentID   string `json:"agentId"`
	ProfileID string `json:"profileId"`
	Token     string `json:"sessionToken"`
	Status    string `json:"status"`
}

func printSessionCreated(result sessionCreateResult) {
	fmt.Println(result.Token)
	if result.ID != "" {
		output.Hint("session id " + result.ID + " — revoke takes the id: pinchtab session revoke " + result.ID)
	}
}

func init() {
	sessionCmd := &cobra.Command{Use: "session", Short: "Browser workspace management", GroupID: "primary"}
	infoCmd := &cobra.Command{Use: "info", Short: "Show current browser workspace details", Run: func(cmd *cobra.Command, args []string) {
		if os.Getenv("PINCHTAB_SESSION") == "" {
			fmt.Fprintln(os.Stderr, "Error: no session set")
			output.Hint(cli.NoSessionHint)
			os.Exit(1)
		}
		runCLI(func(rt cliRuntime) { apiclient.DoGet(rt.client, rt.base, rt.token, "/sessions/me", nil) })
	}}
	listCmd := &cobra.Command{Use: "list", Short: "List browser workspaces", Run: func(cmd *cobra.Command, args []string) {
		runCLI(func(rt cliRuntime) { apiclient.DoGet(rt.client, rt.base, rt.token, "/sessions", nil) })
	}}
	createCmd := &cobra.Command{Use: "create", Short: "Create a browser workspace", Run: func(cmd *cobra.Command, args []string) {
		agentID, _ := cmd.Flags().GetString("agent-id")
		profileID, _ := cmd.Flags().GetString("profile-id")
		label, _ := cmd.Flags().GetString("label")
		jsonOutput, _ := cmd.Flags().GetBool("json")
		if agentID == "" {
			fmt.Fprintln(os.Stderr, "Error: --agent-id is required")
			os.Exit(1)
		}
		if profileID == "" {
			fmt.Fprintln(os.Stderr, "Error: --profile-id is required")
			os.Exit(1)
		}
		body := map[string]any{"agentId": agentID, "profileId": profileID}
		if label != "" {
			body["label"] = label
		}
		runCLIEnsuringServerNoBrowser("session create", func(rt cliRuntime) {
			if jsonOutput {
				apiclient.DoPost(rt.client, rt.base, rt.token, "/sessions", body)
				return
			}
			statusCode, rawBody, _ := apiclient.DoPostQuietWithStatus(rt.client, rt.base, rt.token, "/sessions", body)
			if statusCode >= 400 {
				exitSessionUnavailable(rawBody)
				apiclient.ExitWithAPIError(statusCode, rawBody)
			}
			var result sessionCreateResult
			if err := json.Unmarshal(rawBody, &result); err != nil {
				fmt.Fprintln(os.Stderr, "Error: failed to parse session response")
				os.Exit(1)
			}
			if result.Status != "active" {
				fmt.Fprintf(os.Stderr, "Error: session is %s\n", result.Status)
				os.Exit(1)
			}
			printSessionCreated(result)
		})
	}}
	createCmd.Flags().String("agent-id", "", "Immutable agent ID (required)")
	createCmd.Flags().String("profile-id", "", "Immutable profile ID for the agent (required)")
	createCmd.Flags().String("label", "", "Optional human-readable label")
	addJSONFlag(createCmd)

	revokeCmd := &cobra.Command{
		Use:   "revoke <session-id>",
		Short: "Revoke a browser workspace",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			runCLI(func(rt cliRuntime) {
				apiclient.DoPost(rt.client, rt.base, rt.token, "/sessions/"+args[0]+"/revoke", nil)
			})
		},
	}

	sessionCmd.AddCommand(infoCmd, listCmd, createCmd, revokeCmd)
	rootCmd.AddCommand(sessionCmd)
}

// exitSessionUnavailable renders the two states in which the session family exists but is
// not mounted, each with the remedy that can actually succeed there. It decides on the
// CODE: the three states used to share a bare 404, so keying off the status printed a
// config edit at bridge users, for whom no config value mounts the route.
//
// Anything else — including an unrecognised code and a genuinely unknown path, which
// carries no code at all — falls through to the generic API error. A permissive default
// here would silently reuse the config remedy for the next mode, which is the conflation
// this replaced.
// Both halves are read because only one state has a remedy: enabling agent sessions on a
// full server is a file edit plus a restart, which is not one command, so that state carries
// its guidance as a hint. A reader of the remedy alone would print nothing there.
func sessionUnavailableAdvice(rawBody []byte) (message, hint, remedy string, ok bool) {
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

func exitSessionUnavailable(rawBody []byte) {
	message, hint, remedy, ok := sessionUnavailableAdvice(rawBody)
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
