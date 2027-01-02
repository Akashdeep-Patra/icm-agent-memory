<div align="center">

<img src="docs/brand/banner.png" width="100%" alt="ICM — agent memory that lives in your repo" />

**Portable memory, a local code graph, and safe cleanup for coding agents.**

Lessons, stage context, and graph data live in plain files inside your repository, so every session, agent, operating system, and teammate sees the same context.

<br/>

<a href="https://github.com/Akashdeep-Patra/icm-agent-memory/releases?q=v&expanded=true"><img alt="Latest CLI release" src="https://img.shields.io/github/v/release/Akashdeep-Patra/icm-agent-memory?filter=v%2A&display_name=tag&label=CLI&labelColor=1f1d1a&color=b0563a&style=for-the-badge" /></a>
<a href="https://github.com/Akashdeep-Patra/icm-agent-memory/releases?q=extension-v&expanded=true"><img alt="Latest extension release" src="https://img.shields.io/github/v/release/Akashdeep-Patra/icm-agent-memory?filter=extension-v%2A&display_name=tag&label=VS%20Code&labelColor=1f1d1a&color=b0563a&style=for-the-badge" /></a>
<a href="https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory"><img alt="Install from VS Code Marketplace" src="https://img.shields.io/badge/Marketplace-Install-b0563a?style=for-the-badge&labelColor=1f1d1a" /></a>
<a href="https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory"><img alt="Open VSX version" src="https://img.shields.io/open-vsx/v/AkashdeepPatra/icm-agent-memory?style=for-the-badge&labelColor=1f1d1a&color=b0563a" /></a>
<a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/LICENSE-MIT-b0563a?style=for-the-badge&labelColor=1f1d1a" /></a>
<a href="https://github.com/Akashdeep-Patra/icm-agent-memory/issues"><img alt="PRs welcome" src="https://img.shields.io/badge/PRs-WELCOME-b0563a?style=for-the-badge&labelColor=1f1d1a" /></a>
<a href="https://mcpservers.org/servers/akashdeep-patra/icm-agent-memory"><img alt="Listed on mcpservers.org" src="https://mcpservers.org/badge.svg" /></a>

<br/>

<img alt="Go 1.26+" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go&logoColor=white" />
<img alt="Platform" src="https://img.shields.io/badge/Platform-macOS%20%7C%20Linux%20%7C%20Windows-b0563a?style=flat-square" />
<img alt="Single binary" src="https://img.shields.io/badge/Binary-single%20static-1f1d1a?style=flat-square" />

</div>

<img src="docs/assets/hero.jpg" alt="ICM: agent memory, local code graph, and cleanup for coding agents" width="100%" />

---

One static Go binary with embedded templates and a built-in graph engine. No database, no API key, no network calls. Use it from the terminal with the `icm` CLI, or inside VS Code, Cursor, Windsurf, VSCodium, and other VS Code based editors with the **ICM Agent Memory** extension. An optional `icm mcp` command serves the same files over local stdio MCP.

## See it in action

[![Play the ICM promo video](marketing/poster.jpg)](marketing/icm-promo.mp4)

Watch the 96-second promo above, or play [`marketing/icm-promo.mp4`](marketing/icm-promo.mp4). Captions are in [`marketing/icm-promo.srt`](marketing/icm-promo.srt).

| Remember and recall from the CLI | Connect your agents over MCP |
|---|---|
| ![icm remember and icm recall in the terminal](marketing/demo.gif) | ![MCP tab connects Claude Code, Cursor, Codex, Gemini CLI, and VS Code to the ICM MCP server](marketing/mcp.gif) |

More media and post text are in the [media kit](marketing/README.md).

## Features

