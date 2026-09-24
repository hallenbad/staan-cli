package staan

import (
	"fmt"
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
		if p.MinScore < 0 || p.MinScore > 1 {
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
	if len(p.IncludeDomains) > 0 && len(p.ExcludeDomains) > 0 {
		return fmt.Errorf("include_domains and exclude_domains are mutually exclusive")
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
