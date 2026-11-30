package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"

	"github.com/ralphkuehnert/staan-cli/internal/staan"
)

func TestParamsPlainQueryHasNoEnrichment(t *testing.T) {
	f := &searchFlags{market: staan.DefaultMarket}
	params, err := f.params("test query", false)
	if err != nil {
		t.Fatalf("params error: %v", err)
	}
	if params.Query != "test query" || params.Market != staan.DefaultMarket {
		t.Errorf("unexpected params: %+v", params)
	}
	if params.ExtraSnippets {
		t.Error("plain query must not enable enrichment")
	}
	if params.MaxSnippets != 0 || params.MinScore != nil || params.FullContent != "" {
		t.Errorf("enrichment fields must stay unset, got: %+v", params)
	}
}

// The query-ai command must mirror the mcp command's web_search tool, whose
// handler hardcodes ExtraSnippets and the max_snippets/min_score defaults.
func TestParamsQueryAIEnriched(t *testing.T) {
	f := &searchFlags{
		market:      staan.DefaultMarket,
		maxSnippets: staan.DefaultMaxSnippets,
		minScore:    staan.DefaultMinScore,
	}
	params, err := f.params("test query", true)
	if err != nil {
		t.Fatalf("params error: %v", err)
	}
	if !params.ExtraSnippets {
		t.Error("query-ai must enable enrichment")
	}
	if params.MaxSnippets != staan.DefaultMaxSnippets {
		t.Errorf("max_snippets = %d, want %d", params.MaxSnippets, staan.DefaultMaxSnippets)
	}
	if params.MinScore == nil || *params.MinScore != staan.DefaultMinScore {
		t.Errorf("min_score = %v, want %v", params.MinScore, staan.DefaultMinScore)
	}
	if params.FullContent != "" {
		t.Errorf("full_content = %q, want unset", params.FullContent)
	}
}

func TestParamsFullContentAndMinScore(t *testing.T) {
	f := &searchFlags{
		market:      staan.DefaultMarket,
		maxSnippets: staan.DefaultMaxSnippets,
		minScore:    0.5,
		fullContent: staan.ContentMarkdown,
	}
	params, err := f.params("q", true)
	if err != nil {
		t.Fatalf("params error: %v", err)
	}
	if params.FullContent != staan.ContentMarkdown {
		t.Errorf("full_content = %q, want %q", params.FullContent, staan.ContentMarkdown)
	}
	if params.MinScore == nil || *params.MinScore != 0.5 {
		t.Errorf("min_score = %v, want 0.5", params.MinScore)
	}
}

func TestParamsValidationErrorsSurface(t *testing.T) {
	tests := []struct {
		name string
		f    *searchFlags
	}{
		{
			name: "invalid full_content",
			f:    &searchFlags{market: staan.DefaultMarket, maxSnippets: 3, minScore: 0.1, fullContent: "pdf"},
		},
		{
			name: "max_snippets out of range",
			f:    &searchFlags{market: staan.DefaultMarket, maxSnippets: 11, minScore: 0.1},
		},
		{
			name: "unsupported market",
			f:    &searchFlags{market: "xx-xx", maxSnippets: 3, minScore: 0.1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.f.params("q", true); err == nil {
				t.Error("expected a validation error")
			}
		})
	}
}

func TestParamsDomainFilters(t *testing.T) {
	f := &searchFlags{market: staan.DefaultMarket, includeDomains: "docs.python.org, github.com"}
	params, err := f.params("q", false)
	if err != nil {
		t.Fatalf("params error: %v", err)
	}
	if len(params.IncludeDomains) != 2 || params.IncludeDomains[0] != "docs.python.org" {
		t.Errorf("include_domains = %v", params.IncludeDomains)
	}

	both := &searchFlags{market: staan.DefaultMarket, includeDomains: "a.com", excludeDomains: "b.com"}
	if _, err := both.params("q", false); err == nil {
		t.Error("include and exclude domains are mutually exclusive")
	}
}

func TestSplitList(t *testing.T) {
	got := splitList("docs.python.org, github.com ,,")
	if len(got) != 2 || got[0] != "docs.python.org" || got[1] != "github.com" {
		t.Errorf("splitList = %v", got)
	}
}

