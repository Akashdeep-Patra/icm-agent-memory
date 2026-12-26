# Changelog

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
