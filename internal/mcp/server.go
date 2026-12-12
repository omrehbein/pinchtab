package mcp

import (
	"fmt"

	"github.com/mark3labs/mcp-go/server"
	"github.com/pinchtab/pinchtab/internal/workspace"
)

// Version is the MCP server version, set at build time.
var Version = "dev"

// NewServer creates a fully configured MCP server with all PinchTab tools registered.
func NewServer(baseURL, token string) *server.MCPServer {
	return newServer(NewClient(baseURL, token))
}

// NewServerForWorkspace registers all MCP tools for the caller's workspace pair.
func NewServerForWorkspace(baseURL string, key workspace.WorkspaceKey) *server.MCPServer {
	return newServer(NewClientForWorkspace(baseURL, key))
}

func newServer(c *Client) *server.MCPServer {
	s := server.NewMCPServer(
		"PinchTab",
		Version,
		server.WithToolCapabilities(false),
		server.WithRecovery(),
	)

	tools := allTools()
	handlers := handlerMap(c)

	for _, tool := range tools {
		h, ok := handlers[tool.Name]
		if !ok {
			panic(fmt.Sprintf("mcp: no handler for tool %q", tool.Name))
		}
		s.AddTool(tool, h)
	}

	return s
}

// Serve starts the MCP server on stdio.
func Serve(baseURL, token string) error {
	s := NewServer(baseURL, token)
	return server.ServeStdio(s)
}

// ServeForWorkspace starts the MCP stdio server with the caller's workspace pair.
func ServeForWorkspace(baseURL string, key workspace.WorkspaceKey) error {
	return server.ServeStdio(NewServerForWorkspace(baseURL, key))
}
