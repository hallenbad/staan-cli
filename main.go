// Command staan is a command line client for the Staan web search API. One
// binary serves both the MCP server and direct commands:
//
//	staan mcp            run the web_search and web_fetch MCP server over stdio
//	staan query "..."    search and print plain ranked results
//	staan query-ai "…"   search and print results enriched with scored
//	                     page content, as the mcp command's web_search tool returns
//	staan fetch <url>... extract page content as markdown or plain text
//	staan skill          print SKILL.md describing how to use this CLI
//
// Configuration comes from the STAAN_* environment variables, see
// internal/config.
package main

import (
	"fmt"
	"os"
	"runtime/debug"
)

const usage = `staan is a command line client for the Staan web search API.

Usage:

  staan <command> [flags]

Commands:

  mcp        run the web_search and web_fetch MCP server over stdio (for MCP clients)
  query      search the web and print ranked results
  query-ai   search and print results enriched with page content scored
             against the query; the same enriched search the mcp command
             exposes as its web_search tool
  fetch      extract main content (markdown or plain text) from 1 to 10 URLs
  skill      print the SKILL.md agent guide (e.g. staan skill > SKILL.md)

Flags:

  -h, --help     show this help
  -v, --version  print the version

Run "staan <command> -h" for a command's flags.

Environment:

  STAAN_API_KEY       required; Staan API key, sent as a Bearer token
  STAAN_API_BASE_URL  optional; overrides the API base URL
  STAAN_TIMEOUT       optional HTTP timeout, e.g. "10s" (default 10s; raise e.g. to 25s for live fetch calls)
`

// version is overridden at build time with
//
//	go build -ldflags "-X main.version=vX.Y.Z" -o staan .
//
// Release builds inject the git tag. Everything else (go build, go install,
// go run) falls back to the module version from the build info, or "dev".
var version = "dev"

func versionString() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "staan: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	switch args[0] {
	case "mcp":
		return runMCP(args[1:])
	case "query":
		return runQuery(args[1:])
	case "query-ai":
		return runQueryAI(args[1:])
	case "fetch":
		return runFetch(args[1:])
	case "skill":
		return runSkill(args[1:])
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "-v", "--version":
		fmt.Printf("staan version %s\n", versionString())
		return nil
	default:
		return fmt.Errorf("unknown command %q (run \"staan --help\")", args[0])
	}
}
