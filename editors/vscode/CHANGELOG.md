# Changelog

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