func TestPositionalQuery(t *testing.T) {
	parse := func(t *testing.T, args []string) *flag.FlagSet {
		t.Helper()
		fs := flag.NewFlagSet("query", flag.ContinueOnError)
		newSearchFlags(fs, false)
		if err := fs.Parse(args); err != nil {
			t.Fatalf("parse error: %v", err)
		}
		return fs
	}

	fs := parse(t, []string{"hello", "world"})
	query, err := positionalQuery(fs, "query")
	if err != nil {
		t.Fatalf("positionalQuery error: %v", err)
	}
	if query != "hello world" {
		t.Errorf("query = %q, want %q", query, "hello world")
	}

	fs = parse(t, []string{"hello", "-json"})
	if _, err := positionalQuery(fs, "query"); err == nil {
		t.Error("a flag after the query must be rejected, not folded into the query")
	}

	fs = parse(t, []string{})
	if _, err := positionalQuery(fs, "query"); err == nil {
		t.Error("an empty query must be rejected")
	}
}

func TestFetchFlagsParams(t *testing.T) {
	f := &fetchFlags{format: staan.FetchFormatMarkdown, maxAge: "3600"}
	params, err := f.params([]string{"https://example.com"})
	if err != nil {
		t.Fatalf("params error: %v", err)
	}
	if params.MaxAge == nil || *params.MaxAge != 3600 {
		t.Errorf("MaxAge = %v, want 3600", params.MaxAge)
	}

	badMaxAge := &fetchFlags{format: staan.FetchFormatMarkdown, maxAge: "abc"}
	if _, err := badMaxAge.params([]string{"https://example.com"}); err == nil {
		t.Error("expected error for non-integer max-age")
	}

	badCombo := &fetchFlags{format: staan.FetchFormatText, includeImages: true}
	if _, err := badCombo.params([]string{"https://example.com"}); err == nil {
		t.Error("expected error for include-images with text format")
	}
}

func TestPositionalURLs(t *testing.T) {
	parse := func(t *testing.T, args []string) *flag.FlagSet {
		t.Helper()
		fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
		newFetchFlags(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatalf("parse error: %v", err)
		}
		return fs
	}

	fs := parse(t, []string{"https://a.com", "https://b.com"})
	urls, err := positionalURLs(fs)
	if err != nil {
		t.Fatalf("positionalURLs error: %v", err)
	}
	if len(urls) != 2 || urls[0] != "https://a.com" || urls[1] != "https://b.com" {
		t.Errorf("urls = %v", urls)
	}

	fs = parse(t, []string{"https://a.com", "-json"})
	if _, err := positionalURLs(fs); err == nil {
		t.Error("a flag after URLs must be rejected")
	}

	fs = parse(t, []string{})
	if _, err := positionalURLs(fs); err == nil {
		t.Error("empty URLs must be rejected")
	}
}

func TestWriteSkill(t *testing.T) {
	var buf bytes.Buffer
	if err := writeSkill(&buf, nil); err != nil {
		t.Fatalf("writeSkill error: %v", err)
	}
	got := buf.String()
	if !strings.HasPrefix(got, "---\nname: staan\n") {
		t.Errorf("skill output missing YAML frontmatter, got:\n%s", got[:min(len(got), 120)])
	}
	for _, want := range []string{"description:", "staan query", "staan query-ai", "staan fetch"} {
		if !strings.Contains(got, want) {
			t.Errorf("skill output missing %q", want)
		}
	}

	if err := writeSkill(&buf, []string{"extra"}); err == nil {
		t.Error("expected error for unexpected positional argument")
	}
}

func TestRunMCPHelpAndUnexpectedArg(t *testing.T) {
	if err := run([]string{"mcp", "-h"}); err != nil {
		t.Errorf("mcp -h returned error: %v", err)
	}
	if err := run([]string{"mcp", "extra"}); err == nil {
		t.Error("expected error for unexpected positional argument on mcp")
	}
	if err := run([]string{"query", "-bogus-flag"}); err == nil {
		t.Error("expected error for unknown flag without exiting process")
	}
}

func TestRunVersionAndHelp(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"-v"}, {"--help"}, {"-h"}, {"help"}} {
		if err := run(args); err != nil {
			t.Errorf("run(%q) returned error: %v", args, err)
		}
	}
}

func TestVersionStringPrefersBuildTimeValue(t *testing.T) {
	orig := version
	t.Cleanup(func() { version = orig })
	version = "v9.8.7"
	if got := versionString(); got != "v9.8.7" {
		t.Errorf("versionString() = %q, want %q", got, "v9.8.7")
	}
	if got := versionString(); got == "" {
		t.Error("versionString() must never be empty")
	}
}
