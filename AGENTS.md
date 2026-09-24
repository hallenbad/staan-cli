# AGENTS.md

Guidance for agents working in this repository.

## What this is

`staan-mcp` is a Go MCP (Model Context Protocol) server that exposes the Staan
web search API to LLM agents as a single `web_search` tool. It is not a library
and not a long-running web service: it is a **stdio** MCP server launched by an
MCP client (Claude, Crush, etc.).

## Commands

```sh
go build -o staan-mcp .   # build the binary
go test ./...                           # unit tests
go vet ./...                            # static checks
gofmt -l .                              # list unformatted files (should be empty)
go build ./...                          # compile all packages
```

Run the server manually (it reads MCP JSON-RPC over stdin):

```sh
STAAN_API_KEY=dummy go run .
```

Smoke-test initialize + tool listing over stdio without a real key:

```sh
printf '%s\n%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke","version":"0.0.1"}}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' \
  | STAAN_API_KEY=dummy go run .
```

## Layout

```
main.go                   env parsing, client construction, stdio transport
internal/staan/           Staan API client
  types.go                request/response structs, documented constants
  validate.go             SearchParams.Validate against API limits
  client.go               HTTP client, GET/POST dispatch, rate limiter, errors
internal/server/          MCP wiring
  server.go               MCPServer construction, instructions
  tool.go                 web_search tool schema + handler + arg mapping
```

## Non-obvious domain knowledge

**One endpoint, enrichment by switches.** There is no separate "for AI"
endpoint despite the docs being split into "Web Search API" and "Web Search for
AI API". Both are `GET`/`POST https://api.staan.ai/v2/search/web`. Enrichment
(parallel page fetch, chunking, reranking, filtering) is activated per request
by `extra_snippets=true` and/or `full_content`. The server always enables it, so
the single `web_search` tool is the "for AI" variant rather than a plain SERP.

**Enrichment is always on, and that default is defined in two places.** The
client (`staan.SearchParams`) stays flexible: it omits zero-valued enrichment
fields so the API applies its own defaults. The MCP handler
(`paramsFromRequest`) instead hardcodes `ExtraSnippets: true` and fills
`max_snippets` (default 3) and `min_score` (default 0.1), and the tool schema
deliberately does **not** expose an `extra_snippets` argument. Changing one
without the other can desync behavior.

**GET vs POST.** GET and POST behave identically except `include_domains` /
`exclude_domains` are **POST-only** (arrays don't map to a query string).
`staan.Search` picks POST automatically via `SearchParams.UsesDomainArrays()`,
GET otherwise. If you add array-valued params, route them the same way.

**Enrichment failure is not a request failure.** When a page can't be fetched,
`extra_snippets` comes back as `[]` and `full_content` is present but with
`text: ""` and `length: 0`. Callers must check `FullContent.Length > 0` and
treat empty snippets as "no qualifying chunks", not an error.

**Validation is duplicated on purpose.** `SearchParams.Validate` is enforced in
`staan.Search` (so the client is safe standalone) and again in the handler (so
bad tool arguments produce a clean MCP tool error rather than a network call).
Keep `validate.go` in sync with any new params.

**Rate limiting.** The API allows 20 req/s. The client uses
`golang.org/x/time/rate` with a 20/s limiter and burst 20 via `WithRateLimit`.
The limiter waits on `ctx`, so cancellation propagates.

**Errors.** Non-2xx responses become `*staan.APIError` (use `errors.As`); the
handler turns API errors into MCP tool errors via `NewToolResultError` instead
of returning a Go error, so the agent sees a structured failure.

## Conventions

- Inputs are validated in the client, not just the MCP schema. Tool schemas
  document constraints; `validate.go` enforces them.
- Tests use `httptest.Server` and never hit the real API. `WithBaseURL` and
  `WithRateLimit(1000, 1)` are the standard test options to avoid live calls and
  artificial rate-limit waits.
- MCP tool arguments arrive as `map[string]any`; numbers decode as `float64`, so
  tests pass `float64(20)` and friends.
- Request/response structs in `types.go` carry JSON tags matching the wire
  format exactly. New API fields should be added with `omitempty` where they are
  conditionally present.

## Constants to use, not hardcode

`internal/staan/types.go` centralizes the documented limits and enums
(`DefaultMarket`, `SupportedMarkets`, `MaxQueryLength`, `MaxOffset`,
`MinSnippets`/`MaxSnippets`, `ContentMarkdown`/`ContentHTML`, `MaxDomains`).
Reference these instead of literals.

`SupportedMarkets` mirrors the API's `market` enum and is enforced by `Validate`,
so keep it in sync with the API reference. The docs page hides half the values
behind a "show 4 more" toggle, which is easy to miss when transcribing it.