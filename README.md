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

One static Go binary with embedded templates and a built-in graph engine. No database, no API key, no network calls. Use it from the terminal with the `icm` CLI, or from VS Code, Cursor, Windsurf, VSCodium, and other VS Code based editors with the **ICM Agent Memory** extension. An optional `icm mcp` command serves the same files over local stdio MCP.

## See it in action

[![Play the ICM promo video](marketing/poster.jpg)](marketing/icm-promo.mp4)

Watch the 96-second promo above, or play [`marketing/icm-promo.mp4`](marketing/icm-promo.mp4). Captions are in [`marketing/icm-promo.srt`](marketing/icm-promo.srt).

| Remember and recall from the CLI | Connect your agents over MCP |
|---|---|
| ![icm remember and icm recall in the terminal](marketing/demo.gif) | ![MCP tab connects Claude Code, Cursor, Codex, Gemini CLI, and VS Code to the ICM MCP server](marketing/mcp.gif) |

More media, embed snippets, and post text are in the [media kit](marketing/README.md).

## Features

- **Plain-file memory**: `icm remember` appends a one-line lesson to `graphify-out/memory/LESSONS.md`; `icm session` and `icm recall` read it back. `icm recall --query` ranks matching lessons inside a token budget.
- **Project and global memory**: keep repo lessons in the repo, and lasting preferences in `~/.icm/memory/LESSONS.md` with `--global`. Records can carry a kind (`decision`, `fact`, `preference`, `failed`, `question`), a topic, a source, links, and a full change history in `HISTORY.md`. See [Memory, Scopes, and Markdown Format](docs/memory-format.md).
- **Local conflict checks**: `icm memory check` flags opposite advice, different versions, setting mismatches, duplicates, and failed-approach warnings with local rules only. A person or an agent resolves each flag; nothing is auto-deleted.
- **Handoffs**: `icm handoff` and MCP handoff tools pass unfinished work to another agent with Goal, Done, Blockers, Decisions, and Verify sections.
- **Local workspace UI**: `icm ui` serves a React workspace on `127.0.0.1` for memory, conflicts, handoffs, stages, knowledge topics, graph, skills, sessions, AI summaries, and health. The VS Code command **Open Workspace** shows the same UI in a panel. See [Local Workspace UI](docs/workspace.md).
- **Optional AI summaries**: `icm ai setup` turns on opt-in session summaries with your own provider (Claude Code, Codex, Anthropic, OpenAI, Google, or a local command). It is off by default, keys come only from environment variables, proposals wait for approval, and every batch can be undone. See [AI Summaries and Memory Proposals](docs/ai-integration.md).
- **Skills inventory**: `icm skills list|show|diff|sync` reads installed skills across Claude Code, Codex, and `.agents` folders and copies one only with an explicit `--write`.
- **Five stage folders**: `icm/01-problem` through `icm/05-reflection` guide work from goal to reflection.
- **Built-in graph engine**: index code, docs, notes, and lessons; query, explain, trace impact, cluster, and export without an external tool. Queries respect token budgets, rank code over tests and docs, and skip ignored or generated files.
- **Local dashboard**: `icm graph serve .` opens a live browser view with search, filters, and a node inspector.
- **Automatic mode**: capture `Lesson:` commit trailers and clean stale artifacts after each commit, with a local audit log.
- **Safe cleanup**: removes only artifacts selected by config; protects `.git`, memory files, and dangerous paths, and skips tracked files when `git` works.
- **Health checks and repair**: `icm doctor` reports stale, polluted, or mismatched graph state, placeholder lessons, and untouched stage templates. `icm doctor --fix` repairs safe items. `icm metrics` shows local value counts without code or lesson text.
- **Any agent**: Claude Code, Cursor, Codex, Gemini CLI, or any tool that reads files or runs shell commands.
- **Optional MCP server**: `icm mcp` exposes recall, remember, graph query, memory search/save/link/history/review, handoffs, stages, graph actions, and session briefs as local MCP tools over stdio, plus read-only resources. Core commands never need it. See [MCP Tools](docs/mcp-tools.md).
- **VS Code extension**: sidebar for stages, lessons, search, and the graph; one-click setup; a MCP tab; and every CLI command in one place. Works in VS Code and other VS Code based editors.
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

Install the agent skill into your agent (Claude Code, Cursor, Codex, and others):

```bash
npx skills add Akashdeep-Patra/icm-agent-memory
```

Direct binaries for every platform, checksum checks, source builds, and uninstall steps are in [Installation](docs/installation.md). CLI releases use `vX.Y.Z` tags. The curl installer picks the newest stable `vX.Y.Z` release and skips extension releases.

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

