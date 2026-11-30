package staan

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

// Defaults for the HTTP client and rate limiter.
const (
	// DefaultTimeout is the recommended client timeout when enrichment is
	// enabled (the docs suggest 8-10s).
	DefaultTimeout = 10 * time.Second
	// DefaultRateLimit matches the documented 20 req/s limit.
	DefaultRateLimit = 20
	// DefaultRateBurst is the token bucket burst size.
	DefaultRateBurst = 20

	// maxErrorMessageBytes caps a raw error body copied into APIError.
	maxErrorMessageBytes = 500
	// maxErrorBodyBytes caps how much of an error response body is read.
	maxErrorBodyBytes = 64 << 10
	// maxResponseBodyBytes caps how much of a 2xx JSON response body is read.
	maxResponseBodyBytes = 64 << 20
)

// Client is a Staan Web Search API client. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	limiter    *rate.Limiter
	timeout    *time.Duration
}

// Option customizes a Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL (useful for tests).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(baseURL, "/") }
}

// WithHTTPClient replaces the underlying HTTP client (shallow-copied so client
// options do not mutate the caller's instance).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			cp := *hc
			c.httpClient = &cp
		}
	}
}

// WithTimeout sets the HTTP client timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		c.timeout = &d
	}
}

// WithRateLimit sets the request rate (requests/second) and burst size.
func WithRateLimit(perSecond float64, burst int) Option {
	return func(c *Client) { c.limiter = rate.NewLimiter(rate.Limit(perSecond), burst) }
}

// NewClient builds a Client. apiKey is sent as a Bearer token and must not be
// empty.
func NewClient(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:  apiKey,
		baseURL: DefaultBaseURL,
		limiter: rate.NewLimiter(DefaultRateLimit, DefaultRateBurst),
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: DefaultTimeout}
	}
	if c.timeout != nil {
		c.httpClient.Timeout = *c.timeout
	}
	return c
}

// APIError describes a non-2xx response from the API.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("staan: unexpected status %d", e.StatusCode)
	}
	return fmt.Sprintf("staan: status %d: %s", e.StatusCode, e.Message)
}

// Search performs a web search. It uses POST when array-based domain filters
// are set (they are POST-only) and GET otherwise. Both methods are otherwise
// equivalent.
func (c *Client) Search(ctx context.Context, params SearchParams) (*SearchResponse, error) {
	if strings.TrimSpace(c.apiKey) == "" {
		return nil, fmt.Errorf("staan: missing API key")
	}
	if err := params.Validate(); err != nil {
		return nil, fmt.Errorf("staan: invalid params: %w", err)
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("staan: rate limiter: %w", err)
	}

	if params.UsesDomainArrays() {
		return c.do(ctx, http.MethodPost, params)
	}
	return c.do(ctx, http.MethodGet, params)
}

func (c *Client) do(ctx context.Context, method string, params SearchParams) (*SearchResponse, error) {
	endpoint := c.baseURL + SearchPath

	var (
		body    io.Reader
		request *http.Request
		err     error
	)

	switch method {
	case http.MethodGet:
		request, err = http.NewRequestWithContext(ctx, method, endpoint+"?"+params.encodeQuery(), nil)
	case http.MethodPost:
		payload, mErr := json.Marshal(params.toRequest())
		if mErr != nil {
			return nil, fmt.Errorf("staan: encode request: %w", mErr)
		}
		body = bytes.NewReader(payload)
		request, err = http.NewRequestWithContext(ctx, method, endpoint, body)
		if err == nil {
			request.Header.Set("Content-Type", "application/json")
		}
	default:
		return nil, fmt.Errorf("staan: unsupported method %q", method)
	}
	if err != nil {
		return nil, fmt.Errorf("staan: build request: %w", err)
	}

	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("staan: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := readResponseBody(resp)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{StatusCode: resp.StatusCode, Message: extractMessage(raw)}
	}

	var out SearchResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("staan: decode response: %w", err)
	}
	return &out, nil
}

