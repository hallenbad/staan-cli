# staan-mcp

An MCP (Model Context Protocol) server that exposes the [Staan web search API](https://docs.staan.ai/docs/web-search)
to LLM agents as a single `web_search` tool.

The Staan "Web Search for AI" behavior is not a separate endpoint: it is the
same `GET`/`POST https://api.staan.ai/v2/search/web` endpoint with the
enrichment switches (`extra_snippets`, `full_content`, `max_snippets`,
`min_score`) turned on. This server always enables enrichment, so every
`web_search` call returns reranked, semantically scored content chunks rather
than a plain SERP. The remaining parameters tune the chunks or add the full
page body.

## Build

```sh
go build -o staan-mcp .
```

## Run

The server speaks MCP over **stdio**, so it is normally launched by an MCP
client rather than run directly. Provide the API key via `STAAN_API_KEY`:

```sh
STAAN_API_KEY=your_key ./staan-mcp
```

### Environment variables

| Variable              | Required | Default                  | Description                          |
| --------------------- | -------- | ------------------------ | ------------------------------------ |
| `STAAN_API_KEY`       | yes      | —                        | Staan API key, sent as a Bearer token |
| `STAAN_API_BASE_URL`  | no       | `https://api.staan.ai`   | Override the API base URL            |
| `STAAN_TIMEOUT`       | no       | `10s`                    | HTTP timeout (Go duration)           |

### Client configuration

Example MCP client configuration:

```json
{
  "mcpServers": {
    "staan": {
      "command": "/path/to/staan-mcp",
      "env": { "STAAN_API_KEY": "your_key" }
    }
  }
}
```

## Tool: `web_search`

| Argument          | Type       | Required | Notes                                                        |
| ----------------- | ---------- | -------- | ------------------------------------------------------------ |
| `q`               | string     | yes      | Max 400 chars. Supports `site:` / `-site:` operators.        |
| `market`          | string     | no       | Search market (language/region of results), e.g. `en-us` (default), `fr-fr`, `de-de`, `en-gb`. |
| `offset`          | number     | no       | `0`, `10`, `20`, `30`.                                       |
| `max_snippets`    | number     | no       | Scored chunks per URL (1–10). Default `3`.                   |
| `min_score`       | number     | no       | Chunk relevance floor (0–1). Default `0.1`.                  |
| `full_content`    | string     | no       | `markdown` or `html`. Adds full page bodies; only when a page's content is truly needed and can't be fetched otherwise. |
| `include_domains` | string[]   | no       | Max 10. Mutually exclusive with `exclude_domains`.           |
| `exclude_domains` | string[]   | no       | Max 10. Mutually exclusive with `include_domains`.           |

Enrichment (`extra_snippets`) is always on, so the tool does not expose it as an
argument.

The response is the raw Staan JSON (`search_id`, `query`, `web.results[]`),
including the enrichment fields `extra_snippets[]`, `full_content`, and
`published_date`. Enrichment adds latency: budget ~8–10s per call.

## Development

```sh
go test ./...     # unit tests (client + tool mapping)
go vet ./...
gofmt -l .        # should print nothing
```

## Layout

```
main.go             main entrypoint: env config + stdio transport
internal/staan/     Staan API client, request/response types, validation
internal/server/    MCP server wiring and the web_search tool
```