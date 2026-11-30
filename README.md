# staan-cli

Search the web and fetch page content with [Staan](https://docs.staan.ai/docs/web-search)
from the command line or through an MCP server. Both modes use the same `staan` binary:

- `staan query`, `staan query-ai`, and `staan fetch` run searches and extract
  page content from the command line.
- `staan mcp` runs an MCP (Model Context Protocol) server that exposes the API
  as `web_search` and `web_fetch` tools for LLM agents.
- `staan skill` prints an Agent Skills `SKILL.md` describing how to use the CLI.

The Staan "Web Search for AI" behavior is not a separate endpoint: it is the
same `GET`/`POST https://api.staan.ai/v2/search/web` endpoint with the
enrichment switches (`extra_snippets`, `full_content`, `max_snippets`,
`min_score`) turned on. `staan mcp` and `staan query-ai` always enable
enrichment, so every search returns reranked, semantically scored content
chunks rather than a plain SERP. `staan query` leaves enrichment off and
returns plain ranked results.

## Build

```sh
go build -o staan .
```

## Environment variables

All commands read the same configuration:

| Variable              | Required | Default                  | Description                           |
| --------------------- | -------- | ------------------------ | ------------------------------------- |
| `STAAN_API_KEY`       | yes      | —                        | Staan API key, sent as a Bearer token |
| `STAAN_API_BASE_URL`  | no       | `https://api.staan.ai`   | Override the API base URL             |
| `STAAN_TIMEOUT`       | no       | `10s`                    | HTTP timeout (Go duration); raise (e.g. `25s`) for live `fetch` calls (`fetch` has a 20s per-URL live timeout) |

## MCP server

The server speaks MCP over **stdio**, so it is normally launched by an MCP
client rather than run directly:

```sh
STAAN_API_KEY=your_key ./staan mcp
```

### Client configuration

Example MCP client configuration:

```json
{
  "mcpServers": {
    "staan": {
      "command": "/path/to/staan",
      "args": ["mcp"],
      "env": { "STAAN_API_KEY": "your_key" }
    }
  }
}
```

## Command line search

```sh
# Plain ranked results (a SERP)
staan query "golang generics tutorial"

# Enriched results: each result carries page content scored against the query
staan query-ai -market de-de "nachtzug berlin münchen"

# Add full page bodies (markdown or html), or machine-readable output
staan query-ai -full-content markdown -json "us inflation cpi latest"
```

Both commands take the query as positional text (quote it) after the flags:

| Flag                | Applies to   | Notes                                                                     |
| ------------------- | ------------ | ------------------------------------------------------------------------- |
| `-market`           | both         | Search market, e.g. `en-us` (default), `de-de`, `fr-fr`.                  |
| `-offset`           | both         | `0`, `10`, `20`, `30`.                                                    |
| `-include-domains`  | both         | Comma-separated domains or site sections, e.g. `linkedin.com/in` (max 20). Keeps only matching results, so fewer come back. Mutually exclusive with `-exclude-domains`. |
| `-exclude-domains`  | both         | Comma-separated domains or site sections (max 20). Drops matching results, so fewer come back. Mutually exclusive with `-include-domains`. |
| `-json`             | both         | Print the compact JSON also returned by the `web_search` tool.            |
| `-max-snippets`     | `query-ai`   | Scored chunks per URL (1–10). Default `3`.                                |
| `-min-score`        | `query-ai`   | Chunk relevance floor (0–1). Default `0.1`.                               |
| `-full-content`     | `query-ai`   | `markdown` or `html`. Adds full page bodies.                              |

Text output lists one result per block: title, URL, published date, snippet,
and (for `query-ai`) the scored chunks prefixed with `+`. A missing chunk list
or empty full content means the page could not be fetched or had no relevant
passage — the CLI prints a note rather than failing.

## Command line fetch

```sh
# Extract main content as markdown
staan fetch https://betterweb.qwant.com/

# Plain text, live fetch (max-age 0), compact JSON
staan fetch -format text -max-age 0 -json https://example.com/a https://example.com/b
```

| Flag               | Notes                                                                    |
| ------------------ | ------------------------------------------------------------------------ |
| `-format`          | `markdown` (default) or `text`. PDF/DOCX always return `text`.           |
| `-include-images`  | Keep main-content images in `markdown` output.                           |
| `-include-raw-html`| Also include `raw_html` on each result.                                  |
| `-max-age`         | Max cached age in seconds (`0` = always live, `-1` = cache only).        |
| `-json`            | Print the compact JSON also returned by the `web_fetch` tool.            |

## Agent Skill (`SKILL.md`)

Print the bundled `SKILL.md` to stdout to install it for AI coding agents:

```sh
mkdir -p .agents/skills/staan
staan skill > .agents/skills/staan/SKILL.md
```

## Tool: `web_search`

| Argument          | Type       | Required | Notes                                                        |
| ----------------- | ---------- | -------- | ------------------------------------------------------------ |
| `q`               | string     | yes      | Max 400 chars. Supports `site:` / `-site:` operators.        |
| `market`          | string     | no       | Search market (language/region of results), e.g. `en-us` (default), `fr-fr`, `de-de`, `en-gb`. |
| `offset`          | integer    | no       | `0`, `10`, `20`, `30`.                                       |
| `max_snippets`    | integer    | no       | Scored chunks per URL (1–10). Default `3`.                   |
| `min_score`       | number     | no       | Chunk relevance floor (0–1). Default `0.1`.                  |
| `full_content`    | string     | no       | `markdown` or `html`. Adds full page bodies; only when a page's content is truly needed and can't be fetched otherwise. |
| `include_domains` | string[]   | no       | Max 20 domains or site sections (e.g. `linkedin.com/in`). Keeps only matching results, so fewer come back. Mutually exclusive with `exclude_domains`. |
| `exclude_domains` | string[]   | no       | Max 20 domains or site sections. Drops matching results, so fewer come back. Mutually exclusive with `include_domains`. |

Enrichment (`extra_snippets`) is always on, so the tool does not expose it as an
argument.

The response is a compact JSON view of the Staan response, trimmed to what an
agent can use to answer and cite:

```json
{
  "altered_query": "only present when the API rewrote the query",
  "results": [
    {
      "title": "…",
      "url": "…",
      "snippet": "…",
      "published_date": "…",
      "extra_snippets": ["scored chunk", "…"],
      "full_content": "only when requested"
    }
  ]
}
```

Chunk scores, `search_id`, favicons, thumbnails, and display URLs are dropped.
An empty `extra_snippets` or `full_content` means the page could not be fetched
or had no relevant passage. `full_content` is passed through untrimmed.
Enrichment adds latency: budget ~8–10s per call.

## Tool: `web_fetch`

| Argument           | Type       | Required | Notes                                                        |
| ------------------ | ---------- | -------- | ------------------------------------------------------------ |
| `urls`             | string[]   | yes      | 1 to 10 URLs (`http`/`https`, bare hosts get `https://`).    |
| `format`           | string     | no       | `markdown` (default) or `text`.                              |
| `include_images`   | boolean    | no       | Keep images in `markdown` output (default `false`).          |
| `include_raw_html` | boolean    | no       | Also return `raw_html` (default `false`).                    |
| `max_age`          | integer    | no       | Max cached age in seconds (`0` = live, `-1` = cache only).   |

The response is a compact JSON view of the Staan Fetch response (`request_id`,
`usage`, `metadata.description`, and `metadata.image` are dropped; remaining
metadata fields are flattened onto each result):

```json
{
  "results": [
    {
      "url": "…",
      "final_url": "…",
      "title": "…",
      "content": "extracted markdown/text, or null when extraction failed with include_raw_html",
      "content_error": "extraction_failed or too_short (when content is null)",
      "content_format": "markdown or text",
      "file_type": "html, pdf, or docx",
      "raw_html": "only when include_raw_html=true",
      "published_at": "…",
      "language": "…",
      "site_name": "…",
      "source": "cache or live",
      "fetched_at": "…"
    }
  ],
  "errors": [
    {
      "url": "…",
      "status": "timeout | blocked | not_found | unsupported | error",
      "message": "…",
      "http_status": 404
    }
  ]
}
```

The Fetch API is in beta and requires Fetch scope enabled on `STAAN_API_KEY`
(otherwise returns `403 SCOPE_NOT_GRANTED`). Live fetches can take up to 20s per
URL; raise `STAAN_TIMEOUT` (e.g. `25s`) if live fetches time out locally.

## Development

```sh
go test ./...     # unit tests (client + tool mapping + CLI)
go vet ./...
gofmt -l .        # should print nothing
```

### Changelog and CI

Add a user-facing bullet under `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md)
for changes to CLI or MCP behavior. For changes users won't notice, ask a
maintainer to apply the `no-changelog` label. CI checks formatting, runs `go vet`
and tests, and compiles the CLI on PRs and pushes to `main`.

In GitHub's branch protection settings for `main`, require pull requests and
mark **Go checks** and **Changelog** as required status checks after they first
run. Create the `no-changelog` label if it doesn't exist yet.

### Releases

1. In a release PR, move the unreleased bullets under a new heading such as
   `## [v0.1.0] - YYYY-MM-DD`, keeping `## [Unreleased]` at the top. Use
   `no-changelog` for the release-only PR.
2. After merging, tag the merged commit on `main` and push the tag:

   ```sh
   git switch main
   git pull --ff-only
   git tag -a v0.1.0 -m 'Release v0.1.0'
   git push origin v0.1.0
   ```

The release workflow accepts stable `vMAJOR.MINOR.PATCH` tags on `main`. It
runs the Go checks and publishes a GitHub Release with notes from the tagged
changelog, archives for Linux, macOS, and Windows (amd64 and arm64), and a
`SHA256SUMS` file. After publishing, it dispatches the `Bump formulae`
workflow in [hallenbad/homebrew-tap](https://github.com/hallenbad/homebrew-tap)
so the `staan` formula picks up the new version. This needs the repository
secret `HOMEBREW_TAP_TOKEN`: a fine-grained personal access token with
**Actions: read and write** on `hallenbad/homebrew-tap` (the token only
triggers the workflow; the bump runs with the tap's own `GITHUB_TOKEN`).

## Layout

```
main.go             entrypoint: subcommand dispatch and usage
mcp.go              mcp command: env config + stdio transport
query.go            query / query-ai commands: flags, output rendering
fetch.go            fetch command: flags, output rendering
skill.go            skill command: prints embedded skills/staan/SKILL.md
skills/staan/       Agent Skills SKILL.md describing CLI usage
internal/config/    STAAN_* environment → API client, shared by all commands
internal/staan/     Staan API client, request/response types, validation
internal/server/    MCP server wiring, web_search & web_fetch tools, compact output
```
