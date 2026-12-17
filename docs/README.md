# icm-agent-memory documentation

This is the full documentation index. Start with Getting Started if you are new, or jump to a topic below.

## Start here

| Document | What it covers |
|----------|----------------|
| [Getting Started](getting-started.md) | Install, initialize a repo, and run your first session in a few minutes |
| [Installation](installation.md) | Release binaries, `go install`, source builds, checksums, upgrades |
| [Operating Systems](operating-systems.md) | macOS, Linux, Windows, WSL, containers, CI runners, PATH setup |
| [Concepts](concepts.md) | What ICM folders, lessons, graph engine, cleanup, and harness detection are |
| [Automatic Memory and Cleanup](auto.md) | Config, automatic lesson capture, safe cleanup, hooks, audit log |
| [CLI Reference](cli-reference.md) | Every command, argument, exit code, environment variable, and output file |
| [Workflows](workflows.md) | Daily use, stage-by-stage work, team and multi-agent memory, CI use |

## Agent setup

| Document | What it covers |
|----------|----------------|
| [Agent Overview](agents/README.md) | Harness support matrix, auto-detection, connect flow |
| [Claude Code](agents/claude-code.md) | `CLAUDE.md`, the Claude skill, and slash command workflow |
| [Cursor](agents/cursor.md) | Cursor project rules and terminal workflow |
| [Codex](agents/codex.md) | `AGENTS.md` setup for Codex and custom instructions |
| [Gemini CLI](agents/gemini-cli.md) | `GEMINI.md` and context-file setup |
| [Any Other Agent](agents/generic-agents.md) | Generic agent instructions, manual connection, headless use |

## Reference

| Document | What it covers |
|----------|----------------|
| [Built-in Graph Engine](graphify.md) | Local graph extraction, visualization, queries, clustering, exports, work memory |
| [Benchmarks](benchmarks.md) | Reproducible Graphify comparison, methodology, results, and optimization evidence |
| [Architecture](architecture.md) | Tech stack, components, data flow, repository layout, extension points |
| [Security and Privacy](security-privacy.md) | Local-only design, cleanup rules, hooks, sensitive lessons |
| [Comparison](comparison.md) | How this project compares with graph and memory tools |
| [FAQ](faq.md) | Common questions about scope, data, agents, and platforms |
| [Troubleshooting](troubleshooting.md) | Fix common setup, PATH, detection, cleanup, and Windows issues |
| [Contributing](contributing.md) | Development setup, tests, docs checks, and pull requests |
| [Testing](../TESTING.md) | Unit, integration, fuzz tests, OS mocks, and CI matrix |
| [Releasing](../RELEASING.md) | One-click Actions releases, dry runs, tag pushes, artifacts, and rollback |

## Quick links to top-level files

| File | Purpose |
|------|---------|
| [README](../README.md) | Project overview and quick start |
| [HARNESSES.md](../HARNESSES.md) | Per-harness commands shipped inside initialized repos |
| [SKILL.md](../SKILL.md) | Agent skill format, triggers, and workflow |
| [AGENTS.md](../AGENTS.md) | Universal agent rules and guardrails |
| [CLAUDE.md](../CLAUDE.md) | Rule file for Claude Code |
| [GEMINI.md](../GEMINI.md) | Rule file for Gemini CLI |
| [.cursor/rules/icm-agent-memory.mdc](../.cursor/rules/icm-agent-memory.mdc) | Rule file for Cursor |
| [LICENSE](../LICENSE) | MIT License |
