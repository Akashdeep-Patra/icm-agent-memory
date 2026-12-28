# Changelog

## 0.9.0

- Add **ICM: Open Workspace (Memory, Graph, Handoffs)** (`icm.openWorkspace`). It starts the local `icm ui` server for the workspace and shows that UI in a sandboxed editor panel. The panel reuses its server until it closes. This needs CLI `1.9.0` or newer, which adds `icm ui`.
- Update the MCP probe expectation to the 41 tools exposed by CLI `1.9.0`: memory, handoffs, knowledge topics, skills, stage context, graph queries, doctor summary, and AI summaries and proposals.
- Report client version `0.9.0` in the MCP handshake. Tested with CLI `1.9.0` and any CLI `1.3.3` or newer.

## 0.8.2

- Replace the brand mark with a clean pentagon ring of five nodes and the clay core in open space. The old mark crossed its lines through the center dot.
- Redraw the brand icon, banner, activity-bar icon, and sidebar header logo to match, and regenerate the eight README screenshots with the new mark.
- Report client version `0.8.2` in the MCP handshake. Still tested with CLI `1.8.0` and any CLI `1.3.3` or newer.

## 0.8.1

- Refresh all brand and README assets to the Paper & Clay look: the README banner, extension icon, activity-bar icon, and eight README diagrams use warm paper, ink, and clay tones. The Marketplace banner color is ink `#1f1d1a`.
- Add visible feedback to **Run icm session** in the Stages tab. The button shows a spinner and "Running icm session…" while the command runs, then the result appears below the button with the first part of the output and a **Show full output** link.
- Remove unused web manifest, favicon, and duplicate icon files. Add docs guardrails for the brand palette, icon files, current version strings, and unused image assets.
- Report client version `0.8.1` in the MCP handshake. Still tested with CLI `1.8.0` and any CLI `1.3.3` or newer.

## 0.8.0

- Make extension and CLI releases independent. The extension is tested with CLI `1.8.0` (`icm.cliVersion`) and works with any CLI `1.3.3` or newer. A newer CLI is supported and never asks for an extension update.
- Change CLI selection order to `icm.path`, extension-managed CLI, `PATH`, common install folders, then the bundled CLI as a fallback. Installing a CLI update into the managed folder now takes priority over the bundled copy without changing the bundled file.
- Let bundled, `PATH`, and common-folder CLIs update to the newest stable CLI release from the extension. Only an explicit `icm.path` still points to its own file. Extension updates are offered only when a newer extension release exists.
- Update the Version check card, health strip, footer, status bar, and update prompts to show tested and minimum CLI versions instead of treating a newer CLI as a mismatch.
- Bundle and test with CLI `1.8.0`. Include its graph ignore rules, ranked budgeted queries with `--json`, ranked lesson recall, `icm doctor` health checks with `--fix`, and local aggregate `icm metrics`.
- Add boundary tests for compatible CLI ranges and locator precedence, plus an E2E flow that updates a bundled CLI independently into the managed folder.
- Report client version `0.8.0` in the MCP handshake.

## 0.7.0

- Add extension/CLI version-discrepancy detection. The extension declares the CLI it expects (`icm.cliVersion`, `1.7.0`) and compares it with the selected CLI and the newest CLI and extension releases (`extension-vX.Y.Z` and `vX.Y.Z` tags). The sidebar health strip, footer, status bar, and **Version check** card distinguish missing, older, newer, unknown, below-minimum (`1.3.3`), and matching CLIs.
- Add `icm.updatePolicy` (`off`, `prompt`, `auto`; default `prompt`). Startup checks run at most once per day. **Check for Updates** (`icm.updateCli`) checks both CLI and extension releases in one request. `auto` installs managed, `PATH`, and common-folder CLI updates into the extension-managed folder without asking; bundled, `icm.path`, and prompt-mode updates ask or point to the right action. Extension updates open the extension page.
- Add UI controls E2E coverage for version discrepancies: an older CLI shows the **Version check** card, **Update CLI** and **Check updates** run a manual check and explain the `icm.path` copy, a newer CLI points to the extension, the status bar warns, and **Show Extension** opens the extension page.
- Security hardening: validate MCP test commands and args before spawning, ignore workspace `icm.path` values, sandbox snapshot graph HTML and tighten dashboard CSP, redact secrets before terminal capture prompts, stream downloads with a 64 MiB cap and HTTPS host allowlist, and warn before writing project MCP configs with absolute paths.
- Update the extension version to `0.7.0` and expect CLI `1.7.0`. Core MCP still needs CLI `1.3.3` or newer.

