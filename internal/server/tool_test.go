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

	"github.com/ralphkuehnert/staan-cli/internal/staan"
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
	if params.MinScore == nil || *params.MinScore != staan.DefaultMinScore {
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
	if params.Offset != 20 || params.MaxSnippets != 5 || params.MinScore == nil || *params.MinScore != 0.2 {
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

func TestParamsFromRequestKeepsZeroMinScore(t *testing.T) {
	params, err := paramsFromRequest(requestWith(map[string]any{"q": "q", "min_score": float64(0)}))
	if err != nil {
		t.Fatalf("paramsFromRequest error: %v", err)
	}
	if params.MinScore == nil || *params.MinScore != 0 {
		t.Errorf("MinScore = %v, want 0", params.MinScore)
	}
}

func TestParamsFromRequestRejectsMalformedArguments(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
	}{
		{"fractional offset", map[string]any{"q": "q", "offset": 10.5}},
		{"string offset", map[string]any{"q": "q", "offset": "abc"}},
		{"fractional max_snippets", map[string]any{"q": "q", "max_snippets": 2.7}},
		{"string min_score", map[string]any{"q": "q", "min_score": "0.5"}},
		{"numeric q", map[string]any{"q": float64(1)}},
		{"string include_domains", map[string]any{"q": "q", "include_domains": "github.com"}},
		{"non-string include_domains item", map[string]any{"q": "q", "include_domains": []any{float64(1)}}},
		{"mixed exclude_domains", map[string]any{"q": "q", "exclude_domains": []any{"a.com", true}}},
		{"blank include_domains item", map[string]any{"q": "q", "include_domains": []any{" "}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if params, err := paramsFromRequest(requestWith(tc.args)); err == nil {
				t.Errorf("expected an error, got %+v", params)
			}
		})
	}
}

func TestParamsFromRequestTreatsNullAsDefault(t *testing.T) {
	params, err := paramsFromRequest(requestWith(map[string]any{"q": "q", "market": nil, "offset": nil, "include_domains": nil}))
	if err != nil {
		t.Fatalf("paramsFromRequest error: %v", err)
	}
	if params.Market != staan.DefaultMarket || params.Offset != 0 || params.IncludeDomains != nil {
		t.Errorf("null arguments should take defaults: %+v", params)
	}
}

func TestServerValidatesInputSchema(t *testing.T) {
	client := staan.NewClient("secret", staan.WithBaseURL("http://example.invalid"), staan.WithRateLimit(1000, 1))
	s := New(client, "test")
	msg := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"web_search","arguments":{"q":"q","offset":15}}}`
	resp := s.HandleMessage(context.Background(), []byte(msg))
	out, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	// Check the message too: a network error to example.invalid would also set
	// isError, so that alone would not prove the schema was enforced.
	if !strings.Contains(string(out), `"isError":true`) || !strings.Contains(string(out), "input schema validation failed") {
		t.Errorf("offset 15 should fail schema validation, got %s", out)
	}
}

func TestServerAllowsNullOptionalArgumentsThroughSchemaValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"search_id":"x","query":{"q":"q","market":"en-us","count":0,"offset":0},"web":{"results":[]}}`)
	}))
	defer srv.Close()

	client := staan.NewClient("secret", staan.WithBaseURL(srv.URL), staan.WithRateLimit(1000, 1))
	s := New(client, "test")

	searchMsg := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"web_search","arguments":{"q":"q","market":null,"offset":null,"max_snippets":null,"min_score":null,"full_content":null,"include_domains":null,"exclude_domains":null}}}`
	searchOut, err := json.Marshal(s.HandleMessage(context.Background(), []byte(searchMsg)))
	if err != nil {
		t.Fatalf("marshal search response: %v", err)
	}
	if strings.Contains(string(searchOut), `"isError":true`) {
		t.Errorf("null optional web_search arguments should pass schema validation, got %s", searchOut)
	}

	fetchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"request_id":"req-1","results":[],"errors":[],"usage":{"urls_billed":0}}`)
	}))
	defer fetchSrv.Close()

	fetchClient := staan.NewClient("secret", staan.WithBaseURL(fetchSrv.URL), staan.WithRateLimit(1000, 1))
	fetchServer := New(fetchClient, "test")
	fetchMsg := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"web_fetch","arguments":{"urls":["https://example.com"],"format":null,"include_images":null,"include_raw_html":null,"max_age":null}}}`
	fetchOut, err := json.Marshal(fetchServer.HandleMessage(context.Background(), []byte(fetchMsg)))
	if err != nil {
		t.Fatalf("marshal fetch response: %v", err)
	}
	if strings.Contains(string(fetchOut), `"isError":true`) {
		t.Errorf("null optional web_fetch arguments should pass schema validation, got %s", fetchOut)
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
	if !strings.Contains(text, `"extra_snippets":[]`) {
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
	var decoded SearchOutput
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if len(decoded.Results) != 1 || decoded.Results[0].URL != "https://e.com" {
		t.Errorf("unexpected results: %+v", decoded.Results)
	}
}

func TestWebSearchHandlerReturnsCompactOutput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"search_id":"x","query":{"q":"q","altered_query":"q2","market":"en-us","count":2,"offset":0},
			"web":{"results":[
				{"title":"T","url":"https://e.com","snippet":"s","display_url":"e.com","hostname":"e.com",
				 "favicon_url":"https://e.com/f.ico","published_date":"2026-01-02",
				 "extra_snippets":[{"chunk":"c1","score":0.9}],
				 "full_content":{"text":"body","format":"markdown","length":4}},
				{"title":"U","url":"https://f.com","snippet":"t","display_url":"f.com","hostname":"f.com",
				 "extra_snippets":[],"full_content":{"text":"","format":"markdown","length":0}}]}}`)
	}))
	defer srv.Close()

	client := staan.NewClient("secret", staan.WithBaseURL(srv.URL), staan.WithRateLimit(1000, 1))
	result, err := webSearchHandler(client)(context.Background(), requestWith(map[string]any{"q": "q", "full_content": "markdown"}))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	text := result.Content[0].(mcp.TextContent).Text

	want := `{"altered_query":"q2","results":[` +
		`{"title":"T","url":"https://e.com","snippet":"s","published_date":"2026-01-02","extra_snippets":["c1"],"full_content":"body"},` +
		`{"title":"U","url":"https://f.com","snippet":"t","extra_snippets":[],"full_content":""}]}`
	if text != want {
		t.Errorf("output mismatch\n got: %s\nwant: %s", text, want)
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

func TestWebFetchToolSchema(t *testing.T) {
	tool := webFetchTool()
	if tool.Name != ToolWebFetch {
		t.Errorf("tool name = %q", tool.Name)
	}
	props := tool.InputSchema.Properties
	for _, name := range []string{"urls", "format", "include_images", "include_raw_html", "max_age"} {
		if _, ok := props[name]; !ok {
			t.Errorf("schema missing property %q", name)
		}
	}
	found := false
	for _, r := range tool.InputSchema.Required {
		if r == "urls" {
			found = true
		}
	}
	if !found {
		t.Error("urls should be required")
	}
}

func TestFetchParamsFromRequest(t *testing.T) {
	params, err := fetchParamsFromRequest(mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: ToolWebFetch,
			Arguments: map[string]any{
				"urls":             []any{"https://example.com"},
				"format":           "markdown",
				"include_images":   true,
				"include_raw_html": false,
				"max_age":          float64(3600),
			},
		},
	})
	if err != nil {
		t.Fatalf("fetchParamsFromRequest error: %v", err)
	}
	if len(params.URLs) != 1 || params.Format != "markdown" || !params.IncludeImages || params.MaxAge == nil || *params.MaxAge != 3600 {
		t.Errorf("unexpected params: %+v", params)
	}
}