- **Guided setup**: install the CLI, initialize the repository, connect an agent, and run `icm doctor` from the sidebar.
- **Stages and lessons**: see the five stages and the active one, save a lesson with a stage and pin, search lessons, and jump to the exact line in `LESSONS.md`. Right-click selected code to save it as a lesson. Running **Session brief** shows a spinner on the button and the result below it.
- **Graph inside the editor**: open the graph snapshot or live view, explain a symbol, or show its impact. The graph dashboard uses the same theme and follows the system or editor light and dark mode.
- **Custom theme and components**: a warm paper and ink palette with a clay accent, system fonts, and flat hairline surfaces. It follows VS Code light, dark, and high-contrast themes and uses no gradients.
- **Status bar and terminal help**: see setup health, lesson count, and graph age. When a terminal command fails and shell integration is active, the extension offers to save a lesson; it never saves without your click.
- **Every `icm` command**: a Tools tab covers session, recall, guide, clean, status, doctor, detect, init, connect, graph, auto, hooks, MCP info, and version.
- **MCP control**: one connection registry for VS Code/Copilot, Cursor, Claude Code, Gemini CLI, Codex, and shared rule files. States are honest: Available, Configured — not tested, Verified, Needs attention, Removed, and Not present. Evidence comes from env vars, installed extensions, and user config folders, never from files ICM writes. **Connect agents** shows a plan with checkboxes, files, and diffs; writes preserve JSONC comments and key order, use a workspace lock with conflict checks, and can be undone. Each agent row has Test (runs its real config command with `icm mcp --root <workspace>`, initialize, tools, recall, version, root, latency), Open file, Repair, and Remove. VS Code uses the editor provider by default; `.vscode/mcp.json` is an explicit opt-in and duplicates show Needs attention. Claude's global skill is opt-in, and a custom file is never overwritten. Codex gets a copyable snippet; the extension does not edit `~/.codex/config.toml`.