// Fetch retrieves and extracts the main content of 1 to 10 URLs via POST /v1/fetch.
func (c *Client) Fetch(ctx context.Context, params FetchParams) (*FetchResponse, error) {
	if strings.TrimSpace(c.apiKey) == "" {
		return nil, fmt.Errorf("staan: missing API key")
	}
	if err := params.Validate(); err != nil {
		return nil, fmt.Errorf("staan: invalid params: %w", err)
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("staan: rate limiter: %w", err)
	}

	payload, err := json.Marshal(params.toRequest())
	if err != nil {
		return nil, fmt.Errorf("staan: encode request: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+FetchPath, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("staan: build request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("staan: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := readResponseBody(resp)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{StatusCode: resp.StatusCode, Message: extractMessage(raw)}
	}

	var out FetchResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("staan: decode response: %w", err)
	}
	return &out, nil
}

type fetchRequest struct {
	URLs           []string `json:"urls"`
	Format         string   `json:"format,omitempty"`
	IncludeImages  bool     `json:"include_images,omitempty"`
	IncludeRawHTML bool     `json:"include_raw_html,omitempty"`
	MaxAge         *int     `json:"max_age,omitempty"`
}

func (p FetchParams) toRequest() fetchRequest {
	urls := make([]string, len(p.URLs))
	for i, u := range p.URLs {
		urls[i] = strings.TrimSpace(u)
	}
	req := fetchRequest{
		URLs:           urls,
		Format:         p.Format,
		IncludeImages:  p.IncludeImages,
		IncludeRawHTML: p.IncludeRawHTML,
	}
	if p.MaxAge != nil {
		maxAge := *p.MaxAge
		req.MaxAge = &maxAge
	}
	return req
}

// searchRequest is the JSON body sent on POST. Fields are omitted when unset
// so the API applies its own defaults.
type searchRequest struct {
	Q              string   `json:"q"`
	Market         string   `json:"market,omitempty"`
	Offset         *int     `json:"offset,omitempty"`
	ExtraSnippets  *bool    `json:"extra_snippets,omitempty"`
	MaxSnippets    *int     `json:"max_snippets,omitempty"`
	MinScore       *float64 `json:"min_score,omitempty"`
	FullContent    string   `json:"full_content,omitempty"`
	IncludeDomains []string `json:"include_domains,omitempty"`
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
}

func (p SearchParams) toRequest() searchRequest {
	req := searchRequest{
		Q:              p.Query,
		Market:         p.market(),
		FullContent:    p.FullContent,
		IncludeDomains: trimSlice(p.IncludeDomains),
		ExcludeDomains: trimSlice(p.ExcludeDomains),
	}
	if p.Offset != 0 {
		offset := p.Offset
		req.Offset = &offset
	}
	if p.ExtraSnippets {
		enabled := true
		req.ExtraSnippets = &enabled
	}
	if p.ExtraSnippets && p.MaxSnippets != 0 {
		snippets := p.MaxSnippets
		req.MaxSnippets = &snippets
	}
	if p.ExtraSnippets && p.MinScore != nil {
		score := *p.MinScore
		req.MinScore = &score
	}
	return req
}

func (p SearchParams) encodeQuery() string {
	values := url.Values{}
	values.Set("q", p.Query)
	values.Set("market", p.market())
	if p.Offset != 0 {
		values.Set("offset", strconv.Itoa(p.Offset))
	}
	if p.ExtraSnippets {
		values.Set("extra_snippets", "true")
		if p.MaxSnippets != 0 {
			values.Set("max_snippets", strconv.Itoa(p.MaxSnippets))
		}
		if p.MinScore != nil {
			values.Set("min_score", strconv.FormatFloat(*p.MinScore, 'f', -1, 64))
		}
	}
	if p.FullContent != "" {
		values.Set("full_content", p.FullContent)
	}
	return values.Encode()
}

// market returns the market to send, substituting DefaultMarket when unset.
func (p SearchParams) market() string {
	if p.Market == "" {
		return DefaultMarket
	}
	return p.Market
}

func trimSlice(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = strings.TrimSpace(s)
	}
	return out
}

func readResponseBody(resp *http.Response) ([]byte, error) {
	limit := int64(maxResponseBodyBytes)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		limit = maxErrorBodyBytes
		raw, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		if err != nil {
			return nil, fmt.Errorf("staan: read response: %w", err)
		}
		return raw, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("staan: read response: %w", err)
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("staan: response body exceeds %d bytes", limit)
	}
	return raw, nil
}

// extractMessage pulls a human-readable error out of an API error body,
// falling back to the raw body when it is not the expected shape.
func extractMessage(raw []byte) string {
	var envelope struct {
		Code    string `json:"code"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil {
		if envelope.Message != "" {
			return envelope.Message
		}
		if envelope.Code != "" {
			return envelope.Code
		}
		if envelope.Error != "" {
			return envelope.Error
		}
	}
	// A non-JSON body is often an HTML error page from a proxy; keep the start
	// only, since the message ends up in the agent's context.
	msg := strings.TrimSpace(string(raw))
	if len(msg) > maxErrorMessageBytes {
		msg = strings.ToValidUTF8(msg[:maxErrorMessageBytes], "") + "…"
	}
	return msg
}
