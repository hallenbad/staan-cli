// Package server wires the Staan API client into an MCP server.
//
// It exposes a single "web_search" tool backed by the Staan Web Search
// endpoint. The endpoint is the same one documented as "Web Search for AI":
// enrichment is activated through the extra_snippets and full_content switches.
// This server always enables enrichment, so every result carries reranked,
// semantically scored content chunks and the tool is the "for AI" variant
// rather than a plain SERP.
package server

import (
	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/ralphkuehnert/staan-mcp/internal/staan"
)

// Server identity and the single exported tool name.
const (
	// Name is the MCP server name advertised during initialization.
	Name = "staan-mcp"
	// Version is the MCP server version.
	Version = "0.1.0"
	// ToolWebSearch is the name of the web search tool.
	ToolWebSearch = "web_search"
)

// instructions is the server-level orientation shown at initialize. Client
// support for it varies, so treat it as a reminder of what the server is for and
// keep anything load-bearing in the tool description instead.
const instructions = "Search the web via the Staan API and get ranked results you can cite. " +
	"Every result includes semantically scored content chunks (extra_snippets) pulled " +
	"from the page and reranked against the query, so a single call is normally enough " +
	"to answer."

// New builds an MCPServer with the web search tool registered.
func New(client *staan.Client) *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(
		Name,
		Version,
		mcpserver.WithToolCapabilities(false),
		mcpserver.WithInstructions(instructions),
	)
	s.AddTool(webSearchTool(), webSearchHandler(client))
	return s
}
