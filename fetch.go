package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ralphkuehnert/staan-cli/internal/config"
	"github.com/ralphkuehnert/staan-cli/internal/server"
	"github.com/ralphkuehnert/staan-cli/internal/staan"
)

type fetchFlags struct {
	format         string
	includeImages  bool
	includeRawHTML bool
	maxAge         string
	jsonOut        bool
}

func newFetchFlags(fs *flag.FlagSet) *fetchFlags {
	f := &fetchFlags{}
	fs.StringVar(&f.format, "format", staan.FetchFormatMarkdown,
		"output format: \"markdown\" or \"text\"")
	fs.BoolVar(&f.includeImages, "include-images", false,
		"keep main-content images in markdown output (requires -format markdown)")
	fs.BoolVar(&f.includeRawHTML, "include-raw-html", false,
		"also include raw HTML in the response")
	fs.StringVar(&f.maxAge, "max-age", "",
		"max cached age in seconds (0 = always live, -1 = cache only; unset = any cached)")
	fs.BoolVar(&f.jsonOut, "json", false,
		"print the compact JSON also returned by the mcp command's web_fetch tool")
	return f
}

func runFetch(args []string) error {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	f := newFetchFlags(fs)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: staan fetch [flags] <url> [url...]\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	urls, err := positionalURLs(fs)
	if err != nil {
		return err
	}

	params, err := f.params(urls)
	if err != nil {
		return err
	}

	client, err := config.NewClient()
	if err != nil {
		return err
	}

	resp, err := client.Fetch(context.Background(), params)
	if err != nil {
		return err
	}

	if f.jsonOut {
		return printFetchJSON(resp)
	}
	printFetch(resp)
	return nil
}

func positionalURLs(fs *flag.FlagSet) ([]string, error) {
	rest := fs.Args()
	for _, a := range rest {
		if strings.HasPrefix(a, "-") {
			return nil, fmt.Errorf("unexpected flag %q: set flags before URLs, e.g. staan fetch -format text https://example.com", a)
		}
	}
	urls := make([]string, 0, len(rest))
	for _, a := range rest {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			urls = append(urls, trimmed)
		}
	}
	if len(urls) == 0 {
		return nil, fmt.Errorf("missing URL, e.g. staan fetch https://example.com")
	}
	return urls, nil
}

func (f *fetchFlags) params(urls []string) (staan.FetchParams, error) {
	params := staan.FetchParams{
		URLs:           urls,
		Format:         f.format,
		IncludeImages:  f.includeImages,
		IncludeRawHTML: f.includeRawHTML,
	}
	if strings.TrimSpace(f.maxAge) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(f.maxAge))
		if err != nil {
			return staan.FetchParams{}, fmt.Errorf("invalid -max-age %q: must be an integer", f.maxAge)
		}
		params.MaxAge = &n
	}
	if err := params.Validate(); err != nil {
		return staan.FetchParams{}, err
	}
	return params, nil
}

func printFetchJSON(resp *staan.FetchResponse) error {
	out, err := json.MarshalIndent(server.NewFetchOutput(resp), "", "  ")
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	fmt.Println(string(out))
	return nil
}

func printFetch(resp *staan.FetchResponse) {
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()

	for i, r := range resp.Results {
		if i > 0 {
			fmt.Fprintln(w)
		}
		title := r.Title
		if title == "" {
			title = r.URL
		}
		fmt.Fprintf(w, "%s\n%s\n", title, r.URL)
		if r.FinalURL != "" && r.FinalURL != r.URL {
			fmt.Fprintf(w, "final url: %s\n", r.FinalURL)
		}
		fmt.Fprintf(w, "source: %s | type: %s | format: %s", r.Source, r.FileType, r.ContentFormat)
		if r.FetchedAt != "" {
			fmt.Fprintf(w, " | fetched: %s", r.FetchedAt)
		}
		fmt.Fprintln(w)
		if r.Metadata.PublishedAt != "" {
			fmt.Fprintf(w, "published: %s\n", r.Metadata.PublishedAt)
		}
		if r.Content != nil {
			fmt.Fprintln(w)
			fmt.Fprintln(w, *r.Content)
		} else if r.ContentError != "" {
			fmt.Fprintf(w, "(no extracted content: %s)\n", r.ContentError)
		}
		if r.RawHTML != "" {
			fmt.Fprintln(w, "--- raw html ---")
			fmt.Fprintln(w, r.RawHTML)
		}
	}

	if len(resp.Errors) > 0 {
		if len(resp.Results) > 0 {
			fmt.Fprintln(w)
		}
		for _, e := range resp.Errors {
			if e.HTTPStatus != 0 {
				fmt.Fprintf(w, "error: %s [%s, HTTP %d]: %s\n", e.URL, e.Status, e.HTTPStatus, e.Message)
			} else {
				fmt.Fprintf(w, "error: %s [%s]: %s\n", e.URL, e.Status, e.Message)
			}
		}
	}
}
