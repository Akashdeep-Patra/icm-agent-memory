<div align="center">

<img src="docs/brand/banner.png" width="100%" alt="ICM — agent memory that lives in your repo" />

**Portable memory, a local code graph, and safe cleanup for coding agents.**

Lessons, stage context, and graph data live in plain files inside your repository, so every session, agent, operating system, and teammate sees the same context.

<br/>

<a href="https://github.com/Akashdeep-Patra/icm-agent-memory/releases/latest"><img alt="Latest release" src="https://img.shields.io/badge/RELEASE-v1.3.2-4338ca?style=for-the-badge&labelColor=1e1b4b" /></a>
<a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/LICENSE-MIT-4338ca?style=for-the-badge&labelColor=1e1b4b" /></a>
<a href="https://github.com/Akashdeep-Patra/icm-agent-memory/issues"><img alt="PRs welcome" src="https://img.shields.io/badge/PRs-WELCOME-4338ca?style=for-the-badge&labelColor=1e1b4b" /></a>
<a href="https://mcpservers.org/servers/akashdeep-patra/icm-agent-memory"><img alt="Listed on mcpservers.org" src="https://mcpservers.org/badge.svg" /></a>

<br/>

<img alt="Go 1.26+" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?style=flat-square&logo=go&logoColor=white" />
<img alt="Platform" src="https://img.shields.io/badge/Platform-macOS%20%7C%20Linux%20%7C%20Windows-4338ca?style=flat-square" />
<img alt="Single binary" src="https://img.shields.io/badge/Binary-single%20static-1e1b4b?style=flat-square" />

</div>

<img src="docs/assets/hero.jpg" alt="ICM: agent memory, local code graph, and cleanup for coding agents" width="100%" />

---

One static Go binary with embedded templates and a built-in graph engine. No database, no API key, no network calls. An optional `icm mcp` command serves the same files over local stdio MCP.

## Features

- **Plain-file memory**: `icm remember` appends a one-line lesson to `graphify-out/memory/LESSONS.md`; `icm session` and `icm recall` read it back.
- **Five stage folders**: `icm/01-problem` through `icm/05-reflection` guide work from goal to reflection.
- **Built-in graph engine**: index code, docs, notes, and lessons; query, explain, trace impact, cluster, and export without an external tool.
- **Local dashboard**: `icm graph serve .` opens a live browser view with search, filters, and a node inspector.
- **Automatic mode**: capture `Lesson:` commit trailers and clean stale artifacts after each commit, with a local audit log.
- **Safe cleanup**: removes only artifacts selected by config; protects `.git`, memory files, and dangerous paths, and skips tracked files when `git` works.
- **Any agent**: Claude Code, Cursor, Codex, Gemini CLI, or any tool that reads files or runs shell commands.
- **Optional MCP server**: `icm mcp` exposes recall, remember, and graph query as local MCP tools over stdio. Core commands never need it.
- **Every major OS**: macOS, Linux, and Windows on `amd64` and `arm64`.

## Install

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

Direct binaries for every platform, checksum checks, source builds, and uninstall steps are in [Installation](docs/installation.md).

## VS Code extension

Use the **ICM Agent Memory** extension to set up the CLI, see stages and lessons, save lessons from code or a failing command, open the graph in the editor, and run every `icm` command from the sidebar. It works in VS Code, Cursor, Windsurf, VSCodium, and other VS Code based editors. See [editors/vscode/README.md](editors/vscode/README.md).

## Quick start

```bash
cd your-project
icm init --harness auto     # create stage folders, rule files, LESSONS.md, auto.json
icm doctor                  # check setup and guardrails
icm session                 # load harness, rule file, lessons, and stages
icm remember "Run migrations before integration tests" 03-implementation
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
├── CLAUDE.md
├── GEMINI.md
├── SKILL.md
├── HARNESSES.md
└── .cursor/rules/icm-agent-memory.mdc
```

Existing files are never overwritten. In a git repository, `init` also installs the managed `post-commit` hook and leaves any foreign hook untouched.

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

`icm remember` rejects empty text, replaces newlines with spaces, and skips an identical formatted line (same timestamp, stage, and text). The file is capped by `memory.max_lines` from `icm/auto.json` (default 100 lines total, including two header lines). Trimming keeps the first two header lines plus the highest-scoring lesson lines, using a deterministic local rule score (`[pinned]` adds 1000; important phrases add 10 each; equal scores keep newer lessons). Use `icm remember --pin` to mark critical lessons. Automatic capture skips any existing lesson text regardless of timestamp and uses the same cap. All lesson writers serialize through `graphify-out/memory/LESSONS.lock`. The file is plain Markdown: read it, diff it, or commit it to share with your team.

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

`icm remember` also refreshes `graph.json` best-effort after saving a lesson. Set `ICM_SKIP_GRAPH=1` to disable that. `icm auto run` refreshes `graph.json` once after new lessons are saved and reports a refresh failure as an error. Only `graph.json` is refreshed; run `icm graph update .` for clustering, the report, and HTML. See [Built-in Graph Engine](docs/graphify.md).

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
| [Claude Code](docs/agents/claude-code.md) | `CLAUDE.md`, `~/.claude/skills/icm-guide/SKILL.md` | `icm connect claude` |
| [Cursor](docs/agents/cursor.md) | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | `icm connect cursor` |
| [Codex](docs/agents/codex.md) | `AGENTS.md` | `icm connect codex` |
| [Gemini CLI](docs/agents/gemini-cli.md) | `GEMINI.md` | `icm connect gemini` |
| [VS Code](docs/agents/vscode.md) | `.github/copilot-instructions.md`, `AGENTS.md` | `icm connect vscode` |
| [Any other agent](docs/agents/generic-agents.md) | `AGENTS.md` or pasted instructions | `icm connect agents` |

No plugin or API key is needed. `icm mcp` is optional.

## CLI quick reference

| Command | Purpose |
|---------|---------|
| `icm init [--harness auto\|claude\|cursor\|codex\|gemini\|vscode\|agents]` | Set up a repo; creates only missing files |
| `icm session` | Start of session: harness, rule file, lessons, stages |
| `icm remember [--pin] "<text>" [stage]` | Save a lesson |
| `icm recall` | Print all saved lessons |
| `icm mcp` | Optional local MCP server (stdio; no network) |
| `icm guide` | Run the guided workflow |
| `icm clean` | Remove artifacts selected by config safely |
| `icm status` / `icm doctor` | Show state / check setup and guardrails |
| `icm detect` / `icm connect [harness]` | Detect or connect an agent harness |
| `icm auto run\|status\|enable\|disable` | Automatic memory and cleanup |
| `icm hook install\|uninstall` | Manage git hooks |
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
| [Built-in Graph Engine](docs/graphify.md) | Extraction, queries, dashboard, clustering, exports |
| [Automatic Memory and Cleanup](docs/auto.md) | Config, rules, hooks, audit log |
| [CLI Reference](docs/cli-reference.md) | Every command, flag, exit code, variable, and file |
| [Workflows](docs/workflows.md) | Daily loop, teams, multiple agents, CI, hooks |
| [Agent Overview](docs/agents/README.md) | Support matrix and setup for each agent |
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

CI runs on Ubuntu, macOS, and Windows with a separate race job and cross-compile check. Releases publish six static binaries and `SHA256SUMS` from the Actions tab.

## License

MIT. See [LICENSE](LICENSE).
