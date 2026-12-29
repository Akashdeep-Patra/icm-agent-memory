# Project Management

How this repository is organized, documented, and released. The CLI and the VS Code extension are two products in one repository with separate versions and release streams.

## Products and scope

| Product | Code | User guide | Version history | Tags | Release workflow |
|---------|------|------------|-----------------|------|------------------|
| `icm` CLI | `cmd/icm/`, `embed.go`, `Makefile`, `install.sh` | [Root README](../README.md), [docs/README.md](README.md) | GitHub Releases | `vX.Y.Z` | `.github/workflows/release.yml` |
| VS Code extension | `editors/vscode/` | [Extension README](../editors/vscode/README.md) | [Extension CHANGELOG](../editors/vscode/CHANGELOG.md) | `extension-vX.Y.Z` | `.github/workflows/extension-publish.yml` |

Shared files: `ICM_RULES.md`, rule files (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.cursor/rules/`, `.github/copilot-instructions.md`), `docs/`, `RELEASING.md`, and `TESTING.md`.

Rules:

- The extension calls the `icm` CLI. Do not move memory logic into the extension or write `LESSONS.md`, `CONTEXT.md`, or `graph.json` directly from it.
- Keep the extension free of runtime npm dependencies unless there is a strong reason. The React sidebar ships as a small bundle.
- The CLI must stay a single static Go binary with no runtime dependency and no network calls. `icm mcp` is a local stdio server only.

## Compatibility

| Extension | CLI | Notes |
|-----------|-----|-------|
| `0.9.0` | `1.9.0` (tested; `1.3.3`+ supported) | Adds **ICM: Open Workspace (Memory, Graph, Handoffs)** (`icm.openWorkspace`), which starts `icm ui` and shows the local workspace UI in a sandboxed editor panel. Updates the MCP tool check to 41 tools and works with any CLI `1.3.3` or newer; the workspace panel needs CLI `1.9.0` or newer. |
| `0.8.2` | `1.8.0` (tested; `1.3.3`+ supported) | Clean pentagon brand mark with the clay core in open space. Redraws the icon, banner, activity-bar icon, and sidebar header logo, and regenerates the eight README screenshots. Tested with CLI `1.8.0`; any CLI `1.3.3` or newer is supported. |
| `0.8.1` | `1.8.0` (tested; `1.3.3`+ supported) | Paper & Clay brand refresh across the README banner, icons, and diagrams. Shows inline feedback for **Run icm session** with a spinner and a result below the button. Adds doc guardrails for the brand palette, version strings, and unused assets. Tested with CLI `1.8.0`; any CLI `1.3.3` or newer is supported. |
| `0.8.0` | `1.8.0` (tested; `1.3.3`+ supported) | Independent extension and CLI updates. CLI selection order is `icm.path`, managed, `PATH`, common folders, then bundled fallback. Bundled, `PATH`, and common CLIs update into the managed folder; newer CLIs stay compatible and never ask for an extension update. Bundles and is tested with CLI `1.8.0`. Includes CLI `1.8.0` graph ignore rules, ranked budgeted queries with `--json`, ranked lesson recall, `icm doctor` health checks with `--fix`, and local aggregate `icm metrics`. |
| `0.7.0` | `1.7.0` | Extension/CLI version-discrepancy detection, `icm.updatePolicy` prompts or auto-updates, security review fixes, cleanup review with `--yes` for custom patterns, explicit hook install, and Cursor rule doctor check. Connection Test and Repair with a pinned workspace need CLI `1.6.0` or newer; core MCP needs `1.3.3` or newer. |
| `0.6.0` | `1.6.0` | Shared agent adapter registry, honest connection states, plan/preview/apply/undo, format-preserving JSONC edits, workspace lock and MCP audit log, per-agent Test/Repair/Remove, `icm mcp --root`, full setup for a missing CLI, and the sidebar logo fix. Connection Test and Repair with a pinned workspace need CLI `1.6.0` or newer; core MCP needs `1.3.3` or newer. |
| `0.5.1` | `1.5.2` | Final Paper & Clay sidebar polish, readable JSON tool results, Refresh feedback, graph dashboard Labels accessibility, and a 110-check UI controls E2E test. Works with CLI `1.5.2`, which fixes repeat `icm init` and `icm guide` behavior and managed hook updates. MCP tab, in-editor MCP provider, and project MCP configs need CLI `1.3.3` or newer (`icm mcp`). |
| `0.5.0` | `1.5.1` | New Paper & Clay theme and custom sidebar components, plus a matching graph dashboard theme for the CLI. Adds docs screenshots and fixes `icm.path` and `icm.releaseVersion` settings. MCP tab, in-editor MCP provider, and project MCP configs need CLI `1.3.3` or newer (`icm mcp`). |
| `0.4.0` | `1.5.0` | Adds **Check for CLI Updates** in the extension and `icm check-update` in the CLI. MCP tab, in-editor MCP provider, and project MCP configs need CLI `1.3.3` or newer (`icm mcp`). |
| `0.3.0` | `1.4.0` | MCP tab, in-editor MCP provider, and project MCP configs need CLI `1.3.3` or newer (`icm mcp`). |

Update this table when either product ships a change that affects the other. Extension `0.9.0` is tested with CLI `v1.9.0`. The current CLI release is `v1.10.0`; newer CLIs stay compatible. See the [CLI releases](https://github.com/Akashdeep-Patra/icm-agent-memory/releases) for the latest `vX.Y.Z` tag.

## Documentation ownership

| File | Owns | Update when |
|------|------|-------------|
| [README.md](../README.md) | Project front door: features, both install paths, extension overview, docs index | A user-facing feature, install step, or product link changes |
| [docs/README.md](README.md) | Documentation index | A doc is added or moved |
| [editors/vscode/README.md](../editors/vscode/README.md) | Full extension guide. The Marketplace and Open VSX show this file as the listing page | Extension features, commands, settings, or install steps change |
| [editors/vscode/CHANGELOG.md](../editors/vscode/CHANGELOG.md) | Extension version history | Before every extension release |
| [docs/agents/vscode.md](agents/vscode.md) | VS Code as an agent harness and editor integration | Harness detection, rule files, or editor setup changes |
| [docs/installation.md](installation.md) | CLI install channels and direct binaries | Release assets, tags, or install scripts change |
| [RELEASING.md](../RELEASING.md) | Release steps for both products | A workflow, tag rule, or checklist changes |
| [TESTING.md](../TESTING.md) | Test layers and how to run them | A test layer or CI job changes |
| `docs/assets/extension-*.png` | Extension screenshots for README pages | The sidebar layout or MCP tab changes |
| `docs/brand/` (`banner.svg`, `banner.png`, `icon.svg`, `icon-400.png`) | README banner and brand icon sources and PNG exports | The brand mark, palette, or tagline changes |
| [`marketing/`](../marketing/README.md) | Promo video, captions, poster, blog GIFs, and the media kit README | The video, screenshots, or launch assets change |

Keep one source of truth per file. Do not copy the extension guide into `docs/`. Link to the extension README instead.

## Release links and versions

- CLI releases use `vX.Y.Z` tags. Extension releases use `extension-vX.Y.Z` tags.
- GitHub `/releases/latest` points to the newest release by date, which can be an extension release. Do not use `releases/latest` for CLI binaries or the CLI release badge.
- The README uses shields badges with tag filters: `filter=v*` for the CLI and `filter=extension-v*` for the extension.
- `install.sh` and the extension's **Install CLI** action resolve the newest stable `vX.Y.Z` release from the GitHub releases list and skip extension tags, drafts, and prereleases.
- A published extension version cannot be reused. Bump `editors/vscode/package.json` and `package-lock.json` before tagging.

## Issue labels and triage

Use labels to show which product an issue or PR belongs to:

- `product:cli` for the Go binary, commands, graph engine, harness files, and install scripts.
- `product:vscode` for the extension, sidebar, graph panel, editor integration, and extension tests.
- `product:shared` for rules, docs, CI, and release workflows that affect both.
- `mcp` for `icm mcp` protocol changes and MCP setup in the CLI or extension.

The issue templates ask for the product. Triage new issues within a few days: add a product label, ask for missing version or platform details, and close duplicates with a link.

## Pull request flow

1. Branch from `main`: `git switch -c feat/short-name origin/main`.
2. Make the change and run the checks listed in the PR template.
3. Open a PR. Name the affected product or products in the title. Use the checkboxes in the PR template.
4. Update docs and the matching CHANGELOG for user-facing changes.
5. Wait for the required checks (`test (ubuntu-latest)`, `test (windows-latest)`, `race detector`) and the extension checks when relevant.
6. Squash-merge. The branch is deleted automatically.

CI checks:

- CLI: `.github/workflows/ci.yml` runs on all platforms plus a race job.
- Extension: `.github/workflows/extension.yml` runs typecheck and tests on Ubuntu, macOS, and Windows, extension host tests, UI end-to-end tests under xvfb, and performance checks.
- Docs: `make docs-check` checks links, anchors, the docs index, and product coverage in the root README.

## Release checklists

### CLI release

1. Merge all CLI changes to `main` and confirm CI is green.
2. Check the compatibility table above and root README install links.
3. Run the **release** workflow with the bump or an exact `vX.Y.Z` version. Use `dry_run` first if needed.
4. Verify the GitHub Release has six binaries and `SHA256SUMS`.
5. Verify `icm version` on a downloaded binary and test the curl installer.
6. Check the Homebrew tap and Scoop bucket update when `PACKAGE_REPO_TOKEN` is set.

### Extension release

1. Update the compatibility table and docs for the new version.
2. Bump `version` in `editors/vscode/package.json` and `package-lock.json`.
3. Update `editors/vscode/CHANGELOG.md`.
4. Run the extension checks locally: typecheck, `npm test`, `npm run test:vscode`, `npm run test:e2e:ui`, and `npm run test:perf`.
5. Merge to `main` and confirm CI is green.
6. Push `extension-vX.Y.Z` from that commit. The workflow publishes to the Marketplace and Open VSX and creates a GitHub Release with seven VSIX files.
7. Verify the GitHub Release assets, the Marketplace listing, and the Open VSX listing for all seven variants.
8. Install the new VSIX in VS Code and click through the sidebar and MCP tab.

## Design and content rules

- Screenshots in READMEs show the real sidebar. Regenerate them with `npm run test:e2e:ui` and copy `out/e2e/docs-*.png` to `docs/assets/extension-*.png`: stages, lessons, tools, mcp, graph, and the light-theme stages, lessons, and graph views.
- Marketplace and Open VSX show `editors/vscode/README.md` as the listing page, so it must stand alone: badges, install commands, features, commands, settings, and safety notes.
- The root README is the front door. Keep the extension section short, show the extension screenshots, and link to the extension guide for details.
- Use simple, direct English. State what a command does and what it does not do.
