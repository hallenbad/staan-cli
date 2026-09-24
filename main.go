// Command staan-mcp runs a Model Context Protocol server that exposes the
// Staan web search API as a tool for LLM agents.
//
// The API key is read from the STAAN_API_KEY environment variable and sent as
// a Bearer token. The server speaks MCP over stdio, so it is meant to be
// launched by an MCP client (Claude, Crush, etc.) rather than run directly.
//
// Optional environment variables:
//
//	STAAN_API_BASE_URL  override the API base URL
//	STAAN_TIMEOUT       HTTP timeout, e.g. "10s" (default 10s)
package main

import (
	"fmt"
	"os"
	"time"

	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/ralphkuehnert/staan-mcp/internal/server"
	"github.com/ralphkuehnert/staan-mcp/internal/staan"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "staan-mcp: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	apiKey := os.Getenv("STAAN_API_KEY")
	if apiKey == "" {
		return fmt.Errorf("STAAN_API_KEY is not set")
	}

	opts := []staan.Option{}
	if baseURL := os.Getenv("STAAN_API_BASE_URL"); baseURL != "" {
		opts = append(opts, staan.WithBaseURL(baseURL))
	}
	if timeout := os.Getenv("STAAN_TIMEOUT"); timeout != "" {
		d, err := time.ParseDuration(timeout)
		if err != nil {
			return fmt.Errorf("invalid STAAN_TIMEOUT: %w", err)
		}
		opts = append(opts, staan.WithTimeout(d))
	}

	client := staan.NewClient(apiKey, opts...)
	s := server.New(client)

	if err := mcpserver.ServeStdio(s); err != nil {
		return fmt.Errorf("serve stdio: %w", err)
	}
	return nil
}