- **Plain-file memory**: `icm remember` appends a one-line lesson to `graphify-out/memory/LESSONS.md`; `icm session` and `icm recall` read it back. `icm recall --query` ranks matching lessons inside a token budget.
- **Project and global memory**: keep repo lessons in the repo and lasting preferences in `~/.icm/memory/LESSONS.md` with `--global`. Records carry a kind, topic, source, links, and history. See [Memory, Scopes, and Markdown Format](docs/memory-format.md).
- **Local conflict checks**: `icm memory check` flags opposite advice, version and setting mismatches, duplicates, and failed-approach warnings with local rules only. Nothing is auto-deleted.
- **Handoffs**: `icm handoff` and MCP handoff tools pass unfinished work with Goal, Done, Blockers, Decisions, and Verify sections.
- **Local workspace UI**: `icm ui` serves a React workspace on `127.0.0.1` for memory, conflicts, handoffs, stages, knowledge topics, graph, skills, sessions, AI summaries, and health. See [Local Workspace UI](docs/workspace.md).
- **Optional AI summaries and capture**: `icm ai setup` turns on opt-in session summaries with your own provider. It is off by default, keys come only from environment variables, proposals wait for approval, and every batch can be undone. `icm ai hook install` adds an opt-in capture hook. See [AI Summaries and Memory Proposals](docs/ai-integration.md).
- **Skills inventory**: `icm skills list|show|diff|sync` reads installed skills and copies one only with an explicit `--write`.
- **Five stage folders**: `icm/01-problem` through `icm/05-reflection` guide work from goal to reflection.
- **Built-in graph engine**: index code, docs, notes, and lessons; query, explain, trace impact, cluster, and export without an external tool.
- **Automatic mode and safe cleanup**: capture `Lesson:` commit trailers and clean stale artifacts after each commit, with a local audit log. Cleanup removes only configured artifacts and protects `.git`, memory files, and dangerous paths.
- **Health checks and repair**: `icm doctor` reports stale or broken state; `icm doctor --fix` repairs safe items. `icm metrics` shows local value counts without code or lesson text.
- **Any agent**: Claude Code, Cursor, Codex, Gemini CLI, or any tool that reads files or runs shell commands.
- **Optional MCP server**: `icm mcp` exposes memory, graph, handoffs, stages, sessions, and AI tools over local stdio. Core commands never need it. See [MCP Tools](docs/mcp-tools.md).
- **VS Code extension**: sidebar for stages, lessons, search, and the graph; one-click setup; an MCP tab; and every CLI command in one place.
- **Every major OS**: macOS, Linux, and Windows on `amd64` and `arm64`.

## Install

There are two products in this repository. They have separate versions and release tags, and you can install either one on its own:

| Product | Installs | Version tag | Release workflow |
|---------|----------|-------------|------------------|
| **`icm` CLI** | `icm` binary, agent rule files, graph engine | `vX.Y.Z` | `release.yml` |
| **ICM Agent Memory extension** | Sidebar, graph panel, MCP controls, editor commands | `extension-vX.Y.Z` | `extension-publish.yml` |

The extension calls the CLI. Platform VSIX files bundle the CLI; the general VSIX finds an installed `icm`, or asks once per trusted workspace to download the CLI and set up the repository.

### CLI

