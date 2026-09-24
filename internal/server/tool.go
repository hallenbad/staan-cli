package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/ralphkuehnert/staan-mcp/internal/staan"
)

// webSearchTool declares the input schema for the single web_search tool. The
// tool always returns enriched ("for AI") results: page content is fetched,
// chunked, and reranked on every call. The remaining parameters tune that
// enrichment or add the full page body.
//
// The description deliberately spends words on call discipline: an agent that
// fires parallel variants of the same query pays the enrichment latency several
// times over for near-identical results.
func webSearchTool() mcp.Tool {
	return mcp.NewTool(ToolWebSearch,
		mcp.WithDescription(
			"Search the web via the Staan API and get ranked results you can cite. "+
				"Every result includes semantically scored content chunks "+
				"(extra_snippets) pulled from the page and reranked against the query, "+
				"so a single call is normally enough to answer.\n\n"+
				"Use one focused query per information need: do not fire parallel "+
				"variants of the same query, and do not vary domains, market, or "+
				"content options speculatively. Call again only if the results are "+
				"clearly insufficient, and then change the query itself rather than "+
				"re-running it with different options.\n\n"+
				"The market parameter restricts the search to a specific market: the "+
				"language and region the results come from. Reach for it when you are "+
				"confident the user wants results localized to a particular area; a "+
				"venue, shop, or service tied to one country is a good signal "+
				"(Germany or Austria: de-de; France: fr-fr). For general results, "+
				"leaving it unset is a good choice, since the default en-us serves "+
				"most queries.\n\n"+
				"Prefer concise, keyword-style queries. Restrict sources with site: "+
				"operators in q or with include_domains/exclude_domains."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithString("q",
			mcp.Required(),
			mcp.Description("A concise, keyword-focused search query (max 400 characters). Include the essential context needed to make it understandable on its own: prefer specific nouns and operators over pronouns or references to the conversation. Supports site: and -site: operators for source control."),
			mcp.MaxLength(staan.MaxQueryLength),
		),
		mcp.WithString("market",
			mcp.Description("Restrict the search to a specific market (language and region). Use it when you know the user wants results localized to a particular area; otherwise the default en-us is a good general choice. Available markets: fr-fr (French), de-de (German), and the English variants en-us, en-gb, en-fr, en-ca, en-au, en-in, en-ie, en-nz, en-za, en-sg."),
			mcp.Enum(staan.SupportedMarkets...),
			mcp.DefaultString(staan.DefaultMarket),
		),
		mcp.WithNumber("offset",
			mcp.Description("Pagination offset into the result list. Results arrive in pages of 10, so valid values are 0, 10, 20, or 30 (four pages total). Use it to page deeper only after the first page is clearly insufficient, not to broaden a single query."),
			mcp.Min(0),
			mcp.Max(staan.MaxOffset),
			mcp.MultipleOf(staan.OffsetStep),
			mcp.DefaultNumber(0),
		),
		mcp.WithNumber("max_snippets",
			mcp.Description("Maximum scored content chunks to return per URL (1-10). Each chunk is page text semantically matched to the query and reranked, so the default suits most answers; raise it only when a single result needs broader coverage. It does not change how many results are returned, use offset to see more results."),
			mcp.Min(staan.MinSnippets),
			mcp.Max(staan.MaxSnippets),
			mcp.DefaultNumber(staan.DefaultMaxSnippets),
		),
		mcp.WithNumber("min_score",
			mcp.Description("Minimum relevance score in [0, 1] a chunk must reach to be included. Raise it to cut marginal or off-topic chunks; lower it to keep more. The default drops only clearly irrelevant text."),
			mcp.Min(0.0),
			mcp.Max(1.0),
			mcp.DefaultNumber(staan.DefaultMinScore),
		),
		mcp.WithString("full_content",
			mcp.Description("Also return each result's full page body. Set this only when you genuinely need a page's full content and cannot obtain it another way (for example with a dedicated fetch/read tool); the scored chunks already answer most questions. It adds latency and enlarges the response. Prefer markdown for LLM prompts, html for raw markup."),
			mcp.Enum(staan.ContentMarkdown, staan.ContentHTML),
		),
		mcp.WithArray("include_domains",
			mcp.Description("Restrict results to these domains (max 10), e.g. ['docs.python.org', 'github.com']. Omit unless specific sources are wanted; mutually exclusive with exclude_domains, so pass one or the other, never both."),
			mcp.WithStringItems(),
			mcp.MaxItems(staan.MaxDomains),
		),
		mcp.WithArray("exclude_domains",
			mcp.Description("Exclude these domains from results (max 10), e.g. ['pinterest.com', 'quora.com']. Omit unless needed; mutually exclusive with include_domains, so pass one or the other, never both."),
			mcp.WithStringItems(),
			mcp.MaxItems(staan.MaxDomains),
		),
	)
}

// webSearchHandler converts the tool arguments into a Staan request and
// returns the response as JSON text.
func webSearchHandler(client *staan.Client) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		params, err := paramsFromRequest(request)
		if err != nil {
			return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
		}

		resp, err := client.Search(ctx, params)
		if err != nil {
			var apiErr *staan.APIError
			if errors.As(err, &apiErr) {
				return mcp.NewToolResultError(fmt.Sprintf("staan API error: %s", apiErr.Error())), nil
			}
			return mcp.NewToolResultErrorFromErr("search failed", err), nil
		}

		out, err := json.MarshalIndent(resp, "", "  ")
		if err != nil {
			return mcp.NewToolResultErrorFromErr("encode response", err), nil
		}
		return mcp.NewToolResultText(string(out)), nil
	}
}

// paramsFromRequest maps MCP tool arguments onto SearchParams. Enrichment is
// always enabled: this server exists to expose the "for AI" behavior of the
// Staan web search, so every call fetches, chunks, and reranks page content
// rather than returning a plain SERP.
func paramsFromRequest(request mcp.CallToolRequest) (staan.SearchParams, error) {
	params := staan.SearchParams{
		Query:          request.GetString("q", ""),
		Market:         request.GetString("market", staan.DefaultMarket),
		Offset:         request.GetInt("offset", 0),
		ExtraSnippets:  true,
		MaxSnippets:    request.GetInt("max_snippets", staan.DefaultMaxSnippets),
		MinScore:       request.GetFloat("min_score", staan.DefaultMinScore),
		FullContent:    request.GetString("full_content", ""),
		IncludeDomains: request.GetStringSlice("include_domains", nil),
		ExcludeDomains: request.GetStringSlice("exclude_domains", nil),
	}

	if err := params.Validate(); err != nil {
		return staan.SearchParams{}, err
	}
	return params, nil
}
