# Concepts

`icm-agent-memory` is a portable memory, knowledge graph, and cleanup layer for coding agents. It stores everything in plain files inside your repository, so the same memory works across sessions, agents, operating systems, and machines.

![How icm works: init, session, remember, graph, and clean](assets/workflow.jpg)

## What you get

- **Lessons across sessions**: save what worked or failed, then read it back next session.
- **Agent portability**: Claude Code, Cursor, Codex, Gemini CLI, or any other tool reads the same files.
- **Local knowledge graph**: query code, docs, notes, and lessons, or open the interactive visualization.
- **Team sharing**: commit lesson and stage files to git so everyone sees the same context.
- **Repeatable order**: five numbered stages guide work from problem to reflection.
- **Safe cleanup**: remove generated artifacts while protecting `.git`, memory files, and dangerous paths.
- **No external runtime**: one static Go binary with no database, MCP server, or API key.

## The core pieces

### 1. Stage folders

| Folder | Stage | Purpose |
|--------|-------|---------|
| `icm/01-problem/` | Problem | Goal, constraints, starting point |
| `icm/02-planning/` | Planning | Approach, steps, trade-offs |
| `icm/03-implementation/` | Implementation | Code structure and decisions |
| `icm/04-testing/` | Testing | Test strategy and verification |
| `icm/05-reflection/` | Reflection | What worked, improvements, lessons learned |

Each folder has a `CONTEXT.md` file that defines the role at that stage. Edit these files as the project evolves. `icm init` creates them and never overwrites existing files.

### 2. Plain-file lessons

Lessons live in `graphify-out/memory/LESSONS.md`, one line each:

```text
- [2026-12-16 10:30:00] [03-implementation] Run migrations before integration tests
```

`icm remember` enforces these rules:

- Empty text is rejected.
- Newlines and carriage returns become spaces, so a lesson stays on one line.
- Exact duplicates are skipped.
- The file keeps two header lines and the latest 98 entries (100 lines total).

The file is plain Markdown. Read it with any editor, `grep`, or git tool.

### 3. Built-in graph engine

`icm graph` builds a local graph from source code, documentation, notes, and lessons:

| File | Contents |
|------|----------|
| `graphify-out/graph.json` | Nodes, edges, communities, and stats |
| `graphify-out/GRAPH_REPORT.md` | God nodes, communities, and relation summary |
| `graphify-out/graph.html` | Self-contained interactive visualization |

It supports queries, shortest paths, symbol explanations, impact lookups, clustering, reports, and exports to SVG, GraphML, Cypher, wiki, Obsidian, and JSON. Extraction and clustering are deterministic and run in the binary. See [Built-in Graph Engine](graphify.md).

### 4. Safe cleanup

`icm clean` removes only generated artifacts under the repository root: `__pycache__/`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, and empty directories.

Safety rules:

- Skips `.git` and protects `icm` and `graphify-out/memory`.
- Refuses `/`, the Windows volume root, your home directory, missing paths, and non-directories.
- Resolves symlinks before checking paths and never deletes outside the repository root.
- Skips files tracked by git when `git` is available.
- `icm auto run` adds configurable patterns, minimum file age, exclusions, and a lock on top of the same guardrails.

### 5. Automatic mode

`icm/auto.json` drives two jobs: capture lessons from explicit rules (default: `Lesson: <text>` commit trailers) and remove stale files that match narrow patterns. `icm auto run` executes both once, writes one JSON line to `graphify-out/auto/audit.log`, and uses a lock file to stop overlapping runs. See [Automatic Memory and Cleanup](auto.md).

## Memory lifecycle

```text
icm init            create stage folders, rule files, LESSONS.md, auto.json
icm session         detect agent, show rules and lessons
icm remember        save a lesson; refresh graph.json best-effort
icm graph update    rebuild graph.json, report, and graph.html
icm clean           remove stale artifacts
next session        same files load for any agent
```

## Project root resolution

- `icm init` works on the current directory.
- All other commands walk up until they find a folder named `icm/`, so they work from subfolders.
- If no `icm/` folder exists, commands use the current directory.

## Harness detection

`icm detect`, `icm session`, and `icm init --harness auto` use best-effort hints:

1. Environment variables set by known agents.
2. Parent process names, checked up to five levels.
3. Fallback: `unknown`, which uses `AGENTS.md`.

Detection never blocks work. It only chooses which rule file to show and connect.

## Graph refresh

When `ICM_SKIP_GRAPH` is not `1`, `icm remember` and `icm auto run` refresh `graphify-out/graph.json` after saving lessons. Failures are ignored. Run `icm graph update .` directly for clustering, the report, and HTML visualization.

## Rule files

`icm init` and `icm connect` maintain the files agents read automatically:

- `AGENTS.md` for any harness
- `CLAUDE.md` for Claude Code
- `GEMINI.md` for Gemini CLI
- `.cursor/rules/icm-agent-memory.mdc` for Cursor
- `HARNESSES.md` for per-harness commands
- `SKILL.md` for the skill definition and triggers

For Claude Code, `connect claude` copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`.

## Limits

- Not a hosted service; there is no server or account.
- Not a database, vector store, or MCP server.
- No telemetry, API keys, or network calls in core commands. `icm graph clone` uses `git` only when you ask.
- No edits to shell profiles or global agent config.
- Memory is per repository. Share it through git, or combine graphs locally with `icm graph global`.

## Design principles

1. **Plain files are the source of truth.** They are easy to read, diff, and version.
2. **No clobber.** Existing files and foreign hooks are preserved.
3. **Safe defaults.** Cleanup is narrow and refuses dangerous paths.
4. **One interface, many agents.** Rule files and shell commands work everywhere.
5. **Local-first graph engine.** Extraction, clustering, visualization, and exports run inside the binary.
6. **Portable binary.** Standard library only at runtime, cross-compiled for six targets.
