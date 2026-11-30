# AGENTS.md

Guidance for agents working in this repository.

## What this is

`staan-mcp` builds a single Go binary, `staan`, for the Staan web search and
fetch APIs. Its subcommands: `staan mcp` runs a Model Context Protocol server
that exposes the API to LLM agents as `web_search` and `web_fetch` tools (a
**stdio** server launched by an MCP client such as Claude or Crush, not a
long-running web service), `staan query` / `staan query-ai` run searches from
the command line, `staan fetch` extracts page content from URLs, and
`staan skill` prints the embedded `SKILL.md`.

## Commands

```sh
go build -o staan .                      # build the binary
go test ./...                           # unit tests
go vet ./...                            # static checks
gofmt -l .                              # list unformatted files (should be empty)
go build ./...                          # compile all packages
```

Run the MCP server manually (it reads MCP JSON-RPC over stdin):

```sh
STAAN_API_KEY=dummy go run . mcp
```

Smoke-test initialize + tool listing over stdio without a real key:

```sh
printf '%s\n%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"smoke","version":"0.0.1"}}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' \
  | STAAN_API_KEY=dummy go run . mcp
```

Smoke-test the CLI commands (flags, validation, help text) without a key:

```sh
go run . --help
go run . --version
go run . mcp -h
go run . query -h
go run . query-ai -h
go run . fetch -h
go run . skill -h
go run . query "test"   # fails with "STAAN_API_KEY is not set"
```

## Layout

```
main.go                   subcommand dispatch and usage
mcp.go                    mcp command: client construction, stdio transport
query.go                  query / query-ai commands: flags, rendering
fetch.go                  fetch command: flags, rendering
skill.go                  skill command: prints embedded skills/staan/SKILL.md
skills/staan/SKILL.md     Agent Skills guide for using the CLI
internal/config/          STAAN_* environment → client, shared by all commands
internal/staan/           Staan API client
  types.go                request/response structs, documented constants
  validate.go             SearchParams/FetchParams.Validate against API limits
  client.go               HTTP client, GET/POST dispatch, rate limiter, errors
internal/server/          MCP wiring
  server.go               MCPServer construction, instructions
  tool.go                 web_search and web_fetch schemas + handlers + arg mapping
  output.go               compact search/fetch result shapes (also used by -json)
```

## Non-obvious domain knowledge

**One endpoint, enrichment by switches.** There is no separate "for AI"
endpoint despite the docs being split into "Web Search API" and "Web Search for
AI API". Both are `GET`/`POST https://api.staan.ai/v2/search/web`. Enrichment
(parallel page fetch, chunking, reranking, filtering) is activated per request
by `extra_snippets=true` and/or `full_content`. The `mcp` command and the
`query-ai` command always enable it, so the `web_search` tool is the "for AI"
variant rather than a plain SERP; `staan query` is the plain SERP variant.

**Enrichment is always on, and that default is defined in three places.** The
client (`staan.SearchParams`) stays flexible: it omits zero-valued enrichment
fields so the API applies its own defaults. The MCP handler
(`paramsFromRequest`) instead hardcodes `ExtraSnippets: true` and fills
`max_snippets` (default 3) and `min_score` (default 0.1), and the tool schema
deliberately does **not** expose an `extra_snippets` argument. The CLI's
`searchFlags.params` in `query.go` does the same for `query-ai` (its flags
carry the same defaults). `staan query` leaves the enrichment fields zero so
the API defaults apply. Changing one without the others can desync behavior.

