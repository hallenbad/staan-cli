// Package config builds a Staan API client from STAAN_* environment
// variables. It is shared by the staan MCP server and CLI commands so all
// subcommands read the same configuration the same way.
package config

import (
	"fmt"
	"os"
	"time"

	"github.com/ralphkuehnert/staan-cli/internal/staan"
)

// NewClient returns a client configured from the environment:
//
//	STAAN_API_KEY      required; sent as a Bearer token
//	STAAN_API_BASE_URL optional; overrides the API base URL
//	STAAN_TIMEOUT      optional HTTP timeout, e.g. "10s" (default 10s)
func NewClient() (*staan.Client, error) {
	apiKey := os.Getenv("STAAN_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("STAAN_API_KEY is not set")
	}

	opts := []staan.Option{}
	if baseURL := os.Getenv("STAAN_API_BASE_URL"); baseURL != "" {
		opts = append(opts, staan.WithBaseURL(baseURL))
	}
	if timeout := os.Getenv("STAAN_TIMEOUT"); timeout != "" {
		d, err := time.ParseDuration(timeout)
		if err != nil {
			return nil, fmt.Errorf("invalid STAAN_TIMEOUT: %w", err)
		}
		if d <= 0 {
			return nil, fmt.Errorf("invalid STAAN_TIMEOUT: must be positive")
		}
		opts = append(opts, staan.WithTimeout(d))
	}

	return staan.NewClient(apiKey, opts...), nil
}
