# Documentation

Guides for `icm-agent-memory`: portable memory, a local code graph, and safe cleanup for coding agents.

**New here?** Start with [Getting Started](getting-started.md). It takes about five minutes.

## Guides

| Guide | What it covers |
|-------|----------------|
| [Getting Started](getting-started.md) | Install, initialize a repo, build a graph, run your first session |
| [Installation](installation.md) | Homebrew, Scoop, winget, curl installer, release binaries, Go, source, upgrades |
| [Operating Systems](operating-systems.md) | macOS, Linux, Windows, WSL, containers, CI, PATH setup |
| [Concepts](concepts.md) | Stage folders, lessons, graph engine, cleanup, harness detection |
| [Memory, Scopes, and Markdown Format](memory-format.md) | Project and global scopes, tags, links, history, conflict rules, handoffs, skills |
| [MCP Tools](mcp-tools.md) | Full tool and resource list, arguments, examples, safety |
| [Local Workspace UI](workspace.md) | `icm ui`, views, API, loopback safety, extension panel, UI build |
| [AI Summaries and Memory Proposals](ai-integration.md) | Opt-in AI summaries, providers, proposals, privacy rules, and implementation plan |
| [Automatic Memory and Cleanup](auto.md) | Config, lesson capture, cleanup rules, hooks, audit log |
| [CLI Reference](cli-reference.md) | Every command, flag, exit code, environment variable, and output file |
| [Workflows](workflows.md) | Daily loop, stage work, teams, multi-agent handoffs, CI, hooks |

## Built-in graph engine

| Guide | What it covers |
|-------|----------------|
| [Built-in Graph Engine](graphify.md) | Extraction, queries, dashboard, clustering, exports, work memory |
| [Benchmarks](benchmarks.md) | Graphify comparison, methodology, results, engine optimization |

![icm vs Graphify comparison](assets/comparison.jpg)

## Agent setup

| Guide | What it covers |
|-------|----------------|
| [Agent Overview](agents/README.md) | Support matrix, auto-detection, connect flow |
| [Claude Code](agents/claude-code.md) | `CLAUDE.md`, the Claude skill, slash-command workflow |
| [Cursor](agents/cursor.md) | Cursor rules and terminal workflow |
| [Codex](agents/codex.md) | `AGENTS.md` and headless use |
| [Gemini CLI](agents/gemini-cli.md) | `GEMINI.md` and context files |
| [VS Code](agents/vscode.md) | Copilot instructions, `AGENTS.md`, extension, MCP setup, and detection in the VS Code terminal |
| [Any Other Agent](agents/generic-agents.md) | Generic instructions and integration patterns |

## Editor extension

| Guide | What it covers |
|-------|----------------|
| [VS Code Extension](../editors/vscode/README.md) | Install, sidebar, MCP tab, commands, settings, safety, and development |
| [Extension Changelog](../editors/vscode/CHANGELOG.md) | Extension releases and changes |
| [Releasing: VS Code extension](../RELEASING.md#vs-code-extension-releases) | Versioning, tags, Marketplace and Open VSX publishing, and checklists |

The extension and the CLI have separate versions and release tags, and each updates independently. The extension is `0.9.0` (tested with CLI `v1.9.0`; any CLI `v1.3.3` or newer is supported). MCP control needs CLI `v1.3.3` or newer. Connection Test and Repair with a pinned workspace need CLI `v1.6.0` or newer.

## Reference

| Guide | What it covers |
|-------|----------------|
| [Architecture](architecture.md) | Tech stack, components, data flow, extension points |
| [Security and Privacy](security-privacy.md) | Local-only design, cleanup safety, sensitive lessons |
| [Security Review Register](security-review.md) | Review findings, fixes, tests, and real-project validation status |
| [Security Validation Plan](superpowers/plans/2026-12-27-security-and-real-project-validation.md) | Implementation plan and checklist for the security review fixes |
| [Memento Parity and Local Workspace Plan](superpowers/plans/2026-12-28-memento-parity-and-local-workspace.md) | Plan for global and project memory scopes, richer MCP tools, handoffs, and the local React workspace |
| [Comparison](comparison.md) | How this project compares with other memory and graph tools |
| [FAQ](faq.md) | Scope, data, agents, platforms, limits |
| [Troubleshooting](troubleshooting.md) | Fix setup, PATH, detection, cleanup, and graph issues |
| [Distribution](distribution.md) | Where ICM is listed, how to submit, and listing copy |
| [Project Management](project-management.md) | Product scope, docs ownership, labels, PR flow, compatibility, and release checklists |
| [Contributing](contributing.md) | Development setup, tests, docs rules, pull requests |
| [Testing](../TESTING.md) | Unit, integration, fuzz tests, OS mocks, CI matrix |
| [Releasing](../RELEASING.md) | One-click releases, dry runs, tags, checksums, rollback |

## Project rules and templates

| File | Purpose |
|------|---------|
| [README](../README.md) | Project overview and quick start |
| [HARNESSES.md](../HARNESSES.md) | Per-harness commands shipped inside initialized repos |
| [SKILL.md](../SKILL.md) | Agent skill format, triggers, and workflow |
| [AGENTS.md](../AGENTS.md) | Universal agent rules and guardrails |
| [CLAUDE.md](../CLAUDE.md) | Rule file for Claude Code |
| [GEMINI.md](../GEMINI.md) | Rule file for Gemini CLI |
| [.github/copilot-instructions.md](../.github/copilot-instructions.md) | Rule file for VS Code and GitHub Copilot |
| [.cursor/rules/icm-agent-memory.mdc](../.cursor/rules/icm-agent-memory.mdc) | Rule file for Cursor |
| [LICENSE](../LICENSE) | MIT License |
