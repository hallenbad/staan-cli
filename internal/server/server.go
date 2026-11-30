// Package server wires the Staan API client into an MCP server.
//
// It exposes `web_search` and `web_fetch` tools backed by the Staan Web Search
// and Fetch APIs. For search, "Web Search for AI" is not a separate endpoint:
// enrichment is activated through the extra_snippets and full_content switches.
// This server always enables enrichment on web_search, so every result carries
// reranked, semantically scored content chunks rather than a plain SERP.
package server

import (
	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/ralphkuehnert/staan-cli/internal/staan"
)

// Server identity and exported tool names.
const (
	// Name is the MCP server name advertised during initialization.
	Name = "staan-mcp"
	// ToolWebSearch is the name of the web search tool.
	ToolWebSearch = "web_search"
	// ToolWebFetch is the name of the URL fetch tool.
	ToolWebFetch = "web_fetch"
)

// instructions is the server-level orientation shown at initialize. Client
// support for it varies, so treat it as a reminder of what the server is for and
// keep anything load-bearing in the tool description instead.
const instructions = "Search the web and read page content via the Staan API. " +
	"web_search returns ranked results with semantically scored content chunks (extra_snippets) " +
	"pulled from each page and reranked against the query. " +
	"web_fetch extracts the main content of 1 to 10 known URLs (web pages, PDF, DOCX) as markdown or plain text."

// New builds an MCPServer with the web search and fetch tools registered.
// version is reported at initialize; callers pass the CLI version (see
// main.go) so the MCP handshake and "staan --version" always agree.
func New(client *staan.Client, version string) *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(
		Name,
		version,
		mcpserver.WithToolCapabilities(false),
		mcpserver.WithInstructions(instructions),
		// Enforce the tool schema before the handler runs, so a wrong type or an
		// out-of-range number becomes a tool error instead of being coerced.
		mcpserver.WithInputSchemaValidation(),
	)
	s.AddTool(webSearchTool(), webSearchHandler(client))
	s.AddTool(webFetchTool(), webFetchHandler(client))
	return s
}
