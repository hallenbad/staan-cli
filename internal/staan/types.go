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
	// FetchPath is the content extraction endpoint (POST).
	FetchPath = "/v1/fetch"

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
	// MaxDomains is the maximum number of include/exclude domains or site sections.
	MaxDomains = 20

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

	// MinFetchURLs and MaxFetchURLs bound FetchParams.URLs.
	MinFetchURLs = 1
	MaxFetchURLs = 10
	// MinMaxAge is the lowest accepted max_age (-1 means cache only).
	MinMaxAge = -1

	// FetchFormatMarkdown and FetchFormatText are the accepted fetch formats.
	FetchFormatMarkdown = "markdown"
	FetchFormatText     = "text"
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
	// Market is the language/region, e.g. "en-us", "fr-fr", "de-de". Empty
	// means DefaultMarket, which the client sends explicitly so the API's own
	// fr-fr default never applies.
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
	// ExtraSnippets is true. Nil leaves the API default; a pointer is needed
	// because 0 is a meaningful value ("keep every chunk").
	MinScore *float64
	// FullContent requests the full page body. Accepts "markdown" or "html".
	// Setting it also triggers reranking.
	FullContent string

	// IncludeDomains restricts results to these domains or site sections, e.g.
	// "linkedin.com/in" (POST only, max 20). Mutually exclusive with
	// ExcludeDomains. It filters the result list rather than steering the
	// search, so fewer results (possibly none) come back.
	IncludeDomains []string
	// ExcludeDomains removes these domains or site sections from results
	// (POST only, max 20). Mutually exclusive with IncludeDomains. Like
	// IncludeDomains, it shrinks the result list.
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

// FetchParams holds the inputs for a Fetch API request (POST /v1/fetch).
type FetchParams struct {
	// URLs is the list of 1 to 10 URLs to fetch.
	URLs []string
	// Format is the desired content format: "markdown" (default when empty)
	// or "text".
	Format string
	// IncludeImages keeps main-content images as markdown image syntax.
	// Requires Format to be markdown (or empty).
	IncludeImages bool
	// IncludeRawHTML also returns raw_html on each result.
	IncludeRawHTML bool
	// MaxAge sets the maximum cached page age in seconds: 0 forces a live
	// fetch, -1 serves cache only. Nil leaves the API default.
	MaxAge *int
}

// FetchResponse mirrors the /v1/fetch response envelope.
type FetchResponse struct {
	RequestID string        `json:"request_id"`
	Results   []FetchResult `json:"results"`
	Errors    []FetchError  `json:"errors"`
	Usage     FetchUsage    `json:"usage"`
}

// FetchResult is a single successfully fetched or raw-HTML page.
type FetchResult struct {
	URL           string        `json:"url"`
	FinalURL      string        `json:"final_url,omitempty"`
	Title         string        `json:"title,omitempty"`
	Content       *string       `json:"content"`
	ContentError  string        `json:"content_error,omitempty"`
	ContentFormat string        `json:"content_format"`
	FileType      string        `json:"file_type"`
	RawHTML       string        `json:"raw_html,omitempty"`
	Metadata      FetchMetadata `json:"metadata"`
	FetchedAt     string        `json:"fetched_at,omitempty"`
	Source        string        `json:"source"`
}

// FetchMetadata carries optional page metadata resolved during extraction.
type FetchMetadata struct {
	Description string `json:"description,omitempty"`
	Language    string `json:"language,omitempty"`
	SiteName    string `json:"site_name,omitempty"`
	PublishedAt string `json:"published_at,omitempty"`
	Image       string `json:"image,omitempty"`
}

// FetchError describes a URL that could not be served.
type FetchError struct {
	URL        string `json:"url"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"http_status,omitempty"`
}

// FetchUsage reports billing for a /v1/fetch call.
type FetchUsage struct {
	URLsBilled int `json:"urls_billed"`
}
