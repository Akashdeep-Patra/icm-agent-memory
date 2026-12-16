# icm-agent-memory

A single GitHub repo that sets up reproducible AI agent memory with ICM folder structure and Graphify knowledge graph.

## Documentation Map

Start here. Every document in this repo is linked from this README.

| Document | What it covers |
|----------|----------------|
| [README.md](README.md) | Overview, setup, workflow, benefits, and comparison (this file) |
| [HARNESSES.md](HARNESSES.md) | Per-harness setup: Claude Code, Cursor, Codex, Gemini CLI, and any other harness |
| [RELEASING.md](RELEASING.md) | Release pipeline: CI on main, release cut branches, tags, and artifacts |
| [TESTING.md](TESTING.md) | Test layers, OS mocking with afero/testify, integration tests, and CI matrix |
| [SKILL.md](SKILL.md) | Skill format, trigger points, real Graphify vs local fallback |
| [AGENTS.md](AGENTS.md) | Rule file and guardrails any harness can read |
| [CLAUDE.md](CLAUDE.md) | Rule file for Claude Code |
| [GEMINI.md](GEMINI.md) | Rule file for Gemini CLI |
| [.cursor/rules/icm-agent-memory.mdc](.cursor/rules/icm-agent-memory.mdc) | Rule file for Cursor |
| [icm/01-problem/CONTEXT.md](icm/01-problem/CONTEXT.md) | Stage 1: problem, goal, constraints |
| [icm/02-planning/CONTEXT.md](icm/02-planning/CONTEXT.md) | Stage 2: approach, steps, trade-offs |
| [icm/03-implementation/CONTEXT.md](icm/03-implementation/CONTEXT.md) | Stage 3: code structure |
| [icm/04-testing/CONTEXT.md](icm/04-testing/CONTEXT.md) | Stage 4: test strategy |
| [icm/05-reflection/CONTEXT.md](icm/05-reflection/CONTEXT.md) | Stage 5: what worked, lessons learned |
| [LICENSE](LICENSE) | MIT License |

### Contents

