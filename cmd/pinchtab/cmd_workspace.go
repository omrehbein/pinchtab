package main

import (
	"fmt"
	"net/url"
	"os"

	"github.com/pinchtab/pinchtab/internal/cli/apiclient"
	"github.com/spf13/cobra"
)

func init() {
	workspaceCmd := &cobra.Command{Use: "workspace", Aliases: []string{"agent"}, Short: "Manage profile workspaces", GroupID: "primary"}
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
	infoCmd := &cobra.Command{Use: "info <workspace-id>", Short: "Show a profile workspace", Args: cobra.ExactArgs(1), Run: func(cmd *cobra.Command, args []string) {
		path := collection(cmd) + "/" + url.PathEscape(args[0])
		runCLI(func(rt cliRuntime) { apiclient.DoGlobalGet(rt.client, rt.base, path, nil) })
	}}
	listCmd := &cobra.Command{Use: "list", Short: "List unique workspaces in a profile", Run: func(cmd *cobra.Command, args []string) {
		path := collection(cmd)
		runCLI(func(rt cliRuntime) { apiclient.DoGlobalGet(rt.client, rt.base, path, nil) })
	}}
	createCmd := &cobra.Command{Use: "create", Short: "Register a profile workspace", Run: func(cmd *cobra.Command, args []string) {
		workspaceID, _ := cmd.Flags().GetString("workspace-id")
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
		runCLI(func(rt cliRuntime) { apiclient.DoGlobalPost(rt.client, rt.base, path, body) })
	}}
	createCmd.Flags().String("workspace-id", "", "Workspace ID (required)")
	createCmd.Flags().String("label", "", "Optional human-readable label")
	createCmd.Flags().String("browser", "", "Optional browser binding")
	workspaceCmd.AddCommand(infoCmd, listCmd, createCmd)
	rootCmd.AddCommand(workspaceCmd)
}
