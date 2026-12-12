package main

import (
	"fmt"
	"strings"

	"github.com/pinchtab/pinchtab/internal/mcp"
	"github.com/pinchtab/pinchtab/internal/workspace"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Start the MCP stdio server",
	Long:  "Start the Model Context Protocol stdio server and proxy browser actions to a running PinchTab instance.",
	// No subcommands to mistype, so the group guard cannot reach this one: an unrecognised
	// token here would otherwise start the server and ignore it.
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runMCP,
}

func init() {
	mcpCmd.Flags().String("profile-id", "", "Workspace profile identifier")
	mcpCmd.Flags().String("workspace-id", "", "Browser workspace identifier")
	_ = mcpCmd.Flags().MarkHidden("profile-id")
	_ = mcpCmd.Flags().MarkHidden("workspace-id")
	mcpCmd.GroupID = "primary"
	rootCmd.AddCommand(mcpCmd)
}

func runMCP(cmd *cobra.Command, _ []string) error {
	profileSet := cmd.Flags().Changed("profile-id")
	workspaceSet := cmd.Flags().Changed("workspace-id")
	key := workspace.WorkspaceKey{ProfileID: stringFlag(cmd, "profile-id"), WorkspaceID: stringFlag(cmd, "workspace-id")}
	if profileSet != workspaceSet || (profileSet && (strings.TrimSpace(key.ProfileID) == "" || strings.TrimSpace(key.WorkspaceID) == "")) {
		return fmt.Errorf("mcp: --profile-id and --workspace-id must both be provided and nonempty")
	}
	baseURL, err := resolveCLIBase()
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	mcp.Version = version
	if profileSet {
		return mcp.ServeForWorkspace(baseURL, key)
	}
	return mcp.Serve(baseURL)
}
