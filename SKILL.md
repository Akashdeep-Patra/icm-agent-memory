# icm-guide

Agent skill that reads ICM folder structure and queries Graphify knowledge graph.

## What it does

- Reads numbered ICM folders (01-problem through 05-reflection)
- Reads CONTEXT.md in each folder for role/context
- Queries Graphify graph for code structure and relationships
- **Auto-remembers**: Automatically saves lessons after each ICM stage completes
- **Auto-cleans**: Removes stale artifacts and temp files automatically
- Provides `/icm-guide` slash command for coding agents

## Compatible agents (any harness)

This repo has no hard dependency on any one harness. Every harness can use the same shell commands:

| Harness | Rule file it reads | Also available |
|---------|--------------------|----------------|
| Claude Code | `CLAUDE.md` | Skill copied to `~/.claude/skills/icm-guide/SKILL.md` by `install.sh` when `~/.claude` exists |
| Cursor | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | Shell commands |
| Codex | `AGENTS.md` | Shell commands |
| Gemini CLI | `GEMINI.md` | Shell commands |
| Any other harness | `AGENTS.md` | Shell commands via `./icm-memory.sh` |

No MCP server, database, API key, or network access is needed. Full per-harness steps are in `HARNESSES.md`.

## Harness-neutral CLI

The self-contained Go binary uses the same commands: `icm init`, `icm session`, `icm guide`, `icm remember`, `icm clean`, `icm connect`, `icm doctor`. Install it with `go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest` or from GitHub Releases. It needs no Python or bash.

In a clone without the binary, `./icm-memory.sh` finds the repo root from its own path, so it works from any directory:

```bash
./icm-memory.sh session                         # detect harness, show rules and lessons
./icm-memory.sh detect                          # print detected harness
./icm-memory.sh connect [harness]               # connect to claude, cursor, codex, gemini, agents, or auto
./icm-memory.sh recall                          # load earlier lessons
./icm-memory.sh guide                           # full ICM workflow
./icm-memory.sh remember "lesson text" 05-reflection
./icm-memory.sh clean                           # stale artifact cleanup
./icm-memory.sh status                          # show setup state
./icm-memory.sh doctor                          # check guardrails
./icm-memory.sh hook install                    # optional git post-commit cleanup
```

## Guardrails

- **Plain files only**: `graphify-out/memory/LESSONS.md` and `icm/*/CONTEXT.md` are the source of truth.
- **Safe cleanup**: `clean` removes only `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, and empty directories inside this repo. It skips `.git` and refuses to run on `/` or on the home directory.
- **No clobber**: `hook install` refuses to overwrite a post-commit hook not managed by this repo.
- **No global edits**: scripts never edit shell profiles. Only `install.sh` copies `SKILL.md` into `~/.claude/skills/icm-guide/` when `~/.claude` exists.
- **No network or keys**: local fallback runs when `graphifyy` is missing.
- **No false claims**: a lesson is saved or cleanup ran only if the command exits 0.

## Usage

```bash
/icm-guide        # if your harness has slash commands
./icm-memory.sh guide   # works with any harness
```

Agent will:

1. Read ICM folders in order
2. Show CONTEXT.md for current step
3. Query Graphify graph for code structure
4. **Auto-save learnings** after each stage (no manual command needed)
5. **Auto-clean** stale files and temp artifacts

## Graphify integration

This skill connects to Graphify memory system. Make sure Graphify is installed and MCP is configured after running `install.sh`.

## Auto-memory

After completing each ICM stage, the agent automatically saves a lesson via `graphify/auto_memory.py` (or `graphify/real_integration.py` if graphifyy is installed). Lessons are appended to `graphify-out/memory/LESSONS.md` without requiring a manual `/graphify remember` command. The first time this runs, LESSONS.md is auto-created. Subsequent sessions recall lessons from this file automatically.

**Trigger points:**

- **Auto-trigger**: After `source $(pwd)/graphify/auto_trigger.sh`, the background loop saves lessons every 60 seconds
- **icm-guide**: `./icm-guide.sh` reads folders in order and auto-saves a lesson after each stage
- **Manual**: `python3 graphify/auto_memory.py "lesson text" [stage]`

**Real Graphify**: If `graphifyy` is installed (requires Python 3.11.5+), `real_integration.py` also runs `graphify update --no-cluster` to refresh the code graph in `graphify-out/graph.json`.

## Auto-cleanup

The system automatically removes stale artifacts during normal workflow:

**Triggers:**

- Git commit (via `.git/hooks/post-commit` hook)
- After `/icm-guide` execution
- Periodically during agent session cleanup

**Removes:**

- `__pycache__` directories
- `*.pyc`, `*.pyo` files
- `*.bak` files
- `.DS_Store`
- Empty directories

Also runs via `make clean` manually. On every install, `install.sh` auto-cleans stale artifacts first.

Agent-triggered: The agent calls `graphify/auto_cleanup.py` automatically after task completion. No manual `make clean` needed.

## Auto-memory trigger points

| Trigger | Method | Description |
|---------|--------|-------------|
| **Auto-trigger loop** | Background loop (60s interval) | Runs `auto_memory.py` / `real_integration.py` on each prompt; persists via PID file |
| **icm-guide** | `./icm-guide.sh` | Reads ICM folders in order; auto-saves lesson after each stage |
| **Manual** | `python3 graphify/auto_memory.py "text" [stage]` | Explicit save; auto-creates LESSONS.md if missing |

## Auto-cleanup trigger points

| Trigger | Method | Description |
|---------|--------|-------------|
| **Background loop** | Every 60s poll | Runs `auto_cleanup.py` / `real_integration.py`; removes stale artifacts |
| **Git commit** | `.git/hooks/post-commit` | Auto-cleans on every commit (optional) |
| **icm-guide** | `./icm-guide.sh` | Auto-cleans after workflow execution |
| **Manual** | `python3 graphify/auto_cleanup.py` | Explicit cleanup; returns list of removed items |

## Real Graphify vs Local Fallback

| Feature | Real Graphify (`graphifyy`) | Local Fallback |
|---------|----------------------------|----------------|
| Lesson saving | Saves to LESSONS.md + refreshes code graph (`graphify update`) | Saves to LESSONS.md only |
| Artifact cleanup | Local removal (graphifyy 0.9.x has no `clean` command) | Local removal only |
| Cross-session recall | Graphify persistent storage | File-based LESSONS.md |
| Availability check | `command -v graphify` | Same check; falls back gracefully |
| User experience | Identical | Identical (user doesn't notice) |

## License

MIT License. See LICENSE file for details.