**GET vs POST.** GET and POST behave identically except `include_domains` /
`exclude_domains` are **POST-only** (arrays don't map to a query string).
`staan.Search` picks POST automatically via `SearchParams.UsesDomainArrays()`,
GET otherwise. If you add array-valued params, route them the same way.

**Domain filters shrink the result list.** `include_domains` /
`exclude_domains` filter the results the search returns; they don't steer the
search toward other sources. A filtered call can return fewer than a full page
of results, or none at all. The tool description tells agents this so they
don't treat a short list as an error.

**Enrichment failure is not a request failure.** When a page can't be fetched,
`extra_snippets` comes back as `[]` and `full_content` is present but with
`text: ""` and `length: 0`. Callers must check `FullContent.Length > 0` and
treat empty snippets as "no qualifying chunks", not an error.

**The tool result is not the API response.** The handlers map
`staan.SearchResponse` to `SearchOutput` and `staan.FetchResponse` to
`FetchOutput` (`output.go`): unindented JSON, dropping `search_id`, favicons,
thumbnails, display URLs, chunk scores, `request_id`, `usage`, and unused fetch
metadata (`description`, `image`). `full_content` is passed through untrimmed
(the API documents no size limit); the tool description steers agents to
`web_fetch` instead. `extra_snippets` is always emitted (`[]`, never omitted) so
an unfetchable page stays visible. Keep `staan` types as the wire format; shape
agent-facing output in `output.go`.

**Validation is duplicated on purpose.** `SearchParams.Validate` and
`FetchParams.Validate` are enforced in `staan.Search` / `staan.Fetch` (so the
client is safe standalone) and again in the handlers and in the CLI (so bad
tool arguments / flags produce a clean error rather than a network call). Keep
`validate.go` in sync with any new params.

**Shared config and output shape.** `internal/config` builds the client from
`STAAN_*` env vars for every command; `server.NewSearchOutput` and
`server.NewFetchOutput` are the compact result shapes reused by
`staan <cmd> -json` via `json.MarshalIndent`. Keep env handling in
`internal/config` and result shaping in `output.go`, not in the command files.

**Version reporting.** `staan --version` prints `main.version` (`main.go`),
which release builds inject with `-ldflags "-X main.version=$GITHUB_REF_NAME"`
(see `release.yml`). Unset it falls back to the module version from
`debug.ReadBuildInfo` (real version for `go install`, VCS pseudo-version for
local `go build`), then to `"dev"`. Keep that fallback order if you touch it.
`mcp.go` passes `versionString()` into `server.New`, so the MCP initialize
response advertises the same version — `main.version` is the single source.

**Rate limiting.** The API allows 20 req/s. The client uses
`golang.org/x/time/rate` with a 20/s limiter and burst 20 via `WithRateLimit`.
The limiter waits on `ctx`, so cancellation propagates.

**Errors.** Non-2xx responses become `*staan.APIError` (use `errors.As`); the
handler turns API errors into MCP tool errors via `NewToolResultError` instead
of returning a Go error, so the agent sees a structured failure.

## Conventions

- Add a bullet under `## [Unreleased]` in `CHANGELOG.md` for user-visible
  changes. For internal-only or release-only PRs, a maintainer can apply the
  `no-changelog` label. Follow the README's release steps to cut a version.
  Dependabot PRs get `no-changelog` automatically (`labels` in
  `dependabot.yml`), and the Changelog check also exempts `dependabot[bot]`
  directly, so dependency bumps never need a manual label.
- Inputs are validated in the client, not just the MCP schema. Tool schemas
  document constraints; `validate.go` enforces them.
- Tests use `httptest.Server` and never hit the real API. `WithBaseURL` and
  `WithRateLimit(1000, 1)` are the standard test options to avoid live calls and
  artificial rate-limit waits.
- MCP tool arguments arrive as `map[string]any`; numbers decode as `float64`, so
  tests pass `float64(20)` and friends. Read them with the strict helpers in
  `tool.go` (`stringArg`, `intArg`, `floatArg`, `stringSliceArg`, `boolArg`,
  `optionalIntArg`), not mcp-go's `Get*` accessors: those silently default on a
  type mismatch, truncate fractions, and drop non-string array items (which
  would lift a domain filter). The server also enables
  `WithInputSchemaValidation`, and optional properties use `nullable()` so
  clients sending `null` pass schema validation and take defaults.
- Optional numeric params where `0` is meaningful (`MinScore`, `MaxAge`) are
  pointers, so "unset" (API default) and "explicitly 0" stay distinct.
- CLI flags parse with the stdlib `flag` package, one `FlagSet` per command.
  Parsing stops at the first positional argument, so flags must precede the
  positional arguments; `positionalQuery` and `positionalURLs` reject later
  flags instead of folding them into the query/URLs.
- The client always sends `market`, substituting `DefaultMarket` (en-us) when
  empty; otherwise the API would fall back to its own fr-fr default.
- Request/response structs in `types.go` carry JSON tags matching the wire
  format exactly. New API fields should be added with `omitempty` where they are
  conditionally present.

## Constants to use, not hardcode

`internal/staan/types.go` centralizes the documented limits and enums
(`DefaultMarket`, `SupportedMarkets`, `MaxQueryLength`, `MaxOffset`,
`MinSnippets`/`MaxSnippets`, `ContentMarkdown`/`ContentHTML`, `MaxDomains`,
`MinFetchURLs`/`MaxFetchURLs`, `MinMaxAge`, `FetchFormatMarkdown`/`FetchFormatText`).
Reference these instead of literals.

`SupportedMarkets` mirrors the API's `market` enum and is enforced by `Validate`,
so keep it in sync with the API reference. The docs page hides half the values
behind a "show 4 more" toggle, which is easy to miss when transcribing it.