func TestFetchParamsFromRequestRejectsMalformed(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
	}{
		{"missing urls", map[string]any{}},
		{"string urls", map[string]any{"urls": "https://example.com"}},
		{"string include_images", map[string]any{"urls": []any{"https://example.com"}, "include_images": "true"}},
		{"fractional max_age", map[string]any{"urls": []any{"https://example.com"}, "max_age": 1.5}},
		{"include_images with text", map[string]any{"urls": []any{"https://example.com"}, "format": "text", "include_images": true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := mcp.CallToolRequest{Params: mcp.CallToolParams{Name: ToolWebFetch, Arguments: tc.args}}
			if _, err := fetchParamsFromRequest(req); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestWebFetchHandlerReturnsCompactOutput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{
			"request_id":"req-1",
			"results":[{
				"url":"https://example.com/",
				"final_url":"https://example.com/en",
				"title":"Example",
				"content":"# Hello",
				"file_type":"html",
				"content_format":"markdown",
				"metadata":{"language":"en","site_name":"Example","published_at":"2026-03-12T00:00:00Z","description":"desc"},
				"fetched_at":"2026-11-15T08:42:10Z",
				"source":"live"
			}],
			"errors":[{"url":"https://bad.example/","status":"not_found","message":"404","http_status":404}],
			"usage":{"urls_billed":1}
		}`)
	}))
	defer srv.Close()

	client := staan.NewClient("secret", staan.WithBaseURL(srv.URL), staan.WithRateLimit(1000, 1))
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      ToolWebFetch,
			Arguments: map[string]any{"urls": []any{"https://example.com/", "https://bad.example/"}},
		},
	}
	res, err := webFetchHandler(client)(context.Background(), req)
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %+v", res.Content)
	}
	text := res.Content[0].(mcp.TextContent).Text
	var out FetchOutput
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("decode FetchOutput: %v", err)
	}
	if len(out.Results) != 1 || out.Results[0].Title != "Example" || *out.Results[0].Content != "# Hello" {
		t.Errorf("unexpected results: %+v", out.Results)
	}
	if len(out.Errors) != 1 || out.Errors[0].Status != "not_found" {
		t.Errorf("unexpected errors: %+v", out.Errors)
	}
}