```bash
# macOS and Linux
brew install Akashdeep-Patra/tap/icm
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh

# Windows
scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket
scoop install icm
winget install --id AkashdeepPatra.IcmAgentMemory   # after winget-pkgs PR #510049 is accepted

# Any OS with Go 1.26 or newer
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

Install the agent skill into your agent:

```bash
npx skills add Akashdeep-Patra/icm-agent-memory
```

Direct binaries, checksum checks, source builds, and uninstall steps are in [Installation](docs/installation.md). CLI releases use `vX.Y.Z` tags. The curl installer picks the newest stable `vX.Y.Z` release and skips extension releases.

### VS Code extension

Install **ICM Agent Memory** from the [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory) or [Open VSX](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory), or run:

```bash
code --install-extension AkashdeepPatra.icm-agent-memory      # VS Code
cursor --install-extension AkashdeepPatra.icm-agent-memory    # Cursor
```

Open VSX feeds Cursor, Windsurf, VSCodium, and other VS Code based editors. See [Platform VSIX files](editors/vscode/README.md#install) when you want the CLI bundled in the extension. The extension does not support Restricted Mode, because it runs the CLI against repository files.

## VS Code extension

The extension is the human-side view of ICM. Agents keep using the CLI or the local MCP server; the extension gives you one place to see state and control setup.

| Stages and setup | Lessons |
|---|---|
| ![ICM sidebar with setup health and five stages](docs/assets/extension-stages.png) | ![Lessons tab with lesson form, search, and pinned lessons](docs/assets/extension-lessons.png) |
| **Tools** | **MCP control** |
| ![Tools tab with grouped ICM commands and run buttons](docs/assets/extension-tools.png) | ![MCP tab with server test, editor connection, and project configs](docs/assets/extension-mcp.png) |

![ICM Graph panel with the local graph open next to the sidebar](docs/assets/extension-graph.png)

| Light theme: stages | Light theme: graph |
|---|---|
| ![ICM sidebar in a light VS Code theme](docs/assets/extension-stages-light.png) | ![Graph panel in a light VS Code theme](docs/assets/extension-graph-light.png) |

- **Guided setup, stages, and lessons**: install the CLI, initialize the repo, connect an agent, run `icm doctor`, see the five stages, save and search lessons, and jump to `LESSONS.md`.
- **Graph inside the editor**: open the snapshot or live graph, explain a symbol, or show its impact. The dashboard follows the system or editor light and dark theme.
- **Status bar and terminal help**: see setup health, lesson count, and graph age. A failed terminal command offers to save a lesson; it never saves without your click.
- **Every `icm` command**: a Tools tab covers session, recall, guide, clean, status, doctor, detect, init, connect, graph, auto, hooks, MCP info, and version.
- **MCP control**: plan, preview, apply, undo, test, repair, and remove connections for VS Code/Copilot, Cursor, Claude Code, Gemini CLI, Codex, and shared rule files. Writes preserve JSONC comments and key order.

Extension `0.9.0` is tested with CLI `v1.9.0` and works with any CLI `v1.3.3` or newer. MCP features need CLI `1.3.3` or newer (`icm mcp`). Connection Test and Repair with a pinned workspace need CLI `v1.6.0` or newer. See the [extension guide](editors/vscode/README.md), [changelog](editors/vscode/CHANGELOG.md), and [release process](RELEASING.md#vs-code-extension-releases).

## Quick start

```bash
cd your-project
icm init --harness auto     # create stage folders, rule files, LESSONS.md, auto.json
icm doctor                  # check setup, guardrails, and health
icm session                 # load harness, rule file, health, lessons, and stages
icm remember "Run migrations before integration tests" 03-implementation
icm remember --global --kind preference "Prefer small commits"
icm memory check            # find conflicts with local rules
icm handoff create --goal "Finish the release notes"
icm ui                      # local workspace at http://127.0.0.1:8765
icm clean                   # remove stale artifacts
```

![Quick start: icm init, doctor, remember, session, and clean](docs/assets/quickstart.jpg)

Build and explore the local graph:

```bash
icm graph update .          # writes graph.json, GRAPH_REPORT.md, graph.html
open graphify-out/graph.html
icm graph serve .           # live dashboard at http://127.0.0.1:8765
icm graph query "where is authentication handled"
```

## What `icm init` creates

```text
your-project/
├── icm/
│   ├── 01-problem/CONTEXT.md
│   ├── 02-planning/CONTEXT.md
│   ├── 03-implementation/CONTEXT.md
│   ├── 04-testing/CONTEXT.md
│   ├── 05-reflection/CONTEXT.md
│   └── auto.json
├── graphify-out/memory/LESSONS.md
├── AGENTS.md
├── ICM_RULES.md
├── CLAUDE.md
├── GEMINI.md
├── SKILL.md
├── HARNESSES.md
├── .cursor/rules/icm-agent-memory.mdc
└── .github/copilot-instructions.md
```

Existing files are never overwritten. If the folder or a parent already has ICM stage files or `ICM_RULES.md`, `init` prints the existing root and creates nothing; use `--force` to add missing files. `init` never installs git hooks. In a git repository it prints a reminder to run `icm hook install` after review.

## How it works

![How icm works: init, session, remember, graph, and clean](docs/assets/workflow.jpg)

- **Stage folders**: each of the five folders holds a `CONTEXT.md`. Agents read them in order and update them as work moves from problem to reflection.
- **Lessons**: `icm remember` appends a line like `- [2026-12-16 10:30:00] [03-implementation] Run migrations before integration tests` to `LESSONS.md`. The file is capped by `memory.max_lines` (default 100 lines). Trimming keeps the first two header lines plus the highest-scoring lessons (`[pinned]` adds 1000; important phrases add 10). Use `icm recall --query "task words" --budget 150` for ranked matches. See [Automatic Memory and Cleanup](docs/auto.md).
- **Built-in graph engine**: `icm graph update .` scans code, docs, notes, and lessons, then writes `graphify-out/graph.json`, `GRAPH_REPORT.md`, and `graph.html`. Queries rank code above tests and docs, and `--budget` counts the complete output. See [Built-in Graph Engine](docs/graphify.md).
- **Health, repair, and metrics**: `icm doctor` checks setup health and prints a fix for each warning. `icm doctor --fix` creates missing baseline files and rebuilds a stale or polluted graph. `icm metrics` stores local aggregate counts with no code or lesson text. See [CLI Reference](docs/cli-reference.md).
- **Safe cleanup**: `icm clean` and `icm auto run` remove only artifacts selected by `cleanup.patterns` in `icm/auto.json`, skip `.git` and tracked files, and refuse `/`, the Windows root, and your home directory.
- **Automatic memory**: the `post-commit` hook runs `icm auto run --trigger post-commit`, captures lines matching `memory.patterns` (default: `Lesson: <text>`), cleans configured artifacts, and writes one bounded audit line to `graphify-out/auto/audit.log`. It never fails a commit. See [Automatic Memory and Cleanup](docs/auto.md).

![Automatic memory and cleanup terminal output](docs/assets/automemory.jpg)

```bash
icm auto status
icm auto run --dry-run --json
icm hook install
icm auto disable
```

### Supported agents

| Agent | Rule file it reads | Connect command |
|-------|--------------------|-----------------|
| [Claude Code](docs/agents/claude-code.md) | `CLAUDE.md`, optional `~/.claude/skills/icm-guide/SKILL.md` | `icm connect claude` (add `--with-global` for the skill) |
| [Cursor](docs/agents/cursor.md) | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | `icm connect cursor` |
| [Codex](docs/agents/codex.md) | `AGENTS.md` | `icm connect codex` |
| [Gemini CLI](docs/agents/gemini-cli.md) | `GEMINI.md` | `icm connect gemini` |
| [VS Code](docs/agents/vscode.md) | `.github/copilot-instructions.md`, `AGENTS.md` | `icm connect vscode` |
| [Any other agent](docs/agents/generic-agents.md) | `AGENTS.md` or pasted instructions | `icm connect agents` |

No plugin or API key is needed. `icm mcp` is optional. Both the CLI and the extension read the same adapter registry in `agents.json`.

## CLI quick reference

| Command | Purpose |
|---------|---------|
| `icm init [--harness auto\|claude\|cursor\|codex\|gemini\|vscode\|agents] [--force]` | Set up a repo; creates only missing files |
| `icm session` / `icm recall` | Show session context / read or rank lessons |
| `icm remember [--pin] "<text>" [stage]` | Save a lesson |
| `icm memory list\|show\|edit\|pin\|archive\|restore\|history\|link\|merge\|check\|review` | Manage records and conflicts |
| `icm handoff` / `icm skills` / `icm knowledge` / `icm ui` | Handoffs, skills, topics, and the local workspace UI |
| `icm mcp [--root <workspace>]` | Optional local MCP server on stdio; no network |
| `icm status` / `icm doctor [--fix\|--json\|--strict]` / `icm metrics` | Show state, check and repair health, show local value counts |
| `icm detect` / `icm connect [harness] [--with-global]` | Detect or connect an agent harness |
| `icm auto run\|status\|enable\|disable` / `icm hook install\|uninstall` | Automatic memory and cleanup; git hooks |
| `icm ai status\|setup\|enable\|disable\|test\|queue\|approve\|reject\|undo\|run\|capture\|list\|drain\|adapters\|import\|hook`, `icm capture` | Optional AI summaries, proposals, and session capture (off by default) |
| `icm graph update\|query\|explain\|path\|affected\|god-nodes\|export\|serve\|watch\|benchmark\|status` | Built-in graph engine |
| `icm check-update` / `icm version` / `icm help` | Update check, version, and usage |

Full syntax, flags, exit codes, environment variables, and output files are in [CLI Reference](docs/cli-reference.md).

## Benchmarks

`make bench-compare` runs `icm` and the Graphify CLI on the same 64-package Go corpus in code-only mode. On 2026-12-17 (Apple M1, macOS 14.5, Graphify 0.9.130), `icm` was faster on all 8 workloads, by 10.8× to 28.6×. Cold ingest took 26 ms against 741 ms.

![icm vs Graphify benchmark comparison](docs/assets/benchmarks.jpg)

See [Benchmarks](docs/benchmarks.md) for methodology, scope limits, and saved results.

## Documentation

Start at the [documentation index](docs/README.md).

| Guide | What it covers |
|-------|----------------|
| [Getting Started](docs/getting-started.md) | First setup in one repository |
| [Installation](docs/installation.md) | Package managers, release binaries, checksums, Go install, upgrades |
| [Concepts](docs/concepts.md) | Stage folders, lessons, graph engine, cleanup, harness detection |
| [Memory, Scopes, and Markdown Format](docs/memory-format.md) | Scopes, tags, links, history, conflicts, handoffs, skills |
| [AI Summaries and Memory Proposals](docs/ai-integration.md) | Opt-in AI capture, providers, proposals, privacy |
| [MCP Tools](docs/mcp-tools.md) | MCP tools, resources, arguments, safety |
| [Local Workspace UI](docs/workspace.md) | `icm ui`, views, API, loopback safety |
| [Built-in Graph Engine](docs/graphify.md) | Extraction, queries, dashboard, clustering, exports |
| [Automatic Memory and Cleanup](docs/auto.md) | Config, rules, hooks, audit log |
| [CLI Reference](docs/cli-reference.md) | Commands, flags, exit codes, variables, files |
| [Workflows](docs/workflows.md) | Daily loop, teams, multiple agents, CI, hooks |
| [VS Code Extension](editors/vscode/README.md) | Install, sidebar, MCP tab, commands, settings |
| [Extension Changelog](editors/vscode/CHANGELOG.md) | Extension releases and changes |
| [Project Management](docs/project-management.md) | Scope, versioning, labels, PR flow, release checklists |
| [Comparison](docs/comparison.md) | How this project compares with other tools |
| [Architecture](docs/architecture.md) | Components, data flow, extension points |
| [Security and Privacy](docs/security-privacy.md) | Local-only design, cleanup safety, sensitive data |
| [FAQ](docs/faq.md) | Scope, data, agents, platforms, limits |
| [Troubleshooting](docs/troubleshooting.md) | Fix common setup and runtime issues |
| [Contributing](docs/contributing.md) | Development, tests, docs rules, pull requests |
| [Testing](TESTING.md) / [Releasing](RELEASING.md) | Test layers and release process |

## Development

```bash
make build          # bin/icm for this OS
make test           # unit and integration tests with race detector
make vet            # go vet ./...
make docs-check     # Markdown links, anchors, and docs index
make bench-compare  # reproducible comparison against Graphify
```

CI runs on Ubuntu, macOS, and Windows with a separate race job and cross-compile check. CLI releases publish six static binaries and `SHA256SUMS`. Extension releases publish seven VSIX files to the Marketplace, Open VSX, and a GitHub Release. See [Releasing](RELEASING.md) for both workflows.

## License

MIT. See [LICENSE](LICENSE). See [PRIVACY.md](PRIVACY.md) for the privacy policy.
