package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/ralphkuehnert/staan-cli/internal/config"
	"github.com/ralphkuehnert/staan-cli/internal/server"
)

// runMCP serves the web_search and web_fetch tools over stdio. It is meant to
// be launched by an MCP client rather than run directly, e.g.:
//
//	"command": "/path/to/staan",
//	"args": ["mcp"],
//	"env": { "STAAN_API_KEY": "..." }
func runMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: staan mcp\n\nRuns the web_search and web_fetch MCP server over stdio.\n")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q (usage: staan mcp)", fs.Arg(0))
	}

	client, err := config.NewClient()
	if err != nil {
		return err
	}

	s := server.New(client, versionString())

	if err := mcpserver.ServeStdio(s); err != nil {
		return fmt.Errorf("serve stdio: %w", err)
	}
	return nil
}
