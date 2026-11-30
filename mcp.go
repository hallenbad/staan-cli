package main

import (
	"fmt"

	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/ralphkuehnert/staan-cli/internal/config"
	"github.com/ralphkuehnert/staan-cli/internal/server"
)

// runMCP serves the web_search tool over stdio. It is meant to be launched by
// an MCP client rather than run directly, e.g.:
//
//	"command": "/path/to/staan",
//	"args": ["mcp"],
//	"env": { "STAAN_API_KEY": "..." }
func runMCP(args []string) error {
	client, err := config.NewClient()
	if err != nil {
		return err
	}

	s := server.New(client)

	if err := mcpserver.ServeStdio(s); err != nil {
		return fmt.Errorf("serve stdio: %w", err)
	}
	return nil
}
