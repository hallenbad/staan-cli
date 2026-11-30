# Changelog

## [Unreleased]

### Added

- `staan --version` (and `-v`) prints the binary version; release archives report the git tag, `go install` builds the module version. The MCP server advertises the same version at initialize.

## [v0.1.0] - 2026-11-30

### Added

- Run Staan searches with `staan query` and `staan query-ai`, and extract page content with `staan fetch`.
- Expose `web_search` and `web_fetch` over stdio with `staan mcp`.
- Print the embedded agent skill with `staan skill`.
