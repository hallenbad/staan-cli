// Package staan implements a client for the Staan Web Search API.
//
// The "Web Search for AI" behavior described at
// https://docs.staan.ai/docs/web-for-ai is not a separate endpoint: it is the
// same GET/POST https://api.staan.ai/v2/search/web endpoint with the
// enrichment switches (extra_snippets, full_content, max_snippets, min_score)
// turned on. This package exposes one client that covers both the plain SERP
// and the enriched, reranked, RAG-oriented response.
package staan

// API constants and documented limits.
const (
	// DefaultBaseURL is the Staan API host.
	DefaultBaseURL = "https://api.staan.ai"
	// SearchPath is the shared web search endpoint (GET and POST).
	SearchPath = "/v2/search/web"

	// DefaultMarket is the market used when none is supplied. Note the API's
	// own default is fr-fr; this server defaults to en-us.
	DefaultMarket = "en-us"

	// MaxQueryLength is the documented maximum length of q, in characters.
	MaxQueryLength = 400
	// MaxOffset is the highest accepted pagination offset.
	MaxOffset = 30
	// OffsetStep is the page size; valid offsets are 0, 10, 20, 30.
	OffsetStep = 10
	// ResultsPerPage is fixed at 10 by the API.
	ResultsPerPage = 10
	// MaxDomains is the maximum number of include/exclude domains.
	MaxDomains = 10

	// MinSnippets and MaxSnippets bound max_snippets.
	MinSnippets = 1
	MaxSnippets = 10
	// DefaultMaxSnippets is the API default for max_snippets.
	DefaultMaxSnippets = 3
	// DefaultMinScore is the API default for min_score.
	DefaultMinScore = 0.1

	// ContentMarkdown and ContentHTML are the accepted full_content formats.
	ContentMarkdown = "markdown"
	ContentHTML     = "html"
)

// SupportedMarkets lists every value accepted by the `market` parameter, in the
// order the API reference presents them.
var SupportedMarkets = []string{
	"fr-fr",
	"de-de",
	"en-us",
	"en-gb",
	"en-fr",
	"en-ca",
	"en-au",
	"en-in",
	"en-ie",
	"en-nz",
	"en-za",
	"en-sg",
}

// SearchParams holds the inputs for a web search request.
//
// Base parameters (Query, Market, Offset, IncludeDomains, ExcludeDomains)
// apply to plain searches. The enrichment fields (ExtraSnippets, MaxSnippets,
// MinScore, FullContent) activate the "for AI" pipeline: parallel page fetch,
// chunking, reranking, and filtering.
type SearchParams struct {
	// Query is the search query (max 400 characters). Supports the
	// Google-style site: and -site: operators.
	Query string
	// Market is the language/region, e.g. "en-us", "fr-fr", "de-de".
	Market string
	// Offset is the pagination offset: 0, 10, 20, or 30.
	Offset int

	// ExtraSnippets fetches result pages and returns semantically scored
	// chunks. Enabling it triggers reranking.
	ExtraSnippets bool
	// MaxSnippets is the maximum scored chunks per URL (1-10). Only applied
	// when ExtraSnippets is true.
	MaxSnippets int
	// MinScore is the minimum chunk relevance in [0, 1]. Only applied when
	// ExtraSnippets is true.
	MinScore float64
	// FullContent requests the full page body. Accepts "markdown" or "html".
	// Setting it also triggers reranking.
	FullContent string

	// IncludeDomains restricts results to these domains (POST only, max 10).
	// Mutually exclusive with ExcludeDomains.
	IncludeDomains []string
	// ExcludeDomains removes these domains from results (POST only, max 10).
	// Mutually exclusive with IncludeDomains.
	ExcludeDomains []string
}

// SearchResponse mirrors the API response envelope.
type SearchResponse struct {
	SearchID string    `json:"search_id"`
	Query    QueryInfo `json:"query"`
	Web      WebBlock  `json:"web"`
}

// QueryInfo echoes the query the API executed.
type QueryInfo struct {
	Q            string `json:"q"`
	AlteredQuery string `json:"altered_query,omitempty"`
	Market       string `json:"market"`
	Count        int    `json:"count"`
	Offset       int    `json:"offset"`
}

// WebBlock wraps the list of web results.
type WebBlock struct {
	Results []Result `json:"results"`
}

// Result is a single web result. The enrichment fields are populated when the
// corresponding switches are enabled.
type Result struct {
	Title      string `json:"title"`
	URL        string `json:"url"`
	Snippet    string `json:"snippet"`
	DisplayURL string `json:"display_url"`
	Hostname   string `json:"hostname"`
	// FaviconURL, Thumbnail, and PublishedDate are only sometimes present.
	FaviconURL    string `json:"favicon_url,omitempty"`
	Thumbnail     string `json:"thumbnail,omitempty"`
	PublishedDate string `json:"published_date,omitempty"`
	// ExtraSnippets is deliberately not omitempty: an empty array is
	// meaningful. The API returns [] when the page could not be fetched or no
	// chunk scored above min_score, and callers need to tell that apart from
	// "enrichment was not requested".
	ExtraSnippets []Chunk `json:"extra_snippets"`
	FullContent   *Page   `json:"full_content,omitempty"`
}

// Chunk is a scored content passage returned by extra_snippets.
type Chunk struct {
	Chunk string  `json:"chunk"`
	Score float64 `json:"score"`
}

// Page is the full page body returned by full_content. On a fetch failure it
// is present with an empty Text and a Length of 0.
type Page struct {
	Text   string `json:"text"`
	Format string `json:"format"`
	Length int    `json:"length"`
}

// UsesDomainArrays reports whether the request needs POST, which is required
// for the array-based domain filters.
func (p SearchParams) UsesDomainArrays() bool {
	return len(p.IncludeDomains) > 0 || len(p.ExcludeDomains) > 0
}