## 0.6.0

- Add one shared agent adapter registry (`agents.json`) for the CLI and extension. Evidence comes only from external sources (env vars, installed extensions, user config folders), never from files ICM writes.
- Replace the single Connected MCP state with Available, Configured — not tested, Verified, Needs attention, Removed, and Not present. Add a top summary and separate **This editor**, **Agents**, and **Shared rule files** sections.
- Add format-preserving JSONC edits: comments, key order, unrelated settings, and trailing commas stay intact. Add a shared workspace lock with PID/time/token, stale recovery, conflict checks, and atomic writes.
- Add **Connect agents** plan preview with checkboxes, file list, and diff; explicit opt-in for global paths; partial failure reporting; and Undo for connect/remove actions.
- Add per-agent **Test** that runs the exact config command with `icm mcp --root <workspace>`, checks handshake, expected tools, read-only recall, version, workspace root, and latency, and stores the last result. Add **Repair** and **Repair all** for stale command paths, missing `--root`, duplicate VS Code provider/project entries, and missing rule files.
- Use the VS Code provider by default; writing shared `.vscode/mcp.json` is explicit opt-in and duplicates show Needs attention. Add **Copy Codex snippet** instead of editing global TOML.
- Remove deletes only ICM entries; a copied Claude skill is deleted only when it still matches the ICM template. Add `icm.mcpPlan`, `icm.mcpUndo`, `icm.mcpRepair`, and `icm.mcpCopyCodex` commands.

- Add one-time full setup prompt for trusted workspaces when the `icm` CLI is missing. It asks before any download or write, then verifies and installs the CLI, initializes the repository, connects an agent, and runs `icm doctor`. Users can choose **Install CLI Only** or set `icm.promptFullSetup` to `false`.
- Add **Install CLI & Set Up** and **Install CLI only** actions to the missing-CLI setup card.
- Block the setup prompt and download when `icm.path` is invalid, when the workspace is untrusted, when no folder is open, or when another setup or install is running. Existing files stay untouched.
- Add `npm run test:e2e:install`, a fresh VS Code profile test that installs the general VSIX with no local CLI and checks the prompt, cancel path, no repeat prompt, invalid path guard, full setup, and install-only path.
- Fix the sidebar brand logo: use the 16×16 view box and a larger 18 px size so the icon fills its badge without clipping or distortion. Refresh the docs screenshots.
- Report client version `0.6.0` in the MCP handshake.

## 0.5.1

- Add a full UI controls E2E test (`npm run test:e2e:controls`) with 110 checks. It covers setup flows, every sidebar button, all 31 Tools rows, MCP actions, graph panel and dashboard controls, cancel dialogs, validation errors, and command palette prompts.
- Show a short readable summary for JSON tool results from automation and graph benchmark commands instead of a raw `{`.
- Show feedback for the sidebar Refresh button, MCP Refresh connection, and the command palette Refresh command.
- Fix the graph dashboard Labels button so it updates `aria-pressed` when toggled, and add it to the graph controls test.
- Finish the Paper & Clay sidebar polish: remove the active-stage bar, use flat native badges, fit all five stages without scrolling, keep metadata in the UI font, and refresh the docs screenshots.
- Report client version `0.5.1` in the MCP handshake.

## 0.5.0

