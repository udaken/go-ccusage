# go-ccusage

Go port of [ccusage](https://github.com/ryoppippi/ccusage) — a CLI for analysing
Claude Code token usage and costs from local JSONL logs.

## Scope

Covers the main commands plus `statusline` and a stdio MCP server:

- `daily` — daily token usage and cost
- `monthly` — monthly aggregation
- `session` — per-conversation totals
- `blocks` — 5-hour billing windows, with projection for the active block
- `statusline` — one-line status consumed by the Claude Code statusline hook
- `mcp` — MCP server (stdio transport) exposing the four report tools

Not ported: `weekly`, `--jq`, `--debug`/`--debug-samples`, config files,
statusline semaphore cache, HTTP MCP transport, non-Claude Code sources
(Codex/opencode/pi/amp).

## Build

```
go build -o ccusage ./cmd/ccusage
```

## Usage

```
ccusage daily
ccusage daily --since 20260401 --until 20260421 --json
ccusage monthly --breakdown
ccusage session --id <sessionId>
ccusage blocks --active
ccusage blocks --token-limit max
ccusage mcp                     # stdio MCP server
```

Stdin protocol for `statusline` matches the Claude Code hook format; see
`internal/cli/statusline.go` for the schema.

## Layout

```
cmd/ccusage/            main entry point
internal/types/         shared types (entries, aggregates, blocks)
internal/dateutil/      timezone-aware date formatting
internal/loader/        Claude path discovery, JSONL parsing, dedup
internal/pricing/       LiteLLM fetcher + tiered cost formula
internal/blocks/        5-hour window identification + projection
internal/aggregate/     daily/monthly/session grouping
internal/output/        table rendering
internal/cli/           cobra command tree
internal/mcp/           JSON-RPC 2.0 MCP server over stdio
```

## Credits

Based on [ryoppippi/ccusage](https://github.com/ryoppippi/ccusage) — MIT.
