# icm-guide

Agent skill for plain-file memory, stage context, and safe cleanup. Works with any coding agent that can read files or run commands.

## What it does

- Reads numbered ICM folders (`01-problem` through `05-reflection`)
- Reads `CONTEXT.md` in each folder for role and context
- Saves lessons to `graphify-out/memory/LESSONS.md` after each stage
- Recalls earlier lessons at session start
- Removes stale artifacts (`__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, empty directories) safely
- Optionally refreshes a Graphify code graph when `graphify` is installed
- Provides a `/icm-guide` slash command in harnesses that support skills

## Compatible agents

| Harness | Rule file it reads | Also available |
|---------|--------------------|----------------|
| Claude Code | `CLAUDE.md` | Skill copied to `~/.claude/skills/icm-guide/SKILL.md` by `icm connect claude` or `install.sh` |
| Cursor | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | Commands in terminal |
| Codex | `AGENTS.md` | Commands in terminal |
| Gemini CLI | `GEMINI.md` | Commands in terminal |
| Any other harness | `AGENTS.md` | Commands or pasted instructions |

No MCP server, database, API key, or network access is needed.

## Commands

Use the self-contained Go binary when installed (`icm <command>`), or `./icm-memory.sh <command>` in a clone.

```bash
icm init --harness auto                         # set up a repo (binary only)
icm session                                     # detect harness, show rules and lessons
icm detect                                      # print detected harness
icm connect [harness]                           # connect to claude, cursor, codex, gemini, agents, or auto
icm recall                                      # load earlier lessons
icm guide                                       # full ICM workflow
icm remember "lesson text" 05-reflection        # save a lesson
icm clean                                       # stale artifact cleanup
icm status                                      # show setup state
icm doctor                                      # check guardrails
icm hook install                                # optional git post-commit cleanup
icm hook uninstall                              # remove the managed hook
```

In a clone without the binary, `./icm-memory.sh` finds the repo root from its own path, so it works from any subfolder. It does not have `init` or `version`.

The binary needs no Python or bash and works on macOS, Linux, and Windows. Install it from GitHub Releases, with `go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest`, or with `make build` from a clone.

## Guardrails

- **Plain files only**: `graphify-out/memory/LESSONS.md` and `icm/*/CONTEXT.md` are the source of truth.
- **Safe cleanup**: `clean` removes only generated artifacts and empty directories inside the repo. It skips `.git` and refuses `/`, the home directory, missing paths, and non-directories.
- **No clobber**: `init`/`connect` never overwrite existing files; `hook install` refuses to overwrite a post-commit hook not managed by this repo.
- **No global edits**: scripts and binary never edit shell profiles or global agent config. Only `connect claude` (or `install.sh` when `~/.claude` exists) copies `SKILL.md` into `~/.claude/skills/icm-guide/`.
- **No network or keys**: local fallback runs when `graphify` is missing.
- **No false claims**: a lesson is saved or cleanup ran only when the command exits 0.

## Usage

```bash
/icm-guide              # if your harness has slash commands and the skill is installed
icm guide               # works with any harness when the binary is installed
./icm-memory.sh guide   # works in a clone with bash and Python 3
```

The agent will:

1. Read ICM folders in order
2. Read `CONTEXT.md` for the current step
3. Query a Graphify graph if available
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

- **Guided workflow**: `icm guide` or `./icm-guide.sh` saves lessons and runs cleanup
- **Manual save**: `icm remember "lesson text" [stage]` or `python3 graphify/auto_memory.py "lesson text" [stage]`
- **Legacy background loop**: after `source ./graphify/auto_trigger.sh`, checks stage files and cleanup every 60 seconds

**Optional Graphify**: If `graphify` is on PATH and `ICM_SKIP_GRAPHIFY` is not `1`, the tool also runs `graphify update <root> --no-cluster` best-effort. The legacy Python path uses `graphifyy` (Python 3.11.5+) through `real_integration.py`. Without Graphify, the local fallback gives the same memory and cleanup behavior.

## Cleanup

Removes stale artifacts during normal workflow:

**Triggers:**

- After `icm guide` or `./icm-guide.sh`
- Optional git `post-commit` hook via `icm hook install` or `./icm-memory.sh hook install`
- Legacy background loop every 60 seconds
- Manual `icm clean`, `./icm-memory.sh clean`, `python3 graphify/auto_cleanup.py`, or `make clean`

**Removes:**

- `__pycache__/` directories
- `*.pyc`, `*.pyo` files
- `*.bak` files and `.graphify_learning.json.bak`
- `.DS_Store`
- Empty directories

Never removes `.git` or tracked source files.

## Real Graphify vs local fallback

| Feature | Graphify installed | Local fallback |
|---------|--------------------|----------------|
| Lesson saving | Saves to `LESSONS.md` and refreshes code graph | Saves to `LESSONS.md` only |
| Cleanup | Local removal of stale artifacts | Local removal of stale artifacts |
| Recall | Reads `LESSONS.md` | Reads `LESSONS.md` |
| User experience | Same commands and files | Same commands and files |

## License

MIT License.
