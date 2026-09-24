package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/ralphkuehnert/staan-mcp/internal/staan"
)

func requestWith(args map[string]any) mcp.CallToolRequest {
	return mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: ToolWebSearch, Arguments: args},
	}
}

func TestParamsFromRequestDefaults(t *testing.T) {
	params, err := paramsFromRequest(requestWith(map[string]any{"q": "hello"}))
	if err != nil {
		t.Fatalf("paramsFromRequest error: %v", err)
	}
	if params.Query != "hello" {
		t.Errorf("Query = %q", params.Query)
	}
	if params.Market != staan.DefaultMarket {
		t.Errorf("Market = %q, want %q", params.Market, staan.DefaultMarket)
	}
	if params.FullContent != "" {
		t.Errorf("FullContent = %q, want empty", params.FullContent)
	}
}

func TestParamsFromRequestAlwaysEnriches(t *testing.T) {
	params, err := paramsFromRequest(requestWith(map[string]any{"q": "hello"}))
	if err != nil {
		t.Fatalf("paramsFromRequest error: %v", err)
	}
	if !params.ExtraSnippets {
		t.Error("ExtraSnippets should always be true")
	}
	if params.MaxSnippets != staan.DefaultMaxSnippets {
		t.Errorf("MaxSnippets = %d, want %d", params.MaxSnippets, staan.DefaultMaxSnippets)
	}
	if params.MinScore != staan.DefaultMinScore {
		t.Errorf("MinScore = %v, want %v", params.MinScore, staan.DefaultMinScore)
	}
}

func TestParamsFromRequestFullMapping(t *testing.T) {
	params, err := paramsFromRequest(requestWith(map[string]any{
		"q":               "climate tech",
		"market":          "de-de",
		"offset":          float64(20),
		"max_snippets":    float64(5),
		"min_score":       0.2,
		"full_content":    "markdown",
		"include_domains": []any{"a.com", "b.com"},
	}))
	if err != nil {
		t.Fatalf("paramsFromRequest error: %v", err)
	}
	if params.Offset != 20 || params.MaxSnippets != 5 || params.MinScore != 0.2 {
		t.Errorf("numeric mapping wrong: %+v", params)
	}
	if len(params.IncludeDomains) != 2 {
		t.Errorf("IncludeDomains = %v", params.IncludeDomains)
	}
}

func TestParamsFromRequestInvalid(t *testing.T) {
	if _, err := paramsFromRequest(requestWith(map[string]any{"q": ""})); err == nil {
		t.Error("expected an error for an empty query")
	}
}

func TestWebSearchHandlerSendsEnrichmentFlags(t *testing.T) {
	var rawQuery, method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		rawQuery = r.URL.RawQuery
		fmt.Fprint(w, `{"search_id":"x","query":{"q":"q","market":"en-us","count":0,"offset":0},"web":{"results":[]}}`)
	}))
	defer srv.Close()

	client := staan.NewClient("secret", staan.WithBaseURL(srv.URL), staan.WithRateLimit(1000, 1))
	if _, err := webSearchHandler(client)(context.Background(), requestWith(map[string]any{"q": "q"})); err != nil {
		t.Fatalf("handler error: %v", err)
	}

	if method != http.MethodGet {
		t.Errorf("method = %s, want GET", method)
	}
	for _, want := range []string{"extra_snippets=true", "max_snippets=3", "min_score=0.1"} {
		if !strings.Contains(rawQuery, want) {
			t.Errorf("outgoing query %q missing %q", rawQuery, want)
		}
	}
}

func TestWebSearchHandlerPreservesEmptySnippets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"search_id":"x","query":{"q":"q","market":"en-us","count":1,"offset":0},
			"web":{"results":[{"title":"T","url":"https://e.com","snippet":"s","display_url":"e.com","hostname":"e.com","extra_snippets":[]}]}}`)
	}))
	defer srv.Close()

	client := staan.NewClient("secret", staan.WithBaseURL(srv.URL), staan.WithRateLimit(1000, 1))
	result, err := webSearchHandler(client)(context.Background(), requestWith(map[string]any{"q": "q"}))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	text := result.Content[0].(mcp.TextContent).Text
	if !strings.Contains(text, `"extra_snippets": []`) {
		t.Errorf("an empty extra_snippets array must stay visible, got: %s", text)
	}
}

func TestWebSearchHandlerReturnsResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"search_id":"x","query":{"q":"q","market":"en-us","count":1,"offset":0},
			"web":{"results":[{"title":"T","url":"https://e.com","snippet":"s","display_url":"e.com","hostname":"e.com"}]}}`)
	}))
	defer srv.Close()

	client := staan.NewClient("secret", staan.WithBaseURL(srv.URL), staan.WithRateLimit(1000, 1))
	handler := webSearchHandler(client)

	result, err := handler(context.Background(), requestWith(map[string]any{"q": "q", "market": "en-us"}))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result.IsError {
		t.Fatalf("unexpected tool error: %+v", result.Content)
	}

	text := result.Content[0].(mcp.TextContent).Text
	var decoded staan.SearchResponse
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if len(decoded.Web.Results) != 1 || decoded.Web.Results[0].URL != "https://e.com" {
		t.Errorf("unexpected results: %+v", decoded.Web.Results)
	}
}

func TestWebSearchHandlerMapsInvalidArgumentsToToolError(t *testing.T) {
	client := staan.NewClient("secret", staan.WithBaseURL("http://example.invalid"), staan.WithRateLimit(1000, 1))
	result, err := webSearchHandler(client)(context.Background(), requestWith(map[string]any{"q": ""}))
	if err != nil {
		t.Fatalf("handler should not return a Go error: %v", err)
	}
	if !result.IsError {
		t.Error("expected a tool error result")
	}
}

func TestWebSearchToolSchema(t *testing.T) {
	tool := webSearchTool()
	if tool.Name != ToolWebSearch {
		t.Errorf("tool name = %q", tool.Name)
	}
	props := tool.InputSchema.Properties
	for _, name := range []string{"q", "market", "offset", "max_snippets", "min_score", "full_content", "include_domains", "exclude_domains"} {
		if _, ok := props[name]; !ok {
			t.Errorf("schema missing property %q", name)
		}
	}
	if _, ok := props["extra_snippets"]; ok {
		t.Error("extra_snippets should not be exposed: enrichment is always on")
	}
	found := false
	for _, r := range tool.InputSchema.Required {
		if r == "q" {
			found = true
		}
	}
	if !found {
		t.Error("q should be required")
	}
}
