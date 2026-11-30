package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/ralphkuehnert/staan-cli/internal/staan"
)

func nullable() mcp.PropertyOption {
	return func(schema map[string]any) {
		if t, ok := schema["type"].(string); ok {
			schema["type"] = []string{t, "null"}
		}
		if rawEnum, ok := schema["enum"].([]string); ok {
			enum := make([]any, 0, len(rawEnum)+1)
			for _, v := range rawEnum {
				enum = append(enum, v)
			}
			enum = append(enum, nil)
			schema["enum"] = enum
		}
	}
}

// webSearchTool declares the input schema for the web_search tool. The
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
				"operators in q or with include_domains/exclude_domains. Domain filters "+
				"narrow the result list rather than steering the search, so a filtered "+
				"call can return fewer results, or none.\n\n"+
				"An empty extra_snippets (or empty full_content) means the page could "+
				"not be fetched or had no passage relevant enough; it is not an error."),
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
			nullable(),
		),
		mcp.WithInteger("offset",
			mcp.Description("Pagination offset into the result list. Results arrive in pages of 10, so valid values are 0, 10, 20, or 30 (four pages total). Use it to page deeper only after the first page is clearly insufficient, not to broaden a single query."),
			mcp.Min(0),
			mcp.Max(staan.MaxOffset),
			mcp.MultipleOf(staan.OffsetStep),
			mcp.DefaultNumber(0),
			nullable(),
		),
		mcp.WithInteger("max_snippets",
			mcp.Description("Maximum scored content chunks to return per URL (1-10). Each chunk is page text semantically matched to the query and reranked, so the default suits most answers; raise it only when a single result needs broader coverage. It does not change how many results are returned, use offset to see more results."),
			mcp.Min(staan.MinSnippets),
			mcp.Max(staan.MaxSnippets),
			mcp.DefaultNumber(staan.DefaultMaxSnippets),
			nullable(),
		),
		mcp.WithNumber("min_score",
			mcp.Description("Minimum relevance score in [0, 1] a chunk must reach to be included. Raise it to cut marginal or off-topic chunks; lower it to keep more. The default drops only clearly irrelevant text."),
			mcp.Min(0.0),
			mcp.Max(1.0),
			mcp.DefaultNumber(staan.DefaultMinScore),
			nullable(),
		),
		mcp.WithString("full_content",
			mcp.Description("Also return each result's full page body. Set this only when you genuinely need a page's full content and cannot obtain it another way (for example with web_fetch); the scored chunks already answer most questions. It adds latency and enlarges the response. Prefer markdown for LLM prompts, html for raw markup."),
			mcp.Enum(staan.ContentMarkdown, staan.ContentHTML),
			nullable(),
		),
		mcp.WithArray("include_domains",
			mcp.Description("Keep only results from these domains or site sections (max 20), e.g. ['docs.python.org', 'linkedin.com/in']. Entries must be lowercase without protocol or www. This filters the result list, so fewer results come back, possibly none. Omit unless specific sources are wanted; mutually exclusive with exclude_domains, so pass one or the other, never both."),
			mcp.WithStringItems(),
			mcp.MaxItems(staan.MaxDomains),
			nullable(),
		),
		mcp.WithArray("exclude_domains",
			mcp.Description("Drop results from these domains or site sections (max 20), e.g. ['pinterest.com', 'quora.com']. Entries must be lowercase without protocol or www. This filters the result list, so fewer results come back. Omit unless needed; mutually exclusive with include_domains, so pass one or the other, never both."),
			mcp.WithStringItems(),
			mcp.MaxItems(staan.MaxDomains),
			nullable(),
		),
	)
}

// webSearchHandler converts the tool arguments into a Staan request and
// returns a compact JSON view of the response (see SearchOutput).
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

		out, err := json.Marshal(NewSearchOutput(resp))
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
	args := request.GetArguments()
	params := staan.SearchParams{ExtraSnippets: true}

	var err error
	if params.Query, err = stringArg(args, "q", ""); err != nil {
		return staan.SearchParams{}, err
	}
	if params.Market, err = stringArg(args, "market", staan.DefaultMarket); err != nil {
		return staan.SearchParams{}, err
	}
	if params.Offset, err = intArg(args, "offset", 0); err != nil {
		return staan.SearchParams{}, err
	}
	if params.MaxSnippets, err = intArg(args, "max_snippets", staan.DefaultMaxSnippets); err != nil {
		return staan.SearchParams{}, err
	}
	minScore, err := floatArg(args, "min_score", staan.DefaultMinScore)
	if err != nil {
		return staan.SearchParams{}, err
	}
	params.MinScore = &minScore
	if params.FullContent, err = stringArg(args, "full_content", ""); err != nil {
		return staan.SearchParams{}, err
	}
	if params.IncludeDomains, err = stringSliceArg(args, "include_domains"); err != nil {
		return staan.SearchParams{}, err
	}
	if params.ExcludeDomains, err = stringSliceArg(args, "exclude_domains"); err != nil {
		return staan.SearchParams{}, err
	}

	if err := params.Validate(); err != nil {
		return staan.SearchParams{}, err
	}
	return params, nil
}

// The argument helpers below replace mcp-go's Get* accessors, which fall back to
// the default on a type mismatch, truncate fractional numbers, and drop
// non-string array items. Each of those silently changes the search (a
// malformed include_domains would lift the domain restriction entirely), so a
// malformed argument is an error here. A missing or null argument takes the
// default.

func stringArg(args map[string]any, key, def string) (string, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return def, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", key)
	}
	return s, nil
}

func intArg(args map[string]any, key string, def int) (int, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return def, nil
	}
	switch n := v.(type) {
	case int:
		return n, nil
	case float64:
		if n == math.Trunc(n) && math.Abs(n) <= math.MaxInt32 {
			return int(n), nil
		}
	}
	return 0, fmt.Errorf("%s must be an integer", key)
}

func floatArg(args map[string]any, key string, def float64) (float64, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return def, nil
	}
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	}
	return 0, fmt.Errorf("%s must be a number", key)
}

func stringSliceArg(args map[string]any, key string) ([]string, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return nil, nil
	}
	switch items := v.(type) {
	case []string:
		return items, nil
	case []any:
		out := make([]string, 0, len(items))
		for _, item := range items {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s must be an array of strings", key)
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s must be an array of strings", key)
}

func boolArg(args map[string]any, key string, def bool) (bool, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return def, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("%s must be a boolean", key)
	}
	return b, nil
}

func optionalIntArg(args map[string]any, key string) (*int, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return nil, nil
	}
	n, err := intArg(args, key, 0)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func webFetchTool() mcp.Tool {
	return mcp.NewTool(ToolWebFetch,
		mcp.WithDescription(
			"Fetch the main content of 1 to 10 known web pages, PDFs, or DOCX files "+
				"as clean Markdown or plain text via the Staan Fetch API.\n\n"+
				"Use web_fetch when you already have specific URLs (for example from "+
				"web_search) and need the full page content. Each page is served from "+
				"the Staan index when fresh enough and fetched live otherwise; PDF and "+
				"DOCX files are always fetched live and returned as plain text.\n\n"+
				"Failed URLs appear in errors without failing the remaining URLs. "+
				"JavaScript-rendered pages and pages behind logins are not supported."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithArray("urls",
			mcp.Required(),
			mcp.Description("URLs to fetch (1 to 10, http or https; bare hosts get https://). Duplicates are fetched once."),
			mcp.WithStringItems(),
			mcp.MinItems(staan.MinFetchURLs),
			mcp.MaxItems(staan.MaxFetchURLs),
		),
		mcp.WithString("format",
			mcp.Description("Requested format for extracted main content: \"markdown\" (default) or \"text\". PDF/DOCX and some indexed pages return \"text\" regardless (check content_format)."),
			mcp.Enum(staan.FetchFormatMarkdown, staan.FetchFormatText),
			mcp.DefaultString(staan.FetchFormatMarkdown),
			nullable(),
		),
		mcp.WithBoolean("include_images",
			mcp.Description("Keep main-content images as ![description](URL) in markdown output. Requires format=\"markdown\". Ignored for PDF/DOCX."),
			mcp.DefaultBool(false),
			nullable(),
		),
		mcp.WithBoolean("include_raw_html",
			mcp.Description("Also return raw_html for each page (even when main content extraction fails). Adds considerable size; not available for PDF/DOCX."),
			mcp.DefaultBool(false),
			nullable(),
		),
		mcp.WithInteger("max_age",
			mcp.Description("Maximum cached age in seconds. Omit to accept any cached version and live-fetch missing URLs; 0 always fetches live; -1 serves cache only."),
			mcp.Min(staan.MinMaxAge),
			nullable(),
		),
	)
}

func webFetchHandler(client *staan.Client) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		params, err := fetchParamsFromRequest(request)
		if err != nil {
			return mcp.NewToolResultErrorFromErr("invalid arguments", err), nil
		}

		resp, err := client.Fetch(ctx, params)
		if err != nil {
			var apiErr *staan.APIError
			if errors.As(err, &apiErr) {
				return mcp.NewToolResultError(fmt.Sprintf("staan API error: %s", apiErr.Error())), nil
			}
			return mcp.NewToolResultErrorFromErr("fetch failed", err), nil
		}

		out, err := json.Marshal(NewFetchOutput(resp))
		if err != nil {
			return mcp.NewToolResultErrorFromErr("encode response", err), nil
		}
		return mcp.NewToolResultText(string(out)), nil
	}
}

func fetchParamsFromRequest(request mcp.CallToolRequest) (staan.FetchParams, error) {
	args := request.GetArguments()
	var (
		params staan.FetchParams
		err    error
	)

	if params.URLs, err = stringSliceArg(args, "urls"); err != nil {
		return staan.FetchParams{}, err
	}
	if params.Format, err = stringArg(args, "format", ""); err != nil {
		return staan.FetchParams{}, err
	}
	if params.IncludeImages, err = boolArg(args, "include_images", false); err != nil {
		return staan.FetchParams{}, err
	}
	if params.IncludeRawHTML, err = boolArg(args, "include_raw_html", false); err != nil {
		return staan.FetchParams{}, err
	}
	if params.MaxAge, err = optionalIntArg(args, "max_age"); err != nil {
		return staan.FetchParams{}, err
	}

	if err := params.Validate(); err != nil {
		return staan.FetchParams{}, err
	}
	return params, nil
}