Extension `0.9.0` is tested with CLI `v1.9.0` and works with any CLI `v1.3.3` or newer. MCP features need CLI `1.3.3` or newer (`icm mcp`). Connection Test and Repair with a pinned workspace need CLI `v1.6.0` or newer. See the [extension guide](editors/vscode/README.md), [changelog](editors/vscode/CHANGELOG.md), and [release process](RELEASING.md#vs-code-extension-releases).

## Quick start

```bash
cd your-project
icm init --harness auto     # create stage folders, rule files, LESSONS.md, auto.json
icm doctor                  # check setup, guardrails, and health
icm doctor --fix            # repair safe health issues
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

Existing files are never overwritten. If the folder or a parent already has ICM stage files or `ICM_RULES.md`, `init` prints the existing root and creates nothing; use `--force` to add missing files. In a git repository, `init` also installs the managed `post-commit` hook, does not rewrite an unchanged hook, and leaves any foreign hook untouched.

## How it works

![How icm works: init, session, remember, graph, and clean](docs/assets/workflow.jpg)

### Stage folders

| Folder | Stage | Purpose |
|--------|-------|---------|
| `icm/01-problem/` | Problem | Goal, constraints, starting point |
| `icm/02-planning/` | Planning | Approach, steps, trade-offs |
| `icm/03-implementation/` | Implementation | Code structure and decisions |
| `icm/04-testing/` | Testing | Test strategy and verification |
| `icm/05-reflection/` | Reflection | What worked, improvements, lessons learned |

Each folder holds a `CONTEXT.md` file. Agents read the files in order and update them as the project changes.

### Lessons

```text
# Lessons Learned

- [2026-12-16 10:30:00] [03-implementation] Run migrations before integration tests
```

`icm remember` rejects empty text, replaces newlines with spaces, and skips an identical formatted line (same timestamp, stage, and text). The file is capped by `memory.max_lines` from `icm/auto.json` (default 100 lines total, including two header lines). Trimming keeps the first two header lines plus the highest-scoring lesson lines, using a deterministic local rule score (`[pinned]` adds 1000; important phrases add 10 each; equal scores keep newer lessons). Use `icm remember --pin` to mark critical lessons. Automatic capture skips any existing lesson text regardless of timestamp and uses the same cap. All lesson writers serialize through `graphify-out/memory/LESSONS.lock`. The file is plain Markdown: read it, diff it, or commit it to share with your team. Use `icm recall --query "task words" --budget 150` to get ranked matches inside a token budget. Placeholder and test lessons are skipped during ranked recall. `icm doctor` warns when lessons look stale or like placeholders.

### Built-in graph engine

`icm graph update .` scans source code, documentation, notes, and lessons, then writes:

| File | Contents |
|------|----------|
| `graphify-out/graph.json` | Nodes, edges, communities, and locations |
| `graphify-out/GRAPH_REPORT.md` | God nodes, communities, and relation counts |
| `graphify-out/graph.html` | Self-contained interactive visualization |

![Local graph dashboard with communities, filters, and node inspector](docs/assets/graphdashboard.jpg)

```bash
icm graph query "where is auth handled" --budget 600
icm graph explain Handler
icm graph path main Handler
icm graph affected Handler --depth 2
icm graph export svg
```

`icm graph update .` skips paths matched by root and nested `.gitignore` files and common build folders. `icm graph query` ranks production code above tests, docs, modules, and generated paths. `--budget` counts the complete output, including the header and edge lines. Add `--json` for machine-readable results.

`icm remember` also refreshes `graph.json` best-effort after saving a lesson. Set `ICM_SKIP_GRAPH=1` to disable that. `icm auto run` refreshes `graph.json` once after new lessons are saved and reports a refresh failure as an error. Only `graph.json` is refreshed; run `icm graph update .` for clustering, the report, and HTML. See [Built-in Graph Engine](docs/graphify.md).

### Health, repair, and metrics

`icm doctor` checks core setup and reports health warnings for a stale graph, a graph built for another folder, a polluted graph with ignored or generated nodes, missing graph outputs, stale or placeholder lessons, and untouched stage templates. It prints the fix for each issue. `icm doctor --fix` creates missing baseline files and rebuilds a missing, stale, or polluted graph. It never overwrites existing lessons or edited stage context. `--json` prints machine-readable results, and `--strict` exits `1` when warnings remain for CI.

`icm metrics` shows local usage and value counts: query hits, average output tokens, recall size, memory counts, graph health, and audit totals. Counts are stored in `graphify-out/metrics.json`. `--export PATH` writes aggregate JSON with no code, paths, query text, or lesson text. Set `ICM_NO_METRICS=1` to disable metrics writes. See [CLI Reference](docs/cli-reference.md).

### Safe cleanup

`icm clean` and `icm auto run` remove only artifacts selected by `cleanup.patterns` in `icm/auto.json`, plus empty directories when `remove_empty_dirs` is true. When `cleanup.enabled` is false, they remove nothing and `icm clean` prints a disabled message. If config is missing or has no patterns, the defaults are `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, and `.DS_Store`. They refuse `/`, the Windows root, and your home directory, skip `.git`, and skip tracked files when `git ls-files` works; inside a git repository, a failure to read the tracked-file list is reported and exits `1`.

### Automatic memory and cleanup

`icm/auto.json` controls automatic behavior with safe defaults. The `post-commit` hook runs `icm auto run --trigger post-commit`, captures commit-message lines matching explicit configured patterns (default: `Lesson: <text>`), cleans artifacts selected by configured cleanup patterns, adds one bounded JSON line to `graphify-out/auto/audit.log`, and never fails a commit. Auto capture is rule-based: it does not use a semantic model, summarize, or edit stage documentation. It trims lessons only through the `memory.max_lines` cap, using the local rule score and `[pinned]` marker. Audit entries are compacted to stay within 256 KiB.

![Automatic memory and cleanup terminal output](docs/assets/automemory.jpg)

```bash
icm auto status
icm auto run --dry-run --json
icm hook install
icm auto disable
```

See [Automatic Memory and Cleanup](docs/auto.md).

### Supported agents

| Agent | Rule file it reads | Connect command |
|-------|--------------------|-----------------|
| [Claude Code](docs/agents/claude-code.md) | `CLAUDE.md`, optional `~/.claude/skills/icm-guide/SKILL.md` | `icm connect claude` (add `--with-global` for the skill) |
| [Cursor](docs/agents/cursor.md) | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | `icm connect cursor` |
| [Codex](docs/agents/codex.md) | `AGENTS.md` | `icm connect codex` |
| [Gemini CLI](docs/agents/gemini-cli.md) | `GEMINI.md` | `icm connect gemini` |
| [VS Code](docs/agents/vscode.md) | `.github/copilot-instructions.md`, `AGENTS.md` | `icm connect vscode` |
| [Any other agent](docs/agents/generic-agents.md) | `AGENTS.md` or pasted instructions | `icm connect agents` |

No plugin or API key is needed. `icm mcp` is optional. The VS Code extension registers `icm mcp` in the editor, plans and previews project MCP configs for VS Code/Copilot, Cursor, Claude Code, and Gemini CLI, and tests each agent's real config entry. Both the CLI and the extension read the same adapter registry in `agents.json`.

## CLI quick reference

| Command | Purpose |
|---------|---------|
| `icm init [--harness auto\|claude\|cursor\|codex\|gemini\|vscode\|agents] [--force]` | Set up a repo; creates only missing files and does nothing in an initialized repo without `--force` |
| `icm session` | Start of session: harness, rule file, lessons, stages |
| `icm remember [--pin] "<text>" [stage]` | Save a lesson |
| `icm recall [query] [--query Q] [--limit N] [--budget N]` | Print saved lessons, or rank matches for a query inside a token budget |
| `icm mcp [--root <workspace>]` | Optional local MCP server (stdio; no network); `--root` pins the workspace |
| `icm guide` | Run the guided workflow |
| `icm clean` | Remove artifacts selected by config safely |
| `icm status` / `icm doctor [--fix\|--json\|--strict]` | Show state / check setup and health, or repair safe issues |
| `icm metrics [--json] [--export PATH]` | Show local value counts; export aggregate JSON with no code or lesson text |
| `icm detect` / `icm connect [harness] [--with-global]` | Detect or connect an agent harness; global paths are explicit opt-in |
| `icm auto run\|status\|enable\|disable` | Automatic memory and cleanup |
| `icm hook install\|uninstall` | Manage git hooks |
| `icm ai status\|setup\|enable\|disable\|test\|queue\|approve\|reject\|undo\|run\|capture\|import\|hook` / `icm summarize <file>` | Optional AI summaries and memory proposals (off by default) |
| `icm check-update [--json]` | Check GitHub Releases for a newer stable CLI release |
| `icm graph update [path]` | Build the graph and HTML view |
| `icm graph query\|explain\|path\|affected\|god-nodes` | Query, inspect, and trace the graph |
| `icm graph export <format>` | Export html, callflow-html, svg, graphml, neo4j, falkordb, wiki, obsidian, or json |
| `icm graph serve` / `icm graph watch` | Live dashboard / rebuild on file changes |
| `icm graph benchmark\|status\|cluster-only` | Measure speed / show counts / recompute communities |
| `icm graph merge-graphs\|global` | Merge graph files or build a multi-repo graph |
| `icm version` / `icm help` | Version / usage |

Full syntax, flags, exit codes, environment variables, and output files are in [CLI Reference](docs/cli-reference.md).

## Benchmarks

`make bench-compare` runs `icm` and the Graphify CLI on the same 64-package Go corpus in code-only mode. On 2026-12-17 (Apple M1, macOS 14.5, Graphify 0.9.130), `icm` was faster on all 8 workloads, by 10.8× to 28.6×. Cold ingest took 26 ms against 741 ms.

![icm vs Graphify benchmark comparison](docs/assets/benchmarks.jpg)

See [Benchmarks](docs/benchmarks.md) for methodology, scope limits, saved results, and the Graphify comparison.

## Documentation

Start at the [documentation index](docs/README.md).

| Guide | What it covers |
|-------|----------------|
| [Getting Started](docs/getting-started.md) | First setup in one repository |
| [Installation](docs/installation.md) | Package managers, release binaries, checksums, Go install, upgrades |
| [Operating Systems](docs/operating-systems.md) | macOS, Linux, Windows, WSL, containers, CI, PATH |
| [Concepts](docs/concepts.md) | Stage folders, lessons, graph engine, cleanup, harness detection |
| [Memory, Scopes, and Markdown Format](docs/memory-format.md) | Global and project scopes, tags, links, history, conflicts, handoffs, skills |
| [MCP Tools](docs/mcp-tools.md) | Every MCP tool and resource, arguments, examples, safety |
| [Local Workspace UI](docs/workspace.md) | `icm ui`, views, API, loopback safety, extension panel |
| [Built-in Graph Engine](docs/graphify.md) | Extraction, queries, dashboard, clustering, exports |
| [Automatic Memory and Cleanup](docs/auto.md) | Config, rules, hooks, audit log |
| [CLI Reference](docs/cli-reference.md) | Every command, flag, exit code, variable, and file |
| [Workflows](docs/workflows.md) | Daily loop, teams, multiple agents, CI, hooks |
| [Agent Overview](docs/agents/README.md) | Support matrix and setup for each agent |
| [VS Code Extension](editors/vscode/README.md) | Install, sidebar, MCP tab, commands, settings, and development |
| [Extension Changelog](editors/vscode/CHANGELOG.md) | Extension releases and changes |
| [Project Management](docs/project-management.md) | Product scope, versioning, labels, PR flow, and release checklists |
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

MIT. See [LICENSE](LICENSE).
