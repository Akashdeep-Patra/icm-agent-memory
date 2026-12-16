# icm-agent-memory

[![CI](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/ci.yml)
[![Release](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/release.yml/badge.svg)](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go)](go.mod)

Portable memory and safe cleanup for coding agents. Keep lessons in plain files inside your repository and share them across sessions, agents, operating systems, and teammates.

Works with Claude Code, Cursor, Codex, Gemini CLI, or any agent that reads files or runs commands. Ships as one static Go binary with embedded templates. No Python, no database, no MCP server, no API key, no network calls.

## Contents

- [Why icm-agent-memory](#why-icm-agent-memory)
- [Features](#features)
- [Quick Start](#quick-start)
- [What `icm init` Creates](#what-icm-init-creates)
- [How It Works](#how-it-works)
- [Works With Any Agent](#works-with-any-agent)
- [Documentation](#documentation)
- [CLI Quick Reference](#cli-quick-reference)
- [Platforms and Installation](#platforms-and-installation)
- [Testing, CI, and Releases](#testing-ci-and-releases)
- [Guardrails](#guardrails)
- [Tech Stack](#tech-stack)
- [Repository Structure](#repository-structure)
- [License](#license)

## Why icm-agent-memory

AI coding agents forget what they learn between sessions. They also leave stale files behind: `__pycache__`, `*.pyc`, `*.bak`, `.DS_Store`, and empty folders.

`icm-agent-memory` solves both with plain files and simple commands:

- **Lesson memory**: save what worked and failed, then recall it next session or in another agent.
- **Stage context**: five numbered ICM folders guide work from problem to reflection.
- **Safe cleanup**: remove generated artifacts without touching `.git` or source files.
- **Agent portability**: one repository works with many agents and every major OS.
- **Team sharing**: lessons are Markdown files you can commit, review, and merge like code.

## Features

- **One static binary** for macOS, Linux, and Windows on `amd64` and `arm64`.
- **Embedded templates**: rule files, stage context, guides, and license live inside the binary.
- **`icm init`** sets up any repository in one step and never overwrites existing files.
- **Harness detection** from environment variables and parent process names.
- **Per-harness connection** for Claude Code, Cursor, Codex, Gemini CLI, and generic agents.
- **Lesson management** with newline sanitization, duplicate skipping, and a 100-line cap.
- **Guardrailed cleanup** that refuses filesystem roots and your home directory.
- **Optional Graphify refresh** when the `graphify` command is installed; full local fallback otherwise.
- **Optional git hook** that runs cleanup after each commit and refuses to overwrite foreign hooks.
- **Legacy shell + Python workflow** for users who prefer a cloned repo and background loop.
- **Layered test suite**: unit tests with OS mocks, real-filesystem tests, integration tests against the compiled binary, and a fuzz test.
- **CI and release automation** on Ubuntu, macOS, and Windows with release cut branches and checksums.

## Quick Start

### Option A: binary (recommended)

Install `icm` from [GitHub Releases](https://github.com/Akashdeep-Patra/icm-agent-memory/releases), with Go, or from source:

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest

# or from a clone:
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
make build          # writes bin/icm
```

Then set up any repository:

```bash
cd your-project
icm init --harness auto     # creates ICM folders, rule files, and LESSONS.md
icm doctor                  # checks setup and guardrails
icm session                 # start of session: detect harness, show rules and lessons
```

During work:

```bash
icm remember "Run migrations before integration tests" 03-implementation
icm recall
icm clean
```

### Option B: clone + scripts (legacy)

This path clones the repo and uses bash and Python 3:

```bash
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
./install.sh
./icm-memory.sh doctor
./icm-memory.sh status
./icm-memory.sh session
```

`install.sh` creates the stage folders and lessons file, checks for Graphify, copies the Claude skill when `~/.claude` exists, and starts the background loop if the scripts are present.

Full setup steps for every OS are in [Getting Started](docs/getting-started.md) and [Installation](docs/installation.md).

## What `icm init` Creates

```text
your-project/
├── icm/
│   ├── 01-problem/CONTEXT.md
│   ├── 02-planning/CONTEXT.md
│   ├── 03-implementation/CONTEXT.md
│   ├── 04-testing/CONTEXT.md
│   └── 05-reflection/CONTEXT.md
├── graphify-out/
│   └── memory/
│       └── LESSONS.md
├── AGENTS.md
├── CLAUDE.md
├── GEMINI.md
├── SKILL.md
├── HARNESSES.md
└── .cursor/
    └── rules/
        └── icm-agent-memory.mdc
```

Existing files are never overwritten. If everything already exists, `icm init` reports that nothing was overwritten.

## How It Works

### 1. ICM stage folders

| Folder | Stage | Purpose |
|--------|-------|---------|
| `icm/01-problem/` | Problem | Goal, constraints, starting point |
| `icm/02-planning/` | Planning | Approach, steps, trade-offs |
| `icm/03-implementation/` | Implementation | Code structure and decisions |
| `icm/04-testing/` | Testing | Test strategy and verification |
| `icm/05-reflection/` | Reflection | What worked, improvements, lessons learned |

Each folder has a `CONTEXT.md` file that defines the role and context at that stage. Agents read them in order and update them as the project evolves.

### 2. Plain-file lessons

Lessons are stored in `graphify-out/memory/LESSONS.md`:

```text
# Lessons Learned

- [2026-12-16 10:30:00] [03-implementation] Run migrations before integration tests
```

- `icm remember` rejects empty text and replaces newlines with spaces so a lesson cannot inject extra lines.
- Exact duplicates are skipped.
- The file keeps its two header lines and is capped at 100 lines (the latest 98 entries).
- The file is plain Markdown: read it, diff it, grep it, or commit it to share with your team.

### 3. Safe cleanup

`icm clean` removes only generated artifacts under the repository root:

- `__pycache__/` directories
- `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, `.graphify_learning.json.bak`
- Empty directories, deepest first

It skips `.git`, refuses `/`, the Windows volume root, and your home directory, and never touches files outside the repo.

### 4. Harness detection and connection

`icm init --harness auto`, `icm detect`, and `icm session` check environment variables first, then parent process names up to five levels, and fall back to `unknown`.

- Claude Code → `CLAUDE.md` and `~/.claude/skills/icm-guide/SKILL.md`
- Cursor → `.cursor/rules/icm-agent-memory.mdc` and `AGENTS.md`
- Codex → `AGENTS.md`
- Gemini CLI → `GEMINI.md`
- Any other agent → `AGENTS.md` or pasted instructions

`icm connect <harness>` confirms or installs the matching files. See [Agent Overview](docs/agents/README.md).

### 5. Optional Graphify integration

If the `graphify` command is on PATH, `icm remember` and `icm guide` also run `graphify update <root> --no-cluster` best-effort. Failures are ignored. Set `ICM_SKIP_GRAPHIFY=1` to disable it.

Without Graphify, lesson saving, recall, cleanup, and harness setup work the same. See [Graphify Integration](docs/graphify.md).

## Works With Any Agent

| Agent | Rule file it reads | Connect command |
|-------|--------------------|-----------------|
| [Claude Code](docs/agents/claude-code.md) | `CLAUDE.md`, `~/.claude/skills/icm-guide/SKILL.md` | `icm connect claude` |
| [Cursor](docs/agents/cursor.md) | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | `icm connect cursor` |
| [Codex](docs/agents/codex.md) | `AGENTS.md` | `icm connect codex` |
| [Gemini CLI](docs/agents/gemini-cli.md) | `GEMINI.md` | `icm connect gemini` |
| [Any other agent](docs/agents/generic-agents.md) | `AGENTS.md` or custom instructions | `icm connect agents` |

No plugin, MCP server, or API key is needed. See [HARNESSES.md](HARNESSES.md) for the guide shipped inside initialized repos.

## Documentation

Start at the [documentation index](docs/README.md).

| Guide | What it covers |
|-------|----------------|
| [Getting Started](docs/getting-started.md) | First setup in one repository |
| [Installation](docs/installation.md) | Release binaries, checksums, Go install, source builds, upgrades, uninstall |
| [Operating Systems](docs/operating-systems.md) | macOS, Linux, Windows, WSL, containers, CI, PATH setup |
| [Concepts](docs/concepts.md) | ICM folders, lessons, cleanup, harness detection, what the system enables |
| [CLI Reference](docs/cli-reference.md) | Every command, argument, exit code, environment variable, and file |
| [Workflows](docs/workflows.md) | Daily use, stage workflow, teams, multiple agents, CI, hooks |
| [Agent Overview](docs/agents/README.md) | Support matrix and auto-detection details |
| [Claude Code](docs/agents/claude-code.md) | `CLAUDE.md` and skill setup |
| [Cursor](docs/agents/cursor.md) | Cursor rules and terminal usage |
| [Codex](docs/agents/codex.md) | `AGENTS.md` and headless usage |
| [Gemini CLI](docs/agents/gemini-cli.md) | `GEMINI.md` setup |
| [Any Other Agent](docs/agents/generic-agents.md) | Generic prompt and integration patterns |
| [Graphify Integration](docs/graphify.md) | Optional graph refresh, fallback, legacy scripts |
| [Architecture](docs/architecture.md) | Tech stack, components, data flow, extension points |
| [Security and Privacy](docs/security-privacy.md) | Local-only design, cleanup safety, sensitive lessons |
| [Comparison](docs/comparison.md) | How this project compares with other memory tools |
| [FAQ](docs/faq.md) | Scope, data, agents, platforms, limits |
| [Troubleshooting](docs/troubleshooting.md) | Fix common setup and runtime issues |
| [Contributing](docs/contributing.md) | Development setup, code style, docs rules, pull requests |
| [Testing](TESTING.md) | Unit, integration, fuzz tests, OS mocks, CI matrix |
| [Releasing](RELEASING.md) | CI on main, release cut branches, tags, checksums |
| [HARNESSES.md](HARNESSES.md) | Per-harness guide copied into initialized repos |
| [SKILL.md](SKILL.md) | Agent skill format and trigger points |
| [AGENTS.md](AGENTS.md) | Universal agent rules and guardrails |
| [CLAUDE.md](CLAUDE.md) | Rule file for Claude Code |
| [GEMINI.md](GEMINI.md) | Rule file for Gemini CLI |
| [.cursor/rules/icm-agent-memory.mdc](.cursor/rules/icm-agent-memory.mdc) | Rule file for Cursor |
| [LICENSE](LICENSE) | MIT License |

## CLI Quick Reference

Every command works as `icm <command>` with the binary, or `./icm-memory.sh <command>` in a clone (except `init` and `version`).

| Command | What it does |
|---------|--------------|
| `icm init [--harness auto\|claude\|cursor\|codex\|gemini\|agents]` | Set up a repo; creates only missing files |
| `icm guide` | Run the guided ICM workflow: list stages, save lessons, clean |
| `icm remember "<text>" [stage]` | Save a lesson to `graphify-out/memory/LESSONS.md` |
| `icm recall` | Print all saved lessons |
| `icm session` | Start of session: harness, rule file, recent lessons, stages |
| `icm clean` | Remove stale artifacts safely |
| `icm status` | Show project, harness, Graphify state, and lesson count |
| `icm doctor` | Check setup and guardrails |
| `icm detect` | Print detected harness or `unknown` |
| `icm connect [harness]` | Connect to a harness; defaults to auto |
| `icm hook install\|uninstall` | Manage optional git post-commit cleanup hook |
| `icm version` | Print the version |
| `icm help` | Show help |

Full details, exit codes, and environment variables are in [CLI Reference](docs/cli-reference.md).

## Platforms and Installation

| OS | Architectures | Binary assets |
|----|---------------|---------------|
| macOS | Intel, Apple Silicon | `icm-darwin-amd64`, `icm-darwin-arm64` |
| Linux | x86_64, arm64 | `icm-linux-amd64`, `icm-linux-arm64` |
| Windows | x86_64, arm64 | `icm-windows-amd64.exe`, `icm-windows-arm64.exe` |

Each release includes `SHA256SUMS`. The binary is static (`CGO_ENABLED=0`) and works without Python or bash. See [Installation](docs/installation.md) and [Operating Systems](docs/operating-systems.md).

```bash
# Check the version
icm version

# Get help
icm help
```

## Testing, CI, and Releases

- `make test` runs unit and integration tests with the race detector.
- Unit tests mock OS features with an in-memory filesystem (`afero`) and assertions (`testify`); both are test-only dependencies.
- Integration tests build the real binary and run it with an empty `PATH` in temp repos.
- `make test-cover` writes `coverage.out` and prints a summary.
- `make docs-check` validates Markdown links, anchors, and the docs index.
- CI runs on Ubuntu, macOS, and Windows, plus a separate race job and cross-compile build.
- Releases are cut from `release/v*` branches (or tags/manual runs) and publish all six binaries with `SHA256SUMS`.

See [TESTING.md](TESTING.md) and [RELEASING.md](RELEASING.md).

## Guardrails

- **Plain files only**: `LESSONS.md` and `icm/*/CONTEXT.md` are the source of truth. No database or MCP server.
- **No clobber**: `init` and `connect` never overwrite existing files; `hook install` refuses foreign hooks.
- **Safe cleanup**: refuses `/`, the Windows root, and your home directory; skips `.git`; removes only known generated artifacts and empty directories.
- **No global edits**: scripts and binary never edit shell profiles or global agent config. Only the optional Claude skill file is written outside the project.
- **No network or keys**: no telemetry, no API calls, no accounts. Graphify refresh is optional and local.
- **Honest reporting**: a lesson is saved or cleanup ran only when the command exits `0`.

## Tech Stack

- **Go 1.22+** with standard library only for the production binary
- **Go `embed`** for bundled rule files and templates
- **Go testing + `afero` + `testify`** for tests
- **Bash + Python 3** for the legacy scripts and optional background loop
- **Graphify (`graphifyy`)** as an optional local graph tool
- **GitHub Actions** for cross-platform CI and release publishing
- **Markdown** documentation under `docs/`

See [Architecture](docs/architecture.md) for components, data flow, and extension points.

## Repository Structure

```text
icm-agent-memory/
├── README.md                  Project overview
├── docs/                      Full documentation (index: docs/README.md)
├── cmd/icm/                   Go CLI source and tests
├── embed.go                   Embedded rule files and templates
├── go.mod, go.sum             Go module
├── AGENTS.md                  Universal agent rules
├── CLAUDE.md                  Claude Code rule file
├── GEMINI.md                  Gemini CLI rule file
├── HARNESSES.md               Per-harness guide
├── SKILL.md                   Skill definition
├── RELEASING.md               Release process
├── TESTING.md                 Test process
├── Makefile                   Build, test, docs-check, and release targets
├── .cursor/rules/             Cursor project rule
├── .github/workflows/         CI and release workflows
├── icm/                       Stage templates
├── graphify/                  Legacy Python helpers
├── git-hooks/                 Optional git hook template
├── install.sh                 Legacy setup script
├── icm-memory.sh              Legacy wrapper
├── icm-guide.sh               Legacy guide script
├── workflow.sh                Demo script
└── graphify-out/              Local generated output (gitignored)
```

## License

MIT License. See [LICENSE](LICENSE).
