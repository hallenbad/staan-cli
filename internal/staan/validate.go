package staan

import (
	"fmt"
	"net/url"
	"strings"
)

// Validate checks SearchParams against the documented API limits. It returns
// an error describing the first violated constraint, or nil when the params
// are acceptable.
func (p SearchParams) Validate() error {
	if strings.TrimSpace(p.Query) == "" {
		return fmt.Errorf("q is required")
	}
	if len([]rune(p.Query)) > MaxQueryLength {
		return fmt.Errorf("q exceeds the %d character limit", MaxQueryLength)
	}

	if p.Market != "" && !isSupportedMarket(p.Market) {
		return fmt.Errorf("market %q is not supported (use one of %s)",
			p.Market, strings.Join(SupportedMarkets, ", "))
	}

	if p.Offset < 0 || p.Offset > MaxOffset || p.Offset%OffsetStep != 0 {
		return fmt.Errorf("offset must be one of 0, 10, 20, 30")
	}

	if p.ExtraSnippets {
		if p.MaxSnippets != 0 && (p.MaxSnippets < MinSnippets || p.MaxSnippets > MaxSnippets) {
			return fmt.Errorf("max_snippets must be between %d and %d", MinSnippets, MaxSnippets)
		}
		if p.MinScore != nil && !(*p.MinScore >= 0 && *p.MinScore <= 1) {
			return fmt.Errorf("min_score must be between 0 and 1")
		}
	}

	if p.FullContent != "" && p.FullContent != ContentMarkdown && p.FullContent != ContentHTML {
		return fmt.Errorf("full_content must be %q or %q", ContentMarkdown, ContentHTML)
	}

	if len(p.IncludeDomains) > MaxDomains {
		return fmt.Errorf("include_domains accepts at most %d domains", MaxDomains)
	}
	if len(p.ExcludeDomains) > MaxDomains {
		return fmt.Errorf("exclude_domains accepts at most %d domains", MaxDomains)
	}
	if err := validateDomains("include_domains", p.IncludeDomains); err != nil {
		return err
	}
	if err := validateDomains("exclude_domains", p.ExcludeDomains); err != nil {
		return err
	}
	if len(p.IncludeDomains) > 0 && len(p.ExcludeDomains) > 0 {
		return fmt.Errorf("include_domains and exclude_domains are mutually exclusive")
	}

	return nil
}

func validateDomains(name string, domains []string) error {
	for _, d := range domains {
		if strings.TrimSpace(d) == "" {
			return fmt.Errorf("%s must not contain empty entries", name)
		}
	}
	return nil
}

func isSupportedMarket(market string) bool {
	for _, m := range SupportedMarkets {
		if m == market {
			return true
		}
	}
	return false
}

// Validate checks FetchParams against the documented /v1/fetch API limits.
func (p FetchParams) Validate() error {
	if len(p.URLs) < MinFetchURLs {
		return fmt.Errorf("urls requires at least %d URL", MinFetchURLs)
	}
	if len(p.URLs) > MaxFetchURLs {
		return fmt.Errorf("urls accepts at most %d URLs", MaxFetchURLs)
	}
	for _, raw := range p.URLs {
		u := strings.TrimSpace(raw)
		if u == "" {
			return fmt.Errorf("urls must not contain empty entries")
		}
		if err := validateFetchURL(u); err != nil {
			return err
		}
	}

	if p.Format != "" && p.Format != FetchFormatMarkdown && p.Format != FetchFormatText {
		return fmt.Errorf("format must be %q or %q", FetchFormatMarkdown, FetchFormatText)
	}
	if p.IncludeImages && p.Format == FetchFormatText {
		return fmt.Errorf("include_images requires format %q", FetchFormatMarkdown)
	}
	if p.MaxAge != nil && *p.MaxAge < MinMaxAge {
		return fmt.Errorf("max_age must be >= %d", MinMaxAge)
	}

	return nil
}

func validateFetchURL(raw string) error {
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("invalid URL %q: %w", raw, err)
		}
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return fmt.Errorf("URL %q must use http or https", raw)
		}
		if parsed.Host == "" {
			return fmt.Errorf("URL %q is missing a host", raw)
		}
		return nil
	}
	// Reject non-http(s) schemes like mailto:user@example.com without "://",
	// while still allowing bare host:port (e.g. localhost:8080) and IPv6 literals.
	if !strings.HasPrefix(raw, "[") {
		if idx := strings.Index(raw, ":"); idx > 0 {
			prefix := raw[:idx]
			if !strings.Contains(prefix, "/") && !strings.Contains(prefix, ".") && !startsWithPort(raw[idx+1:]) {
				return fmt.Errorf("URL %q must use http or https", raw)
			}
		}
	}
	parsed, err := url.Parse("https://" + raw)
	if err != nil || parsed.Host == "" {
		return fmt.Errorf("invalid URL %q", raw)
	}
	return nil
}

func startsWithPort(rest string) bool {
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if len(rest) == 0 || len(rest) > 5 {
		return false
	}
	port := 0
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c < '0' || c > '9' {
			return false
		}
		port = port*10 + int(c-'0')
	}
	return port >= 1 && port <= 65535
}
