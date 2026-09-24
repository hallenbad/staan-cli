package staan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// sampleResponse is a trimmed copy of the documented enriched response.
const sampleResponse = `{
  "search_id": "01906c9e-7e3f-7000-8000-abc123def456",
  "query": {"q": "vector database comparison", "market": "en-us", "count": 10, "offset": 0},
  "web": {
    "results": [
      {
        "title": "Comparing vector databases",
        "url": "https://www.example.com/vector-dbs",
        "snippet": "A deep dive...",
        "display_url": "www.example.com > ai > vector-dbs",
        "hostname": "www.example.com",
        "published_date": "2024-09-10T00:00:00.000Z",
        "extra_snippets": [
          {"chunk": "Pinecone is fully managed...", "score": 0.91},
          {"chunk": "Qdrant offers self-hosting...", "score": 0.78}
        ],
        "full_content": {"text": "# Comparing", "format": "markdown", "length": 22100}
      }
    ]
  }
}`

func TestSearchGETDecodesEnrichedResponse(t *testing.T) {
	var gotMethod, gotQuery, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotQuery = r.URL.RawQuery
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, sampleResponse)
	}))
	defer srv.Close()

	client := NewClient("secret", WithBaseURL(srv.URL), WithRateLimit(1000, 1))
	resp, err := client.Search(context.Background(), SearchParams{
		Query:         "vector database comparison",
		Market:        "en-us",
		ExtraSnippets: true,
		MaxSnippets:   5,
		MinScore:      0.2,
		FullContent:   ContentMarkdown,
	})
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}

	if gotMethod != http.MethodGet {
		t.Errorf("method = %s, want GET", gotMethod)
	}
	if gotAuth != "Bearer secret" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer secret")
	}
	for _, want := range []string{"q=vector+database+comparison", "market=en-us", "extra_snippets=true", "max_snippets=5", "min_score=0.2", "full_content=markdown"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}

	if len(resp.Web.Results) != 1 {
		t.Fatalf("got %d results, want 1", len(resp.Web.Results))
	}
	result := resp.Web.Results[0]
	if len(result.ExtraSnippets) != 2 {
		t.Fatalf("got %d extra_snippets, want 2", len(result.ExtraSnippets))
	}
	if result.ExtraSnippets[0].Score != 0.91 {
		t.Errorf("top chunk score = %v, want 0.91", result.ExtraSnippets[0].Score)
	}
	if result.FullContent == nil || result.FullContent.Length != 22100 {
		t.Errorf("full_content not decoded: %+v", result.FullContent)
	}
	if result.PublishedDate != "2024-09-10T00:00:00.000Z" {
		t.Errorf("published_date = %q", result.PublishedDate)
	}
}

func TestSearchUsesPOSTForDomainArrays(t *testing.T) {
	var gotMethod string
	var body searchRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		fmt.Fprint(w, `{"search_id":"x","query":{"q":"q","market":"en-us","count":0,"offset":0},"web":{"results":[]}}`)
	}))
	defer srv.Close()

	client := NewClient("secret", WithBaseURL(srv.URL), WithRateLimit(1000, 1))
	_, err := client.Search(context.Background(), SearchParams{
		Query:          "climate tech",
		Market:         "en-us",
		IncludeDomains: []string{"lemonde.fr", "lesechos.fr"},
	})
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if len(body.IncludeDomains) != 2 || body.IncludeDomains[0] != "lemonde.fr" {
		t.Errorf("include_domains = %v", body.IncludeDomains)
	}
	if body.ExtraSnippets != nil {
		t.Errorf("extra_snippets should be omitted when disabled")
	}
	if body.Offset != nil {
		t.Errorf("offset should be omitted when zero")
	}
}

func TestSearchPOSTIncludesEnrichmentFlags(t *testing.T) {
	var raw string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		raw = string(b)
		fmt.Fprint(w, `{"search_id":"x","query":{"q":"q","market":"en-us","count":0,"offset":0},"web":{"results":[]}}`)
	}))
	defer srv.Close()

	client := NewClient("secret", WithBaseURL(srv.URL), WithRateLimit(1000, 1))
	_, err := client.Search(context.Background(), SearchParams{
		Query:          "q",
		Market:         "en-us",
		ExtraSnippets:  true,
		MaxSnippets:    3,
		MinScore:       0.1,
		IncludeDomains: []string{"a.com"},
	})
	if err != nil {
		t.Fatalf("Search error: %v", err)
	}
	for _, want := range []string{`"extra_snippets":true`, `"max_snippets":3`, `"min_score":0.1`} {
		if !strings.Contains(raw, want) {
			t.Errorf("POST body %s missing %s", raw, want)
		}
	}
}

func TestSearchReturnsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"message":"rate limit exceeded"}`)
	}))
	defer srv.Close()

	client := NewClient("secret", WithBaseURL(srv.URL), WithRateLimit(1000, 1))
	_, err := client.Search(context.Background(), SearchParams{Query: "q", Market: "en-us"})
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", apiErr.StatusCode)
	}
	if apiErr.Message != "rate limit exceeded" {
		t.Errorf("message = %q", apiErr.Message)
	}
}

func TestSearchRejectsMissingAPIKey(t *testing.T) {
	client := NewClient("", WithBaseURL("http://example.invalid"), WithRateLimit(1000, 1))
	if _, err := client.Search(context.Background(), SearchParams{Query: "q"}); err == nil {
		t.Fatal("expected an error for a missing API key")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		params  SearchParams
		wantErr bool
	}{
		{"valid plain", SearchParams{Query: "hello", Market: "en-us"}, false},
		{"empty query", SearchParams{Query: "  "}, true},
		{"default market ok", SearchParams{Query: "hello"}, false},
		{"malformed market", SearchParams{Query: "hello", Market: "english"}, true},
		{"underscore market", SearchParams{Query: "hello", Market: "en_us"}, true},
		{"unsupported market", SearchParams{Query: "hello", Market: "es-es"}, true},
		{"listed market en-gb", SearchParams{Query: "hello", Market: "en-gb"}, false},
		{"listed market en-sg", SearchParams{Query: "hello", Market: "en-sg"}, false},
		{"bad offset", SearchParams{Query: "hello", Offset: 5}, true},
		{"offset too high", SearchParams{Query: "hello", Offset: 40}, true},
		{"max offset ok", SearchParams{Query: "hello", Offset: 30}, false},
		{"max_snippets too high", SearchParams{Query: "q", ExtraSnippets: true, MaxSnippets: 11}, true},
		{"max_snippets ok", SearchParams{Query: "q", ExtraSnippets: true, MaxSnippets: 10}, false},
		{"min_score too high", SearchParams{Query: "q", ExtraSnippets: true, MinScore: 1.5}, true},
		{"bad full_content", SearchParams{Query: "q", FullContent: "text"}, true},
		{"full_content markdown ok", SearchParams{Query: "q", FullContent: ContentMarkdown}, false},
		{"mutually exclusive domains", SearchParams{Query: "q", IncludeDomains: []string{"a.com"}, ExcludeDomains: []string{"b.com"}}, true},
		{"too many include domains", SearchParams{Query: "q", IncludeDomains: make([]string, 11)}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.params.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateQueryLength(t *testing.T) {
	if err := (SearchParams{Query: strings.Repeat("a", MaxQueryLength)}).Validate(); err != nil {
		t.Errorf("exactly max length should be valid: %v", err)
	}
	if err := (SearchParams{Query: strings.Repeat("a", MaxQueryLength+1)}).Validate(); err == nil {
		t.Error("over max length should be rejected")
	}
}
