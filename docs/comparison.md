# Comparison

Many open-source projects give coding agents memory or code graphs. This repo takes a deliberately small path: plain files in your repository plus a static Go binary with a built-in graph engine.

## Side-by-side

Project details change over time. Check each project's documentation before choosing.

| Project | Approach | Storage | MCP required | Setup |
|---------|----------|---------|--------------|-------|
| **icm-agent-memory** (this repo) | ICM stage folders + plain lesson file + built-in Go graph + safe cleanup | Plain files + `graph.json` | No | Release binary + `icm init` |
| [rtk-ai/icm](https://github.com/rtk-ai/icm) | Infinite Context Memory, MCP tools, graph memoirs | SQLite | Yes | Binary + MCP config |
| [mironmax/kg-memory](https://github.com/mironmax/kg-memory) | Knowledge graph memory for Claude Code / Codex | Graph files | Plugin | Install script |
| [ClickHouse/loom](https://github.com/ClickHouse/loom) | Shared team memory linked to code index | ClickHouse | Yes | Self-hosted server |
| [topoteretes/cognee](https://github.com/topoteretes/cognee) | AI memory platform with knowledge graph engine | Vector + graph DB | Yes | Managed package + service |
| [harshsinghmp/musememory](https://github.com/harshsinghmp/musememory) | Local-first memory with graph integration | SQLite + files | Optional | Installer |
| [luchasarie/agent-cleanup](https://github.com/luchasarie/agent-cleanup) | Cleanup skill for worktrees, caches, logs | N/A | No | Skill install |
| [s4msky/broom](https://github.com/s4msky/broom) | Safe disk cleanup skill; moves files to Trash | N/A | No | Skill install |
| [Ar9av/wtclean](https://github.com/Ar9av/wtclean) | Removes stale git worktrees from agents | N/A | No | CLI |

## What makes this repo different

1. **Plain files, no database.** Lessons live in `graphify-out/memory/LESSONS.md`. You can read, grep, diff, and commit them with any tool.
2. **Graph engine included.** `icm graph` builds, clusters, queries, visualizes, and exports a local knowledge graph without an external tool or service.
3. **Two problems, one tool.** Memory persistence, code/doc exploration, and stale-artifact cleanup ship together.
4. **Truly cross-platform binary.** One static Go binary for macOS, Linux, and Windows on `amd64` and `arm64`, with embedded templates and graph engine.
5. **Agent-neutral.** Claude Code, Cursor, Codex, Gemini CLI, and any shell-capable agent share the same files and commands.

## When to choose a different approach

Choose a database or MCP-backed tool if you need:

- Semantic search over a very large memory store
- Multi-user hosted access controls and audit logs
- Automatic extraction from every conversation without agent instructions
- Cross-repository hosted memory out of the box

`icm-agent-memory` is per-repository memory with a local multi-repository graph option. Share it with git or copy files. It favors simplicity, portability, privacy, and easy inspection over database features.
