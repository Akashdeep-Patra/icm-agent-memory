# icm-guide

Agent skill for plain-file memory, stage context, built-in knowledge graph, and safe cleanup. Works with any coding agent that can read files or run commands.

## What it does

- Reads numbered ICM folders (`01-problem` through `05-reflection`)
- Reads `CONTEXT.md` in each folder for role and context
- Saves lessons to `graphify-out/memory/LESSONS.md` after each stage
- Recalls earlier lessons at session start
- Builds a local knowledge graph from code, docs, notes, and lessons with `icm graph update`
- Explores the graph with query, path, explain, affected, god-nodes, and interactive HTML visualization
- Exports the graph to HTML, SVG, GraphML, Cypher, wiki, and Obsidian formats
- Removes stale artifacts (`__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, empty directories) safely
- Provides a `/icm-guide` slash command in harnesses that support skills

## Compatible agents

| Harness | Rule file it reads | Also available |
|---------|--------------------|----------------|
| Claude Code | `CLAUDE.md` | Skill copied to `~/.claude/skills/icm-guide/SKILL.md` by `icm connect claude` |
| Cursor | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | Commands in terminal |
| Codex | `AGENTS.md` | Commands in terminal |
| Gemini CLI | `GEMINI.md` | Commands in terminal |
| Any other harness | `AGENTS.md` | Commands or pasted instructions |

No MCP server, database, API key, or network access is needed.

## Commands

Use the self-contained `icm` Go binary.

```bash
icm init --harness auto                         # set up a repo
icm session                                     # detect harness, show rules and lessons
icm detect                                      # print detected harness
icm connect [harness]                           # connect to claude, cursor, codex, gemini, agents, or auto
icm recall                                      # load earlier lessons
icm guide                                       # full ICM workflow
icm remember "lesson text" 05-reflection        # save a lesson
icm clean                                       # stale artifact cleanup
icm status                                      # show setup state
icm doctor                                      # check guardrails
icm graph update .                              # build graph.json, GRAPH_REPORT.md, graph.html
icm graph query "question"                      # traverse the graph
icm graph path <from> <to>                      # shortest path between symbols
icm graph explain <symbol>                      # inspect one symbol
icm graph affected <symbol>                     # find dependents
icm graph export html                           # interactive graph view
icm hook install                                # optional git post-commit cleanup
icm hook uninstall                              # remove the managed hook
```

The binary has no runtime dependencies and works on macOS, Linux, and Windows. Install it from GitHub Releases, with `go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest`, or with `make build` from a clone.

## Guardrails

- **Plain files only**: `graphify-out/memory/LESSONS.md` and `icm/*/CONTEXT.md` are the source of truth. The graph is written to `graphify-out/graph.json`.
- **Safe cleanup**: `clean` removes only generated artifacts and empty directories inside the repo. It skips `.git` and refuses `/`, the home directory, missing paths, and non-directories.
- **No clobber**: `init`/`connect` never overwrite existing files; `hook install` refuses to overwrite a post-commit hook not managed by this repo.
- **No global edits**: binary never edits shell profiles or global agent config. Only `connect claude` copies `SKILL.md` into `~/.claude/skills/icm-guide/`.
- **No network or keys**: the graph engine is built into the binary and runs locally.
- **No false claims**: a lesson is saved, cleanup ran, or a graph was built only when the command exits 0.

## Usage

```bash
/icm-guide              # if your harness has slash commands and the skill is installed
icm guide               # works with any harness
```

The agent will:

1. Read ICM folders in order
2. Read `CONTEXT.md` for the current step
3. Refresh and query the built-in graph when useful
4. Save learnings after each stage with `remember`
5. Clean stale files and temp artifacts with `clean`

## Lesson memory

Lessons are appended to `graphify-out/memory/LESSONS.md`:

```text
# Lessons Learned

- [2026-12-16 10:30:00] [01-problem] Goal and constraints are clear
```

Behavior:

- Empty text is rejected.
- Newlines in text or stage are replaced with spaces.
- Exact duplicate entries are skipped.
- The file keeps its two header lines and is capped at 100 lines.
- The first save creates the file if missing.
- Later sessions recall lessons from this file automatically.

**Trigger points:**

- **Guided workflow**: `icm guide` saves lessons and runs cleanup
- **Manual save**: `icm remember "lesson text" [stage]`

## Built-in graph engine

`icm graph update` scans the repository locally and writes:

- `graphify-out/graph.json` - nodes and edges with kinds, files, lines, communities, and confidence labels
- `graphify-out/GRAPH_REPORT.md` - god nodes, communities, relation counts, and rationale notes
- `graphify-out/graph.html` - self-contained interactive visualization

Set `ICM_SKIP_GRAPH=1` to skip the automatic graph refresh after `icm remember`.

Graph commands cover extraction, querying, clustering, impacts, exports, work memory, merging, and multiple-repository graphs. See `icm graph help` for the complete list.

## Cleanup

Removes stale artifacts during normal workflow:

**Triggers:**

- After `icm guide`
- Optional git `post-commit` hook via `icm hook install`
- Manual `icm clean` or `make clean`

**Removes:**

- `__pycache__/` directories
- `*.pyc`, `*.pyo` files
- `*.bak` files
- `.DS_Store`
- Empty directories

Never removes `.git` or tracked source files.

## License

MIT License.
