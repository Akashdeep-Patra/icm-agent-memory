# icm-agent-memory

[![CI](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/ci.yml)
[![Release](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/release.yml/badge.svg)](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go)](go.mod)

Portable memory, a local knowledge graph, and safe cleanup for coding agents. Keep lessons in plain files inside your repository and share them across sessions, agents, operating systems, and teammates.

![icm-agent-memory overview: terminal memory, local graph, and cleanup for coding agents](docs/assets/hero.jpg)

Works with Claude Code, Cursor, Codex, Gemini CLI, or any agent that reads files or runs commands. Ships as one static Go binary with embedded templates and a built-in graph engine. No external runtime, no database, no MCP server, no API key, no network calls.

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
- [Benchmark Results](#benchmark-results)
- [Testing, CI, and Releases](#testing-ci-and-releases)
- [Guardrails](#guardrails)
- [Tech Stack](#tech-stack)
- [Repository Structure](#repository-structure)
- [License](#license)

## Why icm-agent-memory

AI coding agents forget what they learn between sessions. They also leave stale files behind, and they need a fast way to understand an unfamiliar codebase.

`icm-agent-memory` solves these with plain files and simple commands:

- **Lesson memory**: save what worked and failed, then recall it next session or in another agent.
- **Stage context**: five numbered ICM folders guide work from problem to reflection.
- **Built-in graph**: extract code, docs, notes, and lessons into a queryable graph with an interactive visualization and exports.
- **Safe cleanup**: remove generated artifacts without touching `.git` or source files.
- **Agent portability**: one repository works with many agents and every major OS.
- **Team sharing**: lessons are Markdown files you can commit, review, and merge like code.

## Features

- **One static binary** for macOS, Linux, and Windows on `amd64` and `arm64`.
- **Embedded templates**: rule files, stage context, guides, and license live inside the binary.
- **Built-in Go graph engine**: extraction, clustering, reports, queries, impact analysis, self-contained HTML visualization, and a live local dashboard.
- **Benchmarks**: `icm graph benchmark` measures load, query, traversal, path, impact, clustering, report, HTML, JSON, and save speed; Go benchmarks cover the same paths; `make bench-compare` runs a reproducible comparison against Graphify.
- **Easy install**: Homebrew, Scoop, curl installer, `go install`, or release binaries with SHA-256 verification.
- **Graph exports**: HTML, callflow HTML, SVG, GraphML, Neo4j/FalkorDB Cypher, Markdown wiki, Obsidian vault, and JSON.
- **Graph workflows**: watch mode, work results, reflections, graph merging, and multi-repository global graphs.
- **`icm init`** sets up any repository in one step and never overwrites existing files.
- **Harness detection** from environment variables and parent process names.
- **Per-harness connection** for Claude Code, Cursor, Codex, Gemini CLI, and generic agents.
- **Lesson management** with newline sanitization, duplicate skipping, and a 100-line cap.
- **Automatic memory and cleanup**: `icm/auto.json` with safe defaults, `Lesson:` commit rules, configurable cleanup rules, a local audit log, and a lock file.
- **Guardrailed cleanup** that refuses filesystem roots and your home directory and protects tracked and memory files.
- **Managed git hooks** that run automatic memory and cleanup after commits and update only their marked block.
- **Layered test suite**: unit tests with OS mocks, real-filesystem tests, integration tests against the compiled binary, and a fuzz test.
- **CI and release automation** on Ubuntu, macOS, and Windows, with one-click GitHub Actions releases, version bumps, and checksums.

## Quick Start

Install `icm` with Homebrew, Scoop, winget, Go, the curl installer, a direct GitHub Releases download, or from source:

```bash
# Homebrew (macOS and Linux)
brew install Akashdeep-Patra/tap/icm

# Scoop (Windows)
scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket
scoop install icm

# winget (Windows; available after the winget-pkgs PR #510049 is accepted)
winget install --id AkashdeepPatra.IcmAgentMemory

# Go
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest

# Direct download from GitHub Releases (example: macOS Apple Silicon)
mkdir -p "$HOME/.local/bin"
curl -fL -o "$HOME/.local/bin/icm" \
  https://github.com/Akashdeep-Patra/icm-agent-memory/releases/latest/download/icm-darwin-arm64
curl -fLO https://github.com/Akashdeep-Patra/icm-agent-memory/releases/latest/download/SHA256SUMS
chmod +x "$HOME/.local/bin/icm"
shasum -a 256 "$HOME/.local/bin/icm"   # compare with the matching line in SHA256SUMS

# or with the curl installer (macOS and Linux)
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh

# or from a clone
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
make build          # writes bin/icm
```

For other OSes and architectures, use the asset name from the table in [Platforms and Installation](#platforms-and-installation) with the same `releases/latest/download/<asset>` URL path. On Linux, verify with `sha256sum` instead of `shasum`.

![Quick start terminal session: icm init, doctor, remember, session, and clean](docs/assets/quickstart.jpg)

Then set up any repository:

```bash
cd your-project
icm init --harness auto     # creates ICM folders, rule files, and LESSONS.md
icm doctor                  # checks setup and guardrails
icm session                 # start of session: detect harness, show rules and lessons
```

Build and explore the local knowledge graph:

```bash
icm graph update .          # writes graph.json, GRAPH_REPORT.md, graph.html
open graphify-out/graph.html
icm graph serve .           # live dashboard at http://127.0.0.1:8765
icm graph query "how does authentication work"
icm graph benchmark --iterations 20
```

During work:

```bash
icm remember "Run migrations before integration tests" 03-implementation
icm recall
icm clean
```

Full setup steps for every OS are in [Getting Started](docs/getting-started.md) and [Installation](docs/installation.md).

## What `icm init` Creates

```text
your-project/
├── icm/
│   ├── 01-problem/CONTEXT.md
│   ├── 02-planning/CONTEXT.md
│   ├── 03-implementation/CONTEXT.md
│   ├── 04-testing/CONTEXT.md
│   ├── 05-reflection/CONTEXT.md
│   └── auto.json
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

Existing files are never overwritten. If everything already exists, `icm init` reports that nothing was overwritten. When the folder has a `.git` directory, `init` also installs the managed `post-commit` hook and leaves any foreign hook untouched.

### Automatic memory and cleanup

`icm/auto.json` controls automatic behavior. Defaults capture `Lesson: <text>` lines from the commit message, map them to a stage, skip duplicates, and remove stale artifacts with narrow patterns while protecting `.git`, `icm`, `graphify-out/memory`, and tracked files.

![Automatic memory and cleanup terminal output](docs/assets/automemory.jpg)

```bash
icm auto status
icm auto run --dry-run --json
icm hook install      # manage post-commit hook
icm auto disable      # master switch
```

The `post-commit` hook runs `icm auto run --trigger post-commit` and never fails the commit. Each run writes one JSON line to `graphify-out/auto/audit.log`. See [Automatic Memory and Cleanup](docs/auto.md).

## How It Works

![How icm works: init, session, remember, graph, and clean](docs/assets/workflow.jpg)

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
- `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`
- Empty directories, deepest first

It skips `.git`, refuses `/`, the Windows volume root, and your home directory, and never touches files outside the repo.

### 4. Built-in graph engine

`icm graph update .` scans source code, documentation, notes, and saved lessons and writes:

- `graphify-out/graph.json` - nodes and edges with kinds, files, lines, communities, and confidence labels
- `graphify-out/graph.html` - self-contained interactive visualization
- `graphify-out/GRAPH_REPORT.md` - god nodes, communities, relation counts, and rationale notes

The engine uses the Go standard library: Go AST extraction for Go files, deterministic line and pattern extraction for other languages, headings and links for Markdown, and memory nodes for lessons. Clustering uses deterministic label propagation.

![Local graph dashboard showing communities, filters, and inspector](docs/assets/graphdashboard.jpg)

Query and export the graph:

```bash
icm graph query "where is auth handled" --budget 600
icm graph explain Handler
icm graph path main Handler
icm graph affected Handler --depth 2
icm graph god-nodes
icm graph export svg
icm graph export graphml
icm graph export wiki
```

`icm remember` refreshes `graph.json` best-effort after saving a lesson. Set `ICM_SKIP_GRAPH=1` to disable it. See [Built-in Graph Engine](docs/graphify.md) for all commands and formats.

### 5. Harness detection and connection

`icm init --harness auto`, `icm detect`, and `icm session` check environment variables first, then parent process names up to five levels, and fall back to `unknown`.

- Claude Code → `CLAUDE.md` and `~/.claude/skills/icm-guide/SKILL.md`
- Cursor → `.cursor/rules/icm-agent-memory.mdc` and `AGENTS.md`
- Codex → `AGENTS.md`
- Gemini CLI → `GEMINI.md`
- Any other agent → `AGENTS.md` or pasted instructions

`icm connect <harness>` confirms or installs the matching files. See [Agent Overview](docs/agents/README.md).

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
| [Concepts](docs/concepts.md) | ICM folders, lessons, graph engine, cleanup, harness detection |
| [Automatic Memory and Cleanup](docs/auto.md) | Config, automatic lesson capture, safe cleanup, hooks, audit log |
| [CLI Reference](docs/cli-reference.md) | Every command, argument, exit code, environment variable, and file |
| [Workflows](docs/workflows.md) | Daily use, stage workflow, teams, multiple agents, CI, hooks |
| [Agent Overview](docs/agents/README.md) | Support matrix and auto-detection details |
| [Claude Code](docs/agents/claude-code.md) | `CLAUDE.md` and skill setup |
| [Cursor](docs/agents/cursor.md) | Cursor rules and terminal usage |
| [Codex](docs/agents/codex.md) | `AGENTS.md` and headless usage |
| [Gemini CLI](docs/agents/gemini-cli.md) | `GEMINI.md` setup |
| [Any Other Agent](docs/agents/generic-agents.md) | Generic prompt and integration patterns |
| [Built-in Graph Engine](docs/graphify.md) | Local extraction, queries, clustering, visualization, exports, work memory |
| [Benchmarks](docs/benchmarks.md) | Reproducible Graphify comparison, methodology, results, and optimization evidence |
| [Architecture](docs/architecture.md) | Tech stack, components, data flow, extension points |
| [Security and Privacy](docs/security-privacy.md) | Local-only design, cleanup safety, sensitive lessons |
| [Security Policy](SECURITY.md) | Supported versions and private vulnerability reporting |
| [Comparison](docs/comparison.md) | How this project compares with other memory tools |
| [FAQ](docs/faq.md) | Scope, data, agents, platforms, limits |
| [Troubleshooting](docs/troubleshooting.md) | Fix common setup and runtime issues |
| [Contributing](docs/contributing.md) | Development setup, code style, docs rules, pull requests |
| [Testing](TESTING.md) | Unit, integration, fuzz tests, OS mocks, CI matrix |
| [Releasing](RELEASING.md) | One-click Actions releases, dry runs, tag pushes, checksums, rollback |
| [HARNESSES.md](HARNESSES.md) | Per-harness guide copied into initialized repos |
| [SKILL.md](SKILL.md) | Agent skill format and trigger points |
| [AGENTS.md](AGENTS.md) | Universal agent rules and guardrails |
| [CLAUDE.md](CLAUDE.md) | Rule file for Claude Code |
| [GEMINI.md](GEMINI.md) | Rule file for Gemini CLI |
| [.cursor/rules/icm-agent-memory.mdc](.cursor/rules/icm-agent-memory.mdc) | Rule file for Cursor |
| [LICENSE](LICENSE) | MIT License |

## CLI Quick Reference

| Command | What it does |
|---------|--------------|
| `icm init [--harness auto\|claude\|cursor\|codex\|gemini\|agents]` | Set up a repo; creates only missing files |
| `icm guide` | Run the guided ICM workflow: list stages, save lessons, clean |
| `icm remember "<text>" [stage]` | Save a lesson to `graphify-out/memory/LESSONS.md` |
| `icm recall` | Print all saved lessons |
| `icm session` | Start of session: harness, rule file, recent lessons, stages |
| `icm clean` | Remove stale artifacts safely |
| `icm status` | Show project, harness, built-in graph state, and lesson count |
| `icm doctor` | Check setup and guardrails |
| `icm detect` | Print detected harness or `unknown` |
| `icm connect [harness]` | Connect to a harness; defaults to auto |
| `icm auto run\|status\|enable\|disable` | Automatic lesson capture and safe cleanup from config |
| `icm hook install\|uninstall` | Manage managed git hooks for automatic memory and cleanup |
| `icm graph update [path]` | Build graph.json, GRAPH_REPORT.md, and graph.html |
| `icm graph query "<question>"` | Search and traverse the graph with a token budget |
| `icm graph explain <symbol>` | Show one symbol and its relations |
| `icm graph path <from> <to>` | Find the shortest path between symbols |
| `icm graph affected <symbol>` | Find dependents of a symbol |
| `icm graph god-nodes` | List the most connected symbols |
| `icm graph export <format>` | Export html, callflow-html, svg, graphml, neo4j, falkordb, wiki, obsidian, or json |
| `icm graph cluster-only` | Recompute communities from an existing graph |
| `icm graph watch` | Rebuild the graph when files change |
| `icm graph serve` | Start a live local dashboard and rebuild on file changes |
| `icm graph benchmark` | Measure query, traversal, clustering, and export speed |
| `icm graph merge-graphs` | Merge graph files |
| `icm graph global` | Build or merge a global graph |
| `icm graph status` | Show graph location and counts |
| `icm version` | Print the version |
| `icm help` | Show help |

Full details, exit codes, and environment variables are in [CLI Reference](docs/cli-reference.md).

## Platforms and Installation

| OS | Architectures | Binary assets |
|----|---------------|---------------|
| macOS | Intel, Apple Silicon | `icm-darwin-amd64`, `icm-darwin-arm64` |
| Linux | x86_64, arm64 | `icm-linux-amd64`, `icm-linux-arm64` |
| Windows | x86_64, arm64 | `icm-windows-amd64.exe`, `icm-windows-arm64.exe` |

Install channels:

- **Homebrew** (macOS and Linux): `brew install Akashdeep-Patra/tap/icm`
- **Scoop** (Windows): `scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket` then `scoop install icm`
- **winget** (Windows): `winget install --id AkashdeepPatra.IcmAgentMemory` (available after the winget-pkgs PR #510049 is accepted)
- **Go**: `go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest`
- **Direct release download**: fetch `https://github.com/Akashdeep-Patra/icm-agent-memory/releases/latest/download/<asset>` for your asset from the table above, make it executable, and put it on your PATH
- **Curl installer** (macOS and Linux): `curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh`

Each release includes `SHA256SUMS`. Verify direct downloads against it. The binary is static (`CGO_ENABLED=0`) and has no runtime dependencies. See [Installation](docs/installation.md) and [Operating Systems](docs/operating-systems.md).

```bash
# Check the version
icm version

# Get help
icm help
icm graph help
```

## Benchmark Results

`make bench-compare` runs `icm` and the open-source Graphify CLI on the same generated 64-package Go corpus, with warm-up runs and median wall-clock times for each complete CLI command. Results on 2026-12-17, Apple M1 (8 CPUs), macOS 14.5, Graphify 0.9.130:

![icm vs Graphify benchmark comparison](docs/assets/benchmarks.jpg)

| Workload | Graphify median (ms) | icm median (ms) | Speedup (Graphify / icm) |
|---|---:|---:|---:|
| `ingest` | 741.402 | 25.958 | 28.56x |
| `query-keyword` | 132.377 | 12.238 | 10.82x |
| `query-natural` | 138.687 | 11.965 | 11.59x |
| `query-dfs` | 132.756 | 12.242 | 10.84x |
| `explain` | 129.318 | 11.029 | 11.72x |
| `path` | 132.535 | 11.421 | 11.60x |
| `affected` | 128.305 | 10.973 | 11.69x |
| `god-nodes` | 140.198 | 11.310 | 12.40x |

`icm` was faster on every workload. See [Benchmarks](docs/benchmarks.md) for the corpus, methodology, scope limits, saved results, and internal engine before/after numbers. Rerun with:

```bash
make bench-compare
```

## Testing, CI, and Releases

- `make test` runs unit and integration tests with the race detector.
- Unit tests mock OS features with an in-memory filesystem (`afero`) and assertions (`testify`); both are test-only dependencies.
- Integration tests build the real binary and run it with an empty `PATH` in temp repos.
- `make test-cover` writes `coverage.out` and prints a summary.
- `make docs-check` validates Markdown links, anchors, and the docs index.
- CI runs on Ubuntu, macOS, and Windows, plus a separate race job and cross-compile build.
- Releases run from the Actions tab in one click (choose patch, minor, or major), or from a `v*` tag. They publish all six binaries with `SHA256SUMS`.

See [TESTING.md](TESTING.md) and [RELEASING.md](RELEASING.md).

## Guardrails

- **Plain files only**: `LESSONS.md`, `icm/*/CONTEXT.md`, and `graph.json` are the source of truth. No database or MCP server.
- **No clobber**: `init` and `connect` never overwrite existing files; `hook install` refuses foreign hooks.
- **Safe cleanup**: refuses `/`, the Windows root, and your home directory; skips `.git`, `icm`, `graphify-out/memory`, and tracked files; removes only known generated artifacts and empty directories.
- **Automatic mode**: `icm/auto.json` defaults are safe; `ICM_AUTO=0` disables automatic runs; hooks never block commits.
- **No global edits**: the binary never edits shell profiles or global agent config. Only the optional Claude skill file is written outside the project.
- **No network or keys**: no telemetry, no API calls, no accounts. The graph engine runs locally.
- **Honest reporting**: a lesson is saved, cleanup ran, or a graph was built only when the command exits `0`.

## Tech Stack

- **Go 1.26+** with standard library only for the production binary
- **Go `embed`** for bundled rule files and templates
- **Go `go/parser` and `go/ast`** for source extraction
- **Go testing + `afero` + `testify`** for tests
- **GitHub Actions** for cross-platform CI and release publishing
- **Markdown** documentation under `docs/`

See [Architecture](docs/architecture.md) for components, data flow, and extension points.

## Repository Structure

```text
icm-agent-memory/
├── README.md                  Project overview
├── docs/                      Full documentation (index: docs/README.md)
├── docs/assets/               Screenshots and visual assets
├── cmd/icm/                   Go CLI, graph engine source, and tests
├── tools/graphbench/          Reproducible Graphify comparison harness
├── install.sh                 Curl installer for GitHub Release binaries
├── packaging/                 Package manager notes and output
├── tools/packagegen/          Generates Homebrew, Scoop, and winget manifests
├── embed.go                   Embedded rule files and templates
├── go.mod, go.sum             Go module
├── AGENTS.md                  Universal agent rules
├── CLAUDE.md                  Claude Code rule file
├── GEMINI.md                  Gemini CLI rule file
├── HARNESSES.md               Per-harness guide
├── SKILL.md                   Skill definition
├── RELEASING.md               Release process
├── TESTING.md                 Test process
├── Makefile                   Build, test, graph, docs-check, and release targets
├── .cursor/rules/             Cursor project rule
├── .github/workflows/         CI and release workflows
├── icm/                       Stage templates
└── graphify-out/              Local generated output (gitignored)
```

## License

MIT License. See [LICENSE](LICENSE).
