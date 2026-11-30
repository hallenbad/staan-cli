package server

import "github.com/ralphkuehnert/staan-cli/internal/staan"

// SearchOutput is the compact view of a search response shared by the
// web_search tool and the staan CLI's -json mode. Fields an agent cannot use
// to answer or cite (search id, favicon, thumbnail, display URL, hostname,
// chunk scores) are dropped, and the JSON is not indented, since every byte
// lands in the context window.
type SearchOutput struct {
	// AlteredQuery is set only when the API rewrote the query, so the agent
	// can tell its results answer a different query than it sent.
	AlteredQuery string         `json:"altered_query,omitempty"`
	Results      []ResultOutput `json:"results"`
}

type ResultOutput struct {
	Title         string `json:"title"`
	URL           string `json:"url"`
	Snippet       string `json:"snippet,omitempty"`
	PublishedDate string `json:"published_date,omitempty"`
	// ExtraSnippets is always present: enrichment is always on, so [] means the
	// page could not be fetched or no chunk reached min_score.
	ExtraSnippets []string `json:"extra_snippets"`
	// FullContent is present only when full_content was requested. An empty
	// string means the page could not be fetched.
	FullContent *string `json:"full_content,omitempty"`
}

// NewSearchOutput maps a raw API response onto SearchOutput.
func NewSearchOutput(resp *staan.SearchResponse) SearchOutput {
	out := SearchOutput{
		AlteredQuery: resp.Query.AlteredQuery,
		Results:      make([]ResultOutput, 0, len(resp.Web.Results)),
	}
	for _, r := range resp.Web.Results {
		res := ResultOutput{
			Title:         r.Title,
			URL:           r.URL,
			Snippet:       r.Snippet,
			PublishedDate: r.PublishedDate,
			ExtraSnippets: make([]string, 0, len(r.ExtraSnippets)),
		}
		for _, c := range r.ExtraSnippets {
			res.ExtraSnippets = append(res.ExtraSnippets, c.Chunk)
		}
		if r.FullContent != nil {
			text := r.FullContent.Text
			res.FullContent = &text
		}
		out.Results = append(out.Results, res)
	}
	return out
}

// FetchOutput is the compact view of a FetchResponse shared by the web_fetch
// MCP tool and `staan fetch -json`.
type FetchOutput struct {
	Results []FetchResultOutput `json:"results"`
	Errors  []staan.FetchError  `json:"errors,omitempty"`
}

// FetchResultOutput holds the agent-useful fields of a fetched page.
type FetchResultOutput struct {
	URL           string  `json:"url"`
	FinalURL      string  `json:"final_url,omitempty"`
	Title         string  `json:"title,omitempty"`
	Content       *string `json:"content"`
	ContentError  string  `json:"content_error,omitempty"`
	ContentFormat string  `json:"content_format"`
	FileType      string  `json:"file_type"`
	RawHTML       string  `json:"raw_html,omitempty"`
	PublishedAt   string  `json:"published_at,omitempty"`
	Language      string  `json:"language,omitempty"`
	SiteName      string  `json:"site_name,omitempty"`
	Source        string  `json:"source"`
	FetchedAt     string  `json:"fetched_at,omitempty"`
}

// NewFetchOutput maps a raw FetchResponse onto FetchOutput.
func NewFetchOutput(resp *staan.FetchResponse) FetchOutput {
	out := FetchOutput{
		Results: make([]FetchResultOutput, 0, len(resp.Results)),
		Errors:  resp.Errors,
	}
	for _, r := range resp.Results {
		res := FetchResultOutput{
			URL:           r.URL,
			FinalURL:      r.FinalURL,
			Title:         r.Title,
			Content:       r.Content,
			ContentError:  r.ContentError,
			ContentFormat: r.ContentFormat,
			FileType:      r.FileType,
			RawHTML:       r.RawHTML,
			PublishedAt:   r.Metadata.PublishedAt,
			Language:      r.Metadata.Language,
			SiteName:      r.Metadata.SiteName,
			Source:        r.Source,
			FetchedAt:     r.FetchedAt,
		}
		out.Results = append(out.Results, res)
	}
	return out
}
