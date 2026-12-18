# I built a self-contained memory system for coding agents

Coding agents forget. They start each session with no memory of what worked, what failed, or what the team decided. I built `icm-agent-memory` to fix that with plain files and a single Go binary.

## What it does

`icm` stores lessons in `graphify-out/memory/LESSONS.md`. It builds a local code graph. It cleans stale artifacts safely. It needs no database, MCP server, API key, or network.

## Why developers should use it

- Lessons survive across sessions and agents.
- Cleanup stays inside the repo and skips `.git`.
- The graph runs locally and has no runtime dependencies.
- It works with Claude Code, Cursor, Codex, Gemini CLI, and any agent that reads `AGENTS.md`.

## Quick start

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
cd your-project
icm init --harness auto
icm session
```

## Links

- Repository: https://github.com/Akashdeep-Patra/icm-agent-memory
- Release: https://github.com/Akashdeep-Patra/icm-agent-memory/releases/tag/v1.3.1