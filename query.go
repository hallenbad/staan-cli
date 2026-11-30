package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/ralphkuehnert/staan-cli/internal/config"
	"github.com/ralphkuehnert/staan-cli/internal/server"
	"github.com/ralphkuehnert/staan-cli/internal/staan"
)

// searchFlags holds the flag values of the query commands. The plain query
// command registers the SERP-level flags only; query-ai additionally
// registers the enrichment flags. That split mirrors the API's two documented
// variants: query is a plain search, query-ai the enriched "for AI" search.
type searchFlags struct {
	market         string
	offset         int
	maxSnippets    int
	minScore       float64
	fullContent    string
	includeDomains string
	excludeDomains string
	jsonOut        bool
}

// newSearchFlags registers the command's flags on fs. Flags must be set
// before the query text, since flag parsing stops at the first positional
// argument.
func newSearchFlags(fs *flag.FlagSet, enriched bool) *searchFlags {
	f := &searchFlags{}
	fs.StringVar(&f.market, "market", staan.DefaultMarket,
		"results market (language and region), e.g. en-us, de-de, fr-fr")
	fs.IntVar(&f.offset, "offset", 0,
		"pagination offset into the result list, one of 0, 10, 20, 30")
	fs.StringVar(&f.includeDomains, "include-domains", "",
		"comma-separated domains or site sections to keep, e.g. \"docs.python.org,linkedin.com/in\" (max 20; filters the result list, so fewer results come back)")
	fs.StringVar(&f.excludeDomains, "exclude-domains", "",
		"comma-separated domains or site sections to drop, e.g. \"pinterest.com,quora.com\" (max 20; filters the result list, so fewer results come back)")
	fs.BoolVar(&f.jsonOut, "json", false,
		"print the compact JSON also returned by the mcp command's web_search tool")
	if enriched {
		fs.IntVar(&f.maxSnippets, "max-snippets", staan.DefaultMaxSnippets,
			"scored content chunks per result, 1-10")
		fs.Float64Var(&f.minScore, "min-score", staan.DefaultMinScore,
			"chunk relevance floor in [0,1]")
		fs.StringVar(&f.fullContent, "full-content", "",
			"also return full page bodies: \"markdown\" or \"html\" (adds latency and enlarges the output)")
	}
	return f
}

func runQuery(args []string) error {
	return runSearch("query", args, false)
}

func runQueryAI(args []string) error {
	return runSearch("query-ai", args, true)
}

func runSearch(name string, args []string, enriched bool) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	f := newSearchFlags(fs, enriched)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: staan %s [flags] \"search terms\"\n\nFlags:\n", name)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	query, err := positionalQuery(fs, name)
	if err != nil {
		return err
	}

	params, err := f.params(query, enriched)
	if err != nil {
		return err
	}

	client, err := config.NewClient()
	if err != nil {
		return err
	}

	resp, err := client.Search(context.Background(), params)
	if err != nil {
		return err
	}

	if f.jsonOut {
		return printJSON(resp)
	}
	printSearch(resp, enriched)
	return nil
}

// positionalQuery joins the non-flag arguments into the query text. Anything
// starting with "-" after the query would silently become part of it (flag
// parsing stopped there), so that is rejected instead.
func positionalQuery(fs *flag.FlagSet, name string) (string, error) {
	rest := fs.Args()
	for _, a := range rest {
		if strings.HasPrefix(a, "-") {
			return "", fmt.Errorf("unexpected flag %q: set flags before the query, e.g. staan %s -market de-de \"search terms\"", a, name)
		}
	}
	query := strings.TrimSpace(strings.Join(rest, " "))
	if query == "" {
		return "", fmt.Errorf("missing query, e.g. staan %s \"search terms\"", name)
	}
	return query, nil
}

// params builds the request parameters. For query-ai it mirrors the mcp
// command's web_search tool: enrichment is always on, with the same defaults
// for max_snippets and min_score. For plain query, the enrichment fields stay
// zero so the API applies its own defaults.
func (f *searchFlags) params(query string, enriched bool) (staan.SearchParams, error) {
	params := staan.SearchParams{
		Query:  query,
		Market: f.market,
		Offset: f.offset,
	}
	if enriched {
		params.ExtraSnippets = true
		params.MaxSnippets = f.maxSnippets
		minScore := f.minScore
		params.MinScore = &minScore
		params.FullContent = f.fullContent
	}
	if f.includeDomains != "" {
		params.IncludeDomains = splitList(f.includeDomains)
	}
	if f.excludeDomains != "" {
		params.ExcludeDomains = splitList(f.excludeDomains)
	}
	if err := params.Validate(); err != nil {
		return staan.SearchParams{}, err
	}
	return params, nil
}

// splitList splits a comma-separated flag value into trimmed, non-empty items.
func splitList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// printJSON writes the compact search output shape (see
// server.SearchOutput), indented for reading; pipe through jq -c to compact.
func printJSON(resp *staan.SearchResponse) error {
	out, err := json.MarshalIndent(server.NewSearchOutput(resp), "", "  ")
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	fmt.Println(string(out))
	return nil
}

// printSearch renders results for the terminal. An empty extra_snippets or
// full_content means the page could not be fetched or had no relevant
// passage, so a note is printed rather than leaving the result bare.
func printSearch(resp *staan.SearchResponse, enriched bool) {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()

	if resp.Query.AlteredQuery != "" {
		fmt.Fprintf(w, "query rewritten to %q\n\n", resp.Query.AlteredQuery)
	}
	if len(resp.Web.Results) == 0 {
		fmt.Fprintln(w, "no results.")
		return
	}

	for i, r := range resp.Web.Results {
		fmt.Fprintf(w, "%d. %s\n   %s\n", i+1, r.Title, r.URL)
		if r.PublishedDate != "" {
			fmt.Fprintf(w, "   published: %s\n", r.PublishedDate)
		}
		if r.Snippet != "" {
			fmt.Fprintf(w, "   %s\n", r.Snippet)
		}
		for _, c := range r.ExtraSnippets {
			fmt.Fprintf(w, "   + %s\n", c.Chunk)
		}
		if enriched && len(r.ExtraSnippets) == 0 {
			fmt.Fprintln(w, "   + (no scored chunks: the page could not be fetched or had no relevant passage)")
		}
		if fc := r.FullContent; fc != nil && fc.Text != "" {
			fmt.Fprintf(w, "   --- full content (%s) ---\n", fc.Format)
			fmt.Fprintln(w, fc.Text)
		}
		fmt.Fprintln(w)
	}
}
