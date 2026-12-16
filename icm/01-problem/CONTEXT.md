# Problem

## Goal
Describe the problem this project solves and what success looks like.

## Constraints
- Works with any agent harness (Claude Code, Cursor, Codex, Gemini CLI, others)
- Plain files are the source of truth: `icm/` and `graphify-out/memory/LESSONS.md`
- Binary path works on macOS, Linux, Windows without Python or bash
- Optional Graphify integration; local fallback always works
- No database, MCP server, API key, or network calls

## Starting Point
Run `icm init` in the repo root, then `icm session` to load rules and saved lessons.
In a clone without the binary, run `./install.sh` and `./icm-memory.sh session`.
