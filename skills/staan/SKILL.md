---
name: staan
description: Search the web and extract clean Markdown or plain text from URLs using the staan CLI. Use whenever you need up-to-date information from the web, want to search with domain or regional filters, retrieve semantically scored page chunks for RAG/research, or extract readable content from web pages, PDFs, or DOCX files via `staan query`, `staan query-ai`, or `staan fetch` — especially when preferring Staan over built-in web tools or `curl`.
allowed-tools: Bash(staan:*)
---

# staan CLI

`staan` is a command-line client for the Staan European web search and content-extraction APIs. Use it for live web search (`query`, `query-ai`) and extracting main content from known URLs (`fetch`).

Requires `STAAN_API_KEY` in the environment. Optional overrides: `STAAN_API_BASE_URL` and `STAAN_TIMEOUT` (default `10s`; raise e.g. to `25s` for live `fetch` calls, as Staan's live fetch limit is `20s` per URL).

## Choosing the right command

| Need | Command | Output |
| --- | --- | --- |
| Quick ranked links + SERP snippets | `staan query` | Fast ranked list (10 results/page) |
| Research, Q&A, or RAG chunks scored against query | `staan query-ai` | Ranked results + reranked page excerpts (`extra_snippets`) |
| Read known URLs, PDFs, or DOCX files | `staan fetch` | Main page body as Markdown or plain text (1–10 URLs/call) |

**Default workflow:** run `staan query-ai -json "<keywords>"` for a question, then pass specific URLs of interest to `staan fetch -json <url>...` instead of requesting `-full-content` on every search result.

## Searching (`query` and `query-ai`)

Flags **must appear before** the positional query string (Go's `flag` package stops at the first non-flag argument, and trailing `-flags` are rejected).

```sh
# Enriched search (recommended for agents): returns scored page chunks
staan query-ai -json "golang 1.27 release notes"

# Regional / localized search
staan query-ai -market de-de -json "nachtzug berlin muenchen"

# Domain-filtered search (keep or drop up to 20 domains or site sections)
staan query-ai -include-domains "go.dev,pkg.go.dev" -json "sync.OnceFunc"
staan query-ai -include-domains "linkedin.com/in" -json "data engineer paris"
staan query-ai -exclude-domains "pinterest.com,quora.com" -json "sourdough starter"

# Plain SERP without page fetching (faster)
staan query -json "qwant privacy architecture"

# Paginate (valid offsets: 0, 10, 20, 30)
staan query-ai -offset 10 -json "vector database benchmarks"
```

### Search flags

| Flag | Commands | Default | Notes |
| --- | --- | --- | --- |
| `-market` | both | `en-us` | Region/language: `fr-fr`, `de-de`, `en-us`, `en-gb`, `en-fr`, `en-ca`, `en-au`, `en-in`, `en-ie`, `en-nz`, `en-za`, `en-sg` |
| `-offset` | both | `0` | Page offset: `0`, `10`, `20`, or `30` (10 results per page) |
| `-include-domains` | both | — | Comma-separated domain/site-section allowlist, lowercase without `www.` or scheme (max 20; mutually exclusive with `-exclude-domains`) |
| `-exclude-domains` | both | — | Comma-separated domain/site-section blocklist (max 20; mutually exclusive with `-include-domains`) |
| `-json` | both | `false` | Compact JSON matching the `web_search` MCP tool schema |
| `-max-snippets` | `query-ai` | `3` | Scored chunks per URL (`1`–`10`) |
| `-min-score` | `query-ai` | `0.1` | Relevance floor (`0`–`1`) |
| `-full-content` | `query-ai` | — | `markdown` or `html` full body on every result (adds latency and output size; prefer `staan fetch` on selected URLs) |

## Fetching URLs (`fetch`)

Extract the main content of 1 to 10 URLs (`http`/`https`, or bare hosts which default to `https://`), including HTML pages, PDFs, and DOCX files.

```sh
# Fetch one or more URLs as clean Markdown
staan fetch -json https://betterweb.qwant.com/ https://docs.staan.ai/introduction

# Force a live fetch (bypass cache) and return plain text
staan fetch -format text -max-age 0 -json https://example.com/report.pdf

# Serve from Staan's cache only (errors with not_found if uncached)
staan fetch -max-age -1 -json https://example.com/article
```

### Fetch flags

| Flag | Default | Notes |
| --- | --- | --- |
| `-format` | `markdown` | `markdown` or `text`. PDF, DOCX, and text-only index entries always return `text` (check `content_format` in JSON). |
| `-include-images` | `false` | Keep main-content images as `![alt](url)`. Requires `-format markdown`. |
| `-include-raw-html` | `false` | Also include `raw_html` on each result (large output; not available for PDF/DOCX). |
| `-max-age` | unset | Max cache age in seconds. Unset = accept any cache + live-fetch misses; `0` = always live; `-1` = cache only. |
| `-json` | `false` | Compact JSON matching the `web_fetch` MCP tool schema |

## Gotchas & best practices

- **Put all flags before positional arguments.** `staan query "foo" -json` fails intentionally; write `staan query -json "foo"`.
- **Use `-json` when parsing or feeding results to an LLM.** It drops unused display fields (`favicon_url`, `thumbnail`, `display_url`, chunk scores) and normalizes errors.
- **Short keyword queries beat full sentences.** Write `"rust async trait send"` instead of `"how do I make an async trait in rust return a Send future"`. You can also use `site:` / `-site:` operators inside `q`.
- **Domain filters narrow the result set; they do not steer the search.** A tight `-include-domains` filter can legitimately return fewer than 10 results or an empty list.
- **Empty enrichment is not an error.** In `query-ai`, `"extra_snippets": []` (or empty `full_content`) means the target page could not be fetched or no chunk met `-min-score`.
- **Per-URL fetch failures do not fail the batch.** `staan fetch` exits `0` and lists failed URLs in `errors` (`timeout`, `blocked`, `not_found`, `unsupported`, `error`). JavaScript-only SPAs and login-walled sites return `errors[].status = "unsupported"`, or `results[].content = null` with `content_error` (`"too_short"` / `"extraction_failed"`) when `-include-raw-html` is set.
- **Default market difference:** the Staan API itself defaults to `fr-fr`, whereas `staan` always sends `en-us` unless you pass `-market`.
- **Rate limits & keys:** search accepts 20 req/s; `fetch` is beta and requires Fetch scope enabled on `STAAN_API_KEY` (otherwise returns `403 SCOPE_NOT_GRANTED`).
