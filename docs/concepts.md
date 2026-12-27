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
- **No external runtime**: one static Go binary with no database or API key (`icm mcp` is optional and local).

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
- `icm remember` skips only an identical formatted line (same timestamp, stage, and text). Automatic capture compares lesson text only and skips any existing text regardless of timestamp or stage.
- The cap is `memory.max_lines` in `icm/auto.json` (default 100 lines total). Values `1` and `2` become `3`; values above `100` and values `0` or less become `100`. Trimming keeps the first two header lines and selects `max_lines - 2` lines starting with `- `. A deterministic local rule score chooses them: `[pinned]` adds 1000, and important phrases add 10 each. Equal scores keep newer lessons. Selected lessons stay in their original order. Use `icm remember --pin` to mark a lesson as pinned. Other lines, including the `icm init` placeholder, drop on the first trim.
- Manual saves, the guide, automatic runs, and `icm init` placeholder creation serialize lesson writes with `graphify-out/memory/LESSONS.lock`. A dead or 10-minute-old lock is reclaimed automatically.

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

`icm clean` and `icm auto run` remove artifacts selected by `cleanup.patterns` in `icm/auto.json`. If the file is missing, or `patterns` is absent or empty, the built-in defaults apply: `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, and `.DS_Store`. Patterns match file or directory names; a matching directory is removed with its contents. Empty directories are removed separately when `remove_empty_dirs` is true (the default).

Safety rules:

- Skips `.git` and protects `icm`, `graphify-out/memory`, `graphify-out/auto`, locks, and the configured audit log.
- Refuses `/`, the Windows volume root, your home directory, missing paths, and non-directories.
- Resolves symlinks before checking paths and never deletes outside the repository root.
- Skips files tracked by git. Inside a git repository, a failure to get the tracked-file list is reported and the command exits `1`.
- Both commands use the same configured patterns, minimum age, exclusions, and directory rules. When `cleanup.enabled` is false, automatic cleanup, `icm clean`, and the guide's cleanup step remove nothing. `icm auto run` adds a lock and audit record.

### 5. Automatic mode

`icm/auto.json` drives two jobs: capture lessons from explicit rules (default: `Lesson: <text>` commit trailers) and remove stale files that match configured cleanup patterns. It does not summarize lessons with a model or rewrite stage documentation files. `icm auto run` executes enabled jobs once, writes one bounded JSON line to `graphify-out/auto/audit.log`, and uses a lock file to stop overlapping automatic runs. Lesson retention uses a local rule score, not a semantic model. See [Automatic Memory and Cleanup](auto.md).

## Memory lifecycle

```text
icm init            create stage folders, rule files, LESSONS.md, auto.json
icm session         detect agent, show rules and lessons
icm remember        save a lesson (add --pin for high retention); refresh graph.json best-effort
icm graph update    rebuild graph.json, report, and graph.html
icm clean           remove artifacts selected by cleanup.patterns
next session        same files load for any agent
```

## Project root resolution

- `icm init` works on the current directory.
- All other commands walk up until they find a folder named `icm/`, so they work from subfolders.
- If no `icm/` folder exists, commands use the current directory.

## Harness detection

`icm detect`, `icm session`, and `icm init --harness auto` use best-effort hints:

1. Environment variables set by known agents, including `TERM_PROGRAM=vscode` in the VS Code terminal.
2. Parent process names, checked up to five levels.
3. Fallback: `unknown`, which uses `AGENTS.md`.

Detection never blocks work. It only chooses which rule file to show and connect.

## Graph refresh

When `ICM_SKIP_GRAPH` is not `1`, saving a lesson refreshes only `graphify-out/graph.json` (no clustering, `GRAPH_REPORT.md`, or `graph.html`).

- `icm remember` and `icm guide` treat refresh failure as best-effort: the lesson save still succeeds.
- `icm auto run` refreshes once after new lessons are saved when `memory.refresh_graph` is true. A refresh failure is recorded in the result and audit entry, and the run exits `1`.

Run `icm graph update .` directly for clustering, the report, and HTML visualization.

## Rule files

`icm init` and `icm connect` maintain the files agents read automatically:

- `AGENTS.md` for any harness
- `CLAUDE.md` for Claude Code
- `GEMINI.md` for Gemini CLI
- `.cursor/rules/icm-agent-memory.mdc` for Cursor
- `.github/copilot-instructions.md` for VS Code and GitHub Copilot
- `HARNESSES.md` for per-harness commands
- `SKILL.md` for the skill definition and triggers

For Claude Code, `connect claude --with-global` explicitly opts in to copy `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md` when `~/.claude` exists. Normal `init` and `connect claude` leave global files untouched.

## Limits

- Not a hosted service; there is no server or account.
- Not a database or vector store. `icm mcp` is an optional local stdio server, not a hosted service.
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