- [Problem it Solves](#problem-it-solves)
- [One-Click Setup](#one-click-setup)
- [How It Works](#how-it-works)
- [Works With Any Agent Harness](#works-with-any-agent-harness)
- [Release Pipeline](#release-pipeline)
- [Testing](#testing)
- [Quick Start](#quick-start)
- [Usage Modes](#usage-modes)
- [How This Helps](#how-this-helps)
- [Optimal Use in Your System](#optimal-use-in-your-system)
- [How It Compares](#how-it-compares)
- [Repository Structure](#repository-structure)
- [License](#license)

## Problem it Solves

AI coding agents (Claude Code, Cursor, Codex, Gemini CLI, or any harness) face two persistent challenges:

1. **Lesson amnesia**: After each coding task, agents forget what they learned. Without manual `/graphify remember` commands, lessons are lost between sessions. Grepping code files is slow and imprecise.

2. **Artifact accumulation**: `__pycache__`, `*.pyc`, `*.bak`, `.DS_Store` files accumulate silently. Manual `make clean` or `/graphify cleanup` is easy to forget, cluttering the workspace and slowing down agents.

This repo solves both: lessons persist automatically, and stale artifacts vanish during normal operation.

## Install as a Binary (No Clone, No Python)

The core system also ships as a single static Go binary. It needs no Python, no Graphify, no bash, and no clone. The rule files, guides, and ICM templates are embedded in the binary.

**Build or install with Go:**

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
# or, from a clone:
make build   # writes bin/icm
```

**Download a release binary:** pick `icm-darwin-arm64`, `icm-darwin-amd64`, `icm-linux-arm64`, `icm-linux-amd64`, `icm-windows-amd64.exe`, or `icm-windows-arm64.exe` from the GitHub Releases page. Each release also includes `SHA256SUMS`.

**Use it in any project:**

```bash
cd your-project
icm init --harness auto    # creates ICM folders, rule files, LESSONS.md (never overwrites existing files)
icm doctor                 # checks guardrails
icm session                # start of session: detect harness, show rules and lessons
```

The binary supports the same commands as `./icm-memory.sh`: `init`, `guide`, `remember`, `recall`, `clean`, `status`, `doctor`, `detect`, `session`, `connect`, `hook`, `version`.
- `icm remember` also runs `graphify update` when the `graphify` command is on PATH. Without it, the local fallback runs.
- `icm clean` uses only the Go standard library. It refuses `/` and the home directory, skips `.git`, and removes only generated artifacts.
- The shell + Python scripts stay in the repo for users who prefer them.

## One-Click Setup

This path clones the repo and uses the shell + Python scripts. Clone this repo and run:

```bash
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
./install.sh
```

`install.sh` auto-starts the background trigger loop. No manual `source` needed — the loop runs automatically.

### What `install.sh` does:

- ✅ Creates ICM numbered folders (01-problem through 05-reflection) with CONTEXT.md
- ✅ Configures Graphify knowledge graph (real `graphifyy` if installed, else local simulation)
- ✅ Sets up auto-memory: lessons saved to `graphify-out/memory/LESSONS.md` without manual command
- ✅ Sets up auto-cleanup: stale artifacts removed by the background loop every 60s
- ✅ Auto-starts background trigger loop (60s interval, optimized) for continuous operation
- ✅ Ships harness rule files (`CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `.cursor/rules/icm-agent-memory.mdc`) and the harness-neutral CLI `./icm-memory.sh`
- ✅ Copies `SKILL.md` to `~/.claude/skills/icm-guide/` when `~/.claude` exists (Claude Code)

## How It Works

### 1. ICM Folders — Numbered Sequencing

Five numbered folders carry the agent workflow in order:

| Folder | Stage | Purpose |
|--------|-------|---------|
| `icm/01-problem/` | Problem | Goal, constraints, starting point |
| `icm/02-planning/` | Planning | Approach, steps, trade-offs |
| `icm/03-implementation/` | Implementation | Code structure, function organization |
| `icm/04-testing/` | Testing | Test strategy, test files |
| `icm/05-reflection/` | Reflection | What worked, improvements, lessons learned |

Each folder contains a `CONTEXT.md` file that defines the role and context at that stage.

### 2. Graphify Knowledge Graph — Auto-Persistent Memory

- **Real Graphify**: If `graphifyy` is installed (`pip3 install graphifyy`, requires Python 3.11.5 or newer), `real_integration.py` also runs `graphify update --no-cluster` to refresh the code graph at `graphify-out/graph.json`.
- **Local fallback**: If Graphify is unavailable (or on Python < 3.11.5), the system uses plain local files only. Lesson saving and cleanup work the same either way.
- **Auto-lesson persistence**: After each ICM stage, agents automatically append timestamped lessons to `graphify-out/memory/LESSONS.md`. No manual `/graphify remember` command needed.
- **Cross-session recall**: Lessons from previous sessions are recalled automatically when the agent starts.

### 3. Auto-Cleanup — Stale Artifact Removal

During normal operation (not just at install), the system automatically removes:

- `__pycache__` directories
- `*.pyc`, `*.pyo`, `*.bak` files
- `.DS_Store` files
- Empty directories (except `.git`)

**Triggers**: Every 60s background poll loop (optimized); after `/icm-guide.sh` execution; on `make clean` (optional).

### 4. Background Trigger Loop — Continuous Automatic Operation

The core innovation: a background loop that starts on `./install.sh` and runs forever (or until the terminal closes). On each 60s cycle (optimized), it:

1. **Auto-cleans** stale artifacts from the project (single-pass file scan)
2. **Auto-checks** for ICM stage completions and saves lessons (only when CONTEXT.md changes)

The loop integrates with `real_integration.py` when Graphify is available, or uses local scripts (`auto_memory.py`, `auto_cleanup.py`) as fallback. The loop persists via PID file + `disown`.

### 5. ICM Guide — Workflow Entry Point

`./icm-guide.sh` (or `/icm-guide` in agent) is the normal workflow entry point. It:

1. Auto-starts the background trigger if not already running
2. Reads ICM folders in order, showing CONTEXT.md for each
3. Auto-saves a lesson after each stage
4. Auto-cleans stale artifacts
5. No manual commands needed

### 6. Agent Skills — SKILL.md Format

The `SKILL.md` file documents an agent skill that any coding agent can read. It describes:

- How to read ICM folders and CONTEXT.md
- How to query the Graphify knowledge graph
- How auto-memory and auto-cleanup work
- Trigger points for automatic behavior

## Works With Any Agent Harness

The system does not depend on one harness. It uses plain files, shell commands, and Python. Any harness that can read a rule file or run a shell command can use it. Full per-harness steps are in [HARNESSES.md](HARNESSES.md).

| Harness | What it reads automatically | Notes |
|---------|-----------------------------|-------|
| Claude Code | `CLAUDE.md`, `~/.claude/skills/icm-guide/SKILL.md` | `install.sh` copies the skill when `~/.claude` exists |
| Cursor | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | Repo-level rule; applies to every session |
| Codex | `AGENTS.md` | Universal rule file |
| Gemini CLI | `GEMINI.md` | Points to `AGENTS.md` |
| Any other harness | `AGENTS.md` or the commands below | No MCP server, database, or API key needed |

### Harness-neutral CLI

With the binary installed, run `icm <command>` (for example `icm init`, `icm session`, `icm guide`). In a cloned repo without the binary, `./icm-memory.sh` runs the same commands and finds the repo root from its own path:

```bash
./icm-memory.sh session                          # start of session: detect harness, show rules and lessons
./icm-memory.sh detect                           # print detected harness (claude, cursor, codex, gemini, unknown)
./icm-memory.sh connect [harness]                # connect to claude, cursor, codex, gemini, agents, or auto
./icm-memory.sh recall                           # load earlier lessons
./icm-memory.sh guide                            # full ICM workflow
./icm-memory.sh remember "lesson text" 05-reflection
./icm-memory.sh clean                            # stale artifact cleanup
./icm-memory.sh status                           # show setup state and detected harness
./icm-memory.sh doctor                           # check guardrails
./icm-memory.sh hook install                     # optional git post-commit cleanup
```

### Auto-detect and connect

- **Auto-detect**: `./icm-memory.sh detect` checks environment variables and parent process names. `./icm-memory.sh session` uses that result, prints the matching rule file, and shows recent lessons. If no harness is detected, it falls back to `AGENTS.md` and the same shell commands.
- **Connect**: `./icm-memory.sh connect <harness>` connects this repo to one harness. For Claude Code it copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`. For Cursor, Codex, Gemini CLI, and generic harnesses it confirms the matching rule file.
- **Manual connect**: if a harness reads no rule file, paste the content of `AGENTS.md` into its instructions, or give it the command list from [HARNESSES.md](HARNESSES.md).

### Guardrails

- **Plain files only**: `graphify-out/memory/LESSONS.md` and `icm/*/CONTEXT.md` are the source of truth.
- **Safe cleanup**: removes only `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, and empty directories inside the repo. It skips `.git` and refuses to run on `/` or on the home directory.
- **No clobber**: `hook install` refuses to overwrite a post-commit hook not managed by this repo.
- **No global edits**: scripts never edit shell profiles. Only `install.sh` copies `SKILL.md` into `~/.claude/skills/icm-guide/` when `~/.claude` exists.
- **No network or keys**: the local fallback runs when `graphifyy` is missing.
- **No false claims**: a lesson is saved or cleanup ran only if the command exits 0.

## Release Pipeline

- **CI on main**: every push to `main` and every pull request runs formatting, `go vet`, `go test`, and builds all 6 binaries as artifacts. CI does not publish a release.
- **Release cut branch**: push a branch named `release/v1.2.3`. The release workflow runs tests, builds all 6 binaries, creates the `v1.2.3` tag, and publishes a GitHub Release with the binaries and `SHA256SUMS`.
- **Tags and manual runs**: pushing a `v*` tag or running the `release` workflow manually also publishes a release.
- **Version stamp**: release builds set `icm version` from the tag (`v1.2.3` gives `icm 1.2.3`). Local builds use `make release VERSION=1.2.3`.

Full steps, merge-back, and rollback are in [RELEASING.md](RELEASING.md).

## Testing

Tests use three layers: fast unit tests with mocked OS features, real-filesystem adapter tests, and integration tests that run the compiled binary in isolated temp repos with an empty `PATH` (no Python, bash, or git). `afero` provides an in-memory filesystem and `testify` provides assertions; both are test-only dependencies, so the release binary still has no third-party runtime dependencies.

- `make test` — all unit and integration tests with the race detector
- `make test-short` — unit tests only (skips integration tests)
- `make test-cover` — race detector, `coverage.out`, and a coverage summary
- CI runs the test suite on Ubuntu, macOS, and Windows, plus a separate race job and the cross-compile build.

See [TESTING.md](TESTING.md) for the test layout, mocked OS features, fuzz test, and how to add tests.

## Quick Start

```bash
# 1. Clone the repo
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory

# 2. Run one-command setup
./install.sh

# 3. Run a guardrail check and status
./icm-memory.sh doctor
./icm-memory.sh status

# 4. Start your coding agent (Claude Code, Cursor, Codex, Gemini CLI, or any harness)
# The agent reads its rule file (CLAUDE.md, AGENTS.md, GEMINI.md, or the Cursor rule). It will:
#   - Read ICM folders in order
#   - Query Graphify graph for code structure
#   - Auto-save lessons after each stage
#   - Auto-clean stale artifacts every 60s (optimized)
```

## Usage Modes

### Normal Workflow (recommended)

```bash
./icm-memory.sh guide
```

or, if your harness has slash commands:

```bash
/icm-guide
```

or

```bash
./icm-guide.sh
```

This runs the full workflow: reads ICM folders, auto-saves lessons, auto-cleans artifacts.

### Manual Lesson Saving

```bash
# Append a lesson (auto-creates LESSONS.md if missing)
python3 graphify/auto_memory.py "My lesson text" "01-problem"

# With real Graphify integration (if graphifyy installed)
python3 -c "import sys; sys.path.insert(0, 'graphify'); from real_integration import save_lesson; save_lesson('My lesson text', '01-problem')"
```

### Manual Cleanup

```bash
# Auto-cleanup (also runs automatically every 60s)
python3 graphify/auto_cleanup.py

# With real Graphify cleanup (if graphifyy installed)
python3 -c "import sys; sys.path.insert(0, 'graphify'); from real_integration import remove_artifacts; remove_artifacts()"
```

### Background Loop Control

```bash
# Start the background trigger loop manually
source $(pwd)/graphify/auto_trigger.sh

# Check if running
cat $HOME/.icm_agent_bg.pid

# Kill the background loop
kill $(cat $HOME/.icm_agent_bg.pid) 2>/dev/null; rm -f $HOME/.icm_agent_bg.pid
```

## How This Helps

| Challenge | Solution | Benefit |
|-----------|----------|---------|
| Lessons lost between sessions | Auto-persistence to LESSONS.md | Recall context instantly next session |
| Forgetting `make clean` / `/graphify remember` | Background loop runs automatically | No manual commands ever needed |
| Code clutter from `*pycache__`, `.pyc`, `.DS_Store` | Auto-cleanup every 60s | Clean workspace always |
| Graphify unavailable on target machine | Graceful local fallback | Same experience everywhere |
| Agent can't find code structure | Graphify knowledge graph | Query graph instead of grepping files |
| Manual trigger required | Auto-starts on install/icm-guide | Set once, forget it |

## Optimal Use in Your System

### Recommended Cadence

- Run `./install.sh` once per machine (or after cloning). It is safe to re-run.
- Run `./icm-guide.sh` at the start of each ICM stage, or let the agent do it.
- Let the background loop run every 60s while you work. It keeps lessons and cleanup current.
- Add a git `post-commit` hook if you want cleanup on every commit (optional):

```bash
printf '#!/bin/sh\npython3 graphify/auto_cleanup.py >/dev/null 2>&1 || true\n' > .git/hooks/post-commit
chmod +x .git/hooks/post-commit
```

### For Individual Developers

1. **Clone once, use everywhere**: Copy this repo to any machine. `./install.sh` configures everything.
2. **Start your agent**: Claude Code, Cursor, Codex, Gemini CLI, or any harness. The agent reads its rule file (`CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, or `.cursor/rules/icm-agent-memory.mdc`).
3. **Work normally**: Complete ICM stages (problem → planning → implementation → testing → reflection).
4. **Lessons persist**: After each stage, lessons auto-save to `graphify-out/memory/LESSONS.md` (deduplication enabled).
5. **Workspace stays clean**: Stale artifacts auto-remove on each 60s poll cycle (optimized for resource usage).
6. **Next session**: Recall all previous lessons automatically. Resume from where you left off.

### For Teams / Multiple Agents

1. **Single source of truth**: One repo, one Graphify knowledge graph, one LESSONS.md.
2. **Onboard new agents**: Share the repo URL. Run `./install.sh`. Agent is configured instantly.
3. **Cross-session continuity**: Any agent that reads this repo recovers previous lessons automatically.
4. **Consistent ICM workflow**: All agents follow the same numbered folder sequence.
5. **Real or local Graphify**: Team machines with `graphifyy` get real knowledge graph indexing. Machines without it get identical local simulation.

### Recommended Daily Workflow

```bash
# Start session
cd icm-agent-memory
./install.sh    # ensures trigger loop is running

# Agent: /icm-guide
#   → Reads ICM folders in order
#   → Shows CONTEXT.md for current step
#   → Queries Graphify graph for code structure
#   → After each stage: auto-saves lesson (state-aware, only when stage completes), auto-cleans artifacts

# End session
# Lessons are already saved. Artifacts are already cleaned.
# Next session: just cd and start the agent.
```

## How It Compares

Many open-source projects now give coding agents memory. Most are database-backed memory servers with MCP tools. This repo takes a different path: plain files, no database, no setup dependencies.

| Project | Approach | Storage | MCP required | Setup |
|---------|----------|---------|--------------|-------|
| **icm-agent-memory** (this repo) | ICM stage folders + auto-lesson file + auto-cleanup | Plain `LESSONS.md` file | No | `./install.sh` |
| [rtk-ai/icm](https://github.com/rtk-ai/icm) | Infinite Context Memory, 32 MCP tools, graph memoirs | SQLite | Yes | Binary + MCP config |
| [mironmax/kg-memory](https://github.com/mironmax/kg-memory) | Knowledge graph memory for Claude Code / Codex | Graph files | Plugin | Install script |
| [ClickHouse/loom](https://github.com/ClickHouse/loom) | Shared team memory linked to code index | ClickHouse | Yes | Self-hosted server |
| [topoteretes/cognee](https://github.com/topoteretes/cognee) | AI memory platform with knowledge graph engine | Vector + graph DB | Yes | Python package |
| [harshsinghmp/musememory](https://github.com/harshsinghmp/musememory) | Local-first memory with Graphify integration | SQLite + files | Optional | Installer |
| [luchasarie/agent-cleanup](https://github.com/luchasarie/agent-cleanup) | Cleanup skill for worktrees, caches, logs | N/A | No | Skill install |
| [s4msky/broom](https://github.com/s4msky/broom) | Safe disk cleanup skill; moves files to Trash | N/A | No | Skill install |
| [Ar9av/wtclean](https://github.com/Ar9av/wtclean) | Removes stale git worktrees from agents | N/A | No | CLI |

**What makes this repo different:**

1. **Plain files, no database** — lessons live in `graphify-out/memory/LESSONS.md`. You can read, grep, and commit them with any tool.
2. **Zero setup dependencies** — works with or without `graphifyy`. The local fallback gives the same behavior. No MCP config, no server, no API key.
3. **Both problems, one install** — memory persistence and stale-artifact cleanup ship together behind one `./install.sh`. Other projects cover one or the other.

## Repository Structure

Files in this tree are linked from the [Documentation Map](#documentation-map).

```
icm-agent-memory/
├── install.sh              # One-click setup, auto-starts background loop
├── icm-guide.sh            # Workflow entry point, auto-starts trigger
├── workflow.sh             # Demo: shows auto-memory + auto-cleanup in action
├── README.md              # This documentation
├── SKILL.md              # Agent skill format
├── RELEASING.md          # Release pipeline and release cut branch steps
├── TESTING.md            # Test layers, mocking, integration tests, and CI matrix
├── icm-memory.sh          # Harness-neutral shell CLI (guide, remember, recall, clean, status, doctor, hook)
├── go.mod                 # Go module for the self-contained binary
├── embed.go               # Embeds rule files, docs, and ICM templates into the binary
├── cmd/icm/               # Go CLI: init, guide, remember, recall, clean, status, doctor, detect, session, connect, hook
├── .github/workflows/
│   ├── ci.yml             # CI on main: format, vet, test, cross-compile artifacts
│   └── release.yml        # Release on release/v* branches, v* tags, and manual runs
├── bin/                   # Local Go build output (gitignored)
├── AGENTS.md              # Rule file for any harness (Codex, Cursor, others)
├── CLAUDE.md              # Rule file for Claude Code
├── GEMINI.md              # Rule file for Gemini CLI
├── HARNESSES.md           # Per-harness setup, auto-detect, and manual connect guide
├── .cursor/rules/
│   └── icm-agent-memory.mdc # Rule file for Cursor
├── git-hooks/
│   └── post-commit        # Optional hook template
├── Makefile              # Convenience targets (help, setup, clean, icm)
├── graphify/
│   ├── config.json        # Graphify configuration
│   ├── auto_memory.py     # Auto-save lessons (local fallback, dedup + size limit)
│   ├── auto_cleanup.py    # Auto-remove stale artifacts (local fallback, single-pass)
│   ├── real_integration.py # Real Graphify detection + fallback (cached)
│   ├── auto_trigger.sh   # Background poll loop (60s interval, state-aware)
│   ├── auto_watcher.py   # Background watcher (optimized file scanning)
│   └── ingest.py          # Custom ICM context ingestion
├── icm/
│   ├── 01-problem/CONTEXT.md
│   ├── 02-planning/CONTEXT.md
│   ├── 03-implementation/CONTEXT.md
│   ├── 04-testing/CONTEXT.md
│   └── 05-reflection/CONTEXT.md
└── graphify-out/           # Created locally (gitignored)
    └── memory/
        └── LESSONS.md      # Auto-persisted lessons (created on first save)
```

## License

MIT License. See LICENSE file for details.