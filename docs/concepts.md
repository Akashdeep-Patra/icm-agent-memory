# Concepts

`icm-agent-memory` is a portable memory, knowledge graph, and cleanup layer for coding agents. It stores everything in plain files inside your repository, so the same memory works across sessions, agents, operating systems, and machines.

![How icm works: init, session, remember, graph, and clean](assets/workflow.jpg)

## What the system allows you to do

- **Carry lessons across sessions.** Save what worked or failed, then read it back at the start of the next session.
- **Switch agents without losing context.** Claude Code, Cursor, Codex, Gemini CLI, or any other tool reads the same `icm/` files and `LESSONS.md`.
- **Explore a local knowledge graph.** Build a graph of code, docs, notes, and lessons, then query it or open the interactive HTML view.
- **Share memory with a team.** Commit the lesson file and stage files to git so every developer and every agent sees the same context.
- **Keep work in a repeatable order.** Five numbered stages guide the agent from problem to reflection.
- **Remove stale artifacts safely.** Clean only generated files while refusing dangerous paths and skipping `.git`.
- **Run on any OS.** The static Go binary includes the graph engine and needs no database, MCP server, or API key.
- **Use it in automation.** CI jobs and headless agents can initialize, recall, save, graph, and clean with simple commands.

## The four pillars

### 1. ICM stage folders

Five numbered folders carry the workflow in order:

| Folder | Stage | Purpose |
|--------|-------|---------|
| `icm/01-problem/` | Problem | Goal, constraints, starting point |
| `icm/02-planning/` | Planning | Approach, steps, trade-offs |
| `icm/03-implementation/` | Implementation | Code structure and decisions |
| `icm/04-testing/` | Testing | Test strategy and verification |
| `icm/05-reflection/` | Reflection | What worked, improvements, lessons learned |

Each folder has a `CONTEXT.md` file that describes the role at that stage. Edit these files for your project. `icm init` creates them, but never overwrites files that already exist.

### 2. Plain-file lessons

Lessons live in:

```text
graphify-out/memory/LESSONS.md
```

Each lesson is one line:

```text
- [2026-12-16 10:30:00] [03-implementation] Run migrations before integration tests
```

Rules enforced by `icm remember`:

- Empty lesson text is rejected.
- Newlines and carriage returns in the text or stage are replaced with spaces, so a lesson cannot inject extra lines.
- Exact duplicate entries are not added twice.
- The file keeps its two header lines and is capped at 100 lines (2 header lines + the latest 98 entries).

The file is readable with any editor, `grep`, or git tool. No database is needed.

### 3. Built-in graph engine

`icm graph` builds a local knowledge graph from source code, documentation, notes, and lessons:

- `graphify-out/graph.json` - nodes, edges, communities, and stats
- `graphify-out/GRAPH_REPORT.md` - god nodes, communities, and relation summary
- `graphify-out/graph.html` - self-contained interactive visualization

It supports queries, shortest paths, symbol explanations, affected-symbol lookups, clustering, reports, and exports to SVG, GraphML, Cypher, wiki, Obsidian, and JSON. Extraction and clustering are deterministic and run in the Go binary. See [Built-in Graph Engine](graphify.md).

### 4. Safe cleanup

`icm clean` removes only generated artifacts under the repository root:

- `__pycache__/` directories
- `*.pyc`, `*.pyo`, `*.bak`
- `.DS_Store`
- Empty directories, deepest first

Safety rules:

- It skips every `.git` directory and protects `icm` and `graphify-out/memory`.
- It refuses `/` (or the Windows volume root), your home directory, missing paths, and non-directories.
- It resolves symlinks before checking the path.
- It never deletes files outside the repository root.
- It skips tracked files when `git` is available.
- `icm auto run` adds configurable patterns, minimum file age, and exclusions on top of the same guardrails.

### 5. Automatic mode

`icm/auto.json` with safe defaults drives two automatic jobs:

- **Automatic memory**: read lines matching explicit rules (default: `Lesson: <text>` commit trailers) from the commit message, map each to a stage, reject empty and duplicate lessons, and apply the 100-line cap.
- **Automatic cleanup**: remove stale files that match the narrow patterns, are older than the minimum age, are not excluded, and are not tracked or protected.

`icm auto run` executes both jobs once. A lock file stops overlapping runs, writes are atomic, and each run appends one JSON line to `graphify-out/auto/audit.log`. `icm auto status` shows the state; `icm auto enable` and `icm auto disable` toggle it. `icm init` creates the config and installs managed hooks when `.git` exists. See [Automatic Memory and Cleanup](auto.md).

## Memory lifecycle

```text
icm init
   │  creates stage folders, rule files, LESSONS.md
   ▼
icm session / icm recall
   │  detect harness, show rules and saved lessons
   ▼
work through ICM stages
   │  read icm/0*/CONTEXT.md as needed
   ▼
icm graph update .
   │  extract code, docs, notes, and lessons into graph.json
   ▼
icm remember "lesson" <stage>
   │  append lesson; best-effort refresh of graph.json
   ▼
icm clean
   │  remove stale artifacts
   ▼
next session or another agent starts from the same files
```

## Project root resolution

- `icm init` works on the current directory.
- All other commands walk up from the current directory until they find a folder named `icm/`. This makes commands work from subfolders.
- If no `icm/` folder is found, commands use the current directory.

## Harness detection

`icm detect` and `icm session` use best-effort hints:

1. Environment variables set by known agents (Claude Code, Cursor, Codex, Gemini CLI).
2. Parent process names, checked up to five levels.
3. Fallback: `unknown`, which uses `AGENTS.md` and the same commands.

Detection never blocks work. It only chooses which rule file to show and connect.

## Automatic graph refresh

When `ICM_SKIP_GRAPH` is not `1`, `icm remember` and `icm auto run` refresh `graphify-out/graph.json` from the repo after saving lessons. Failures are ignored. Run `icm graph update .` directly for clustering, the report, and HTML visualization.

## Rule files

`icm init` and `icm connect` maintain rule files that agents read automatically:

- `AGENTS.md` - universal rules for any harness
- `CLAUDE.md` - Claude Code
- `GEMINI.md` - Gemini CLI
- `.cursor/rules/icm-agent-memory.mdc` - Cursor
- `HARNESSES.md` - per-harness guide shipped inside the repo
- `SKILL.md` - skill definition and trigger points

For Claude Code, `connect claude` copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`.

## What this project is not

- It is not a hosted memory service and has no server.
- It is not a database or vector store.
- It is not an MCP server.
- It does not send telemetry or need API keys.
- Core commands make no network calls. `icm graph clone` runs `git` only when you explicitly ask it to clone a repository.
- It does not edit shell profiles or global agent configuration.
- Memory is per repository. Share it through git or copy the files; use `icm graph global` to build a local combined graph across repositories.

Those limits keep it portable, private, and easy to inspect.

## Design principles

1. **Plain files are the source of truth.** You can read, diff, and version them.
2. **No clobber.** Existing files and foreign hooks are preserved.
3. **Safe defaults.** Cleanup is narrow and refuses dangerous roots.
4. **One interface, many agents.** Rule files and shell commands work everywhere.
5. **Local-first graph engine.** Extraction, clustering, visualization, and exports run inside the binary with no external service.
6. **Portable binary.** Pure Go standard library at runtime, cross-compiled for six targets.
