# Problem

## Goal
Give coding agents durable, portable memory and a local code graph without a database, API key, or network call. The repo ships two products: the `icm` CLI in `cmd/icm/` and the VS Code extension in `editors/vscode/`.

## Constraints
- Works with any agent harness (Claude Code, Cursor, Codex, Gemini CLI, VS Code, generic)
- Plain files are the source of truth: `icm/`, `graphify-out/memory/LESSONS.md`, and `graphify-out/graph.json`
- Single static Go binary on macOS, Linux, and Windows with no runtime dependencies
- Built-in Go graph engine covers extraction, visualization, queries, and exports
- No database, API key, or network calls (optional local `icm mcp` over stdio is allowed)
- `icm init` never overwrites files and never installs git hooks

## Starting Point
Run `icm init` in the repo root, then `icm session`. Rebuild the graph with `icm graph update .`.