- New **Paper & Clay** sidebar theme: a warm paper light palette and a warm charcoal dark palette with a clay accent, flat hairline surfaces, and no gradients. It follows VS Code light, dark, and high-contrast themes.
- Use one system font stack for all UI text: the VS Code UI font, with the platform system font as fallback. Paths and metadata use the editor monospace font. Text sizes follow the VS Code font size setting, and the graph dashboard uses the same font stack.
- Restyle every sidebar component with a quieter, production-grade look: neutral brand mark, hairline health table, underline tabs, numbered stage list with neutral selection, plain lesson rows, grouped tools, MCP cards, graph stats, connect card, result banners, empty states, and footer. Accent color is limited to small marks and focus rings.
- Make the graph dashboard follow the system theme by default (auto, light, dark) and the VS Code editor theme inside the snapshot and live graph panels. Node dots, edges, labels, and every panel use Paper & Clay tokens with light and dark node palettes.
- Add a light-theme graph screenshot and an E2E check that the graph panel follows the VS Code theme.
- Add screenshots to the extension README for stages, lessons, tools, MCP, the graph panel, and light-theme views.
- `npm run test:e2e:ui` now writes clean dark and light sidebar screenshots (`out/e2e/docs-*.png`) for the docs.
- Fix `icm.path` and `icm.releaseVersion` settings: read the setting names in the `icm` section so a configured CLI path and release version take effect.
- E2E test now uses the configured CLI path and seeds sample lessons for realistic screenshots.
- Report client version `0.5.0` in the MCP handshake.

## 0.4.0

- Add **ICM: Check for CLI Updates** (`icm.updateCli`). It compares the CLI in use with the newest stable GitHub release, asks before updating, verifies SHA-256, and installs into the extension-managed folder. A bundled CLI points you to an extension update.
- Harden CLI downloads: cap responses at 64 MiB and install the binary atomically through a temporary file and rename.
- Write MCP config files atomically (temporary file, then rename) instead of in place.
- Validate tool picker values (format, harness, stage, trigger, pin) and number fields before building CLI arguments, and pass positional values after `--` so a value that starts with a dash is never read as a flag.
- Add `--allow-host` support for the live graph panel in remote windows, matching the CLI's new loopback-only `Host` check.
- Cap the MCP client line buffer at 4 MiB and report client version `0.4.0` in the MCP handshake.
- Add unit, load, and integration tests for update checks, download limits, atomic writes, argument validation, and MCP buffer limits.

## 0.3.0

- Add an MCP tab to the sidebar. It shows the local MCP server status, tool list, and editor registration state.
- Add **Test MCP server**: starts `icm mcp`, runs initialize, tools/list, and `recall_lessons`, and reports tools and latency.
- Register ICM as an MCP server in the current editor through the VS Code MCP provider API, so the agent in this window can call ICM tools.
- Connect or remove the `icm` MCP server in project configs for VS Code/Copilot (`.vscode/mcp.json`), Cursor (`.cursor/mcp.json`), Claude Code (`.mcp.json`), and Gemini CLI (`.gemini/settings.json`). Other servers and settings stay unchanged.
- Add commands `icm.mcpTest`, `icm.mcpConnect`, `icm.mcpDisconnect`, and `icm.mcpRefresh`.
- Add unit tests for MCP config merging and the stdio client, real CLI MCP integration tests, extension host command checks, UI E2E MCP checks, and an MCP handshake performance budget.
- Polish the sidebar UI with a small internal design kit: spacing and size tokens, inline SVG icons, card sections, segmented tabs, and stat tiles. No runtime dependencies were added.

## 0.2.0

- Add the `vscode` agent harness: detection in the VS Code terminal, `icm connect vscode`, and `.github/copilot-instructions.md` support.
- Show VS Code in the sidebar's detected agents and Connect picker.
- Fix the sidebar staying on "Loading ICM…" when the webview loads after the first state post.
- Add a real VS Code UI end-to-end test with Playwright (sidebar, lesson form, search, tools, connect picker, graph panel).
- Add performance checks for the extension bundle size and CLI command latency.
- Add CI jobs for the UI E2E test and performance checks.
- Publishing an `extension-v*` tag now also creates a GitHub Release with the VSIX files.

## 0.1.0

- First release of the ICM Agent Memory extension.
- React sidebar with stages, lessons, search, pin, and a form to save lessons.
- Guided setup: install the CLI, initialize the repository, connect an agent, and run doctor.
- CLI install command with SHA-256 checksum verification.
- Graph panel with snapshot mode from `graphify-out/graph.html` and live mode from `icm graph serve --port 0`.
- Status bar with setup health, lesson count, and graph age.
- Editor context menu actions: remember selection, explain symbol, show impact.
- Tools tab and commands for all ICM CLI capabilities.
- Terminal failure prompt to save a lesson (opt-in, needs shell integration).
- Unit, integration, and extension host tests; CI for Linux, macOS, and Windows.
