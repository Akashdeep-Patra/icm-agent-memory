# ICM Agent Memory for VS Code

[![VS Code Marketplace](https://img.shields.io/badge/VS%20Code-Marketplace-4338ca?labelColor=1e1b4b)](https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory)
[![Open VSX](https://img.shields.io/open-vsx/v/AkashdeepPatra/icm-agent-memory?labelColor=1e1b4b&color=4338ca)](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory)
[![Open VSX downloads](https://img.shields.io/open-vsx/dt/AkashdeepPatra/icm-agent-memory?labelColor=1e1b4b&color=4338ca)](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory)
[![Extension release](https://img.shields.io/github/v/release/Akashdeep-Patra/icm-agent-memory?filter=extension-v%2A&display_name=tag&label=release&labelColor=1e1b4b&color=4338ca)](https://github.com/Akashdeep-Patra/icm-agent-memory/releases?q=extension-v&expanded=true)

The human-side view of [ICM Agent Memory](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/README.md). See your stages and lessons, save lessons from code or a failing command, open the local code graph inside the editor, test and control MCP from the sidebar, and set up the `icm` CLI without leaving VS Code.

All memory logic stays in the `icm` Go binary. The extension calls the CLI and shows the result. It never edits `LESSONS.md`, `CONTEXT.md`, or `graph.json` directly.

| Stages and setup | Lessons |
|---|---|
| ![ICM sidebar with setup health and five stages](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-stages.png) | ![Lessons tab with lesson form, search, and pinned lessons](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-lessons.png) |
| **Tools** | **MCP control** |
| ![Tools tab with grouped ICM commands and run buttons](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-tools.png) | ![MCP tab with server test, editor connection, and project configs](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-mcp.png) |

![ICM Graph panel with the local graph open next to the sidebar](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-graph.png)

| Light theme: stages | Light theme: lessons | Light theme: graph |
|---|---|---|
| ![ICM sidebar in a light VS Code theme](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-stages-light.png) | ![Lessons tab in a light VS Code theme](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-lessons-light.png) | ![Graph panel in a light VS Code theme](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-graph-light.png) |

This extension is not related to `rtk-ai/icm`.

## Design and theme

The sidebar uses its own theme system, called **Paper & Clay**. It does not use template colors or gradients.

- **Two palettes, one accent.** Light themes use warm paper surfaces with ink text. Dark themes use warm charcoal with cream text. Both use a clay accent for active stages, links, and focus rings.
- **System fonts.** All UI text uses the VS Code UI font, or the platform system font in a browser. Paths, counts, and timestamps use the editor monospace font. Text sizes follow the VS Code font size setting.
- **Flat surfaces.** Thin 1px lines, soft shadows, and no gradients. Each component has its own layout and states: health grid, tabs, numbered stage list, lesson form and list, grouped tools, MCP cards, graph stats, connect card, result banners, and footer.
- **Follows VS Code.** The theme reads the VS Code light, dark, and high-contrast classes, so it changes with your editor theme. Focus rings stay visible, and the UI respects reduced motion.
- **The graph panel uses the same tokens.** The standalone dashboard follows the system light or dark preference and reacts when it changes. In the editor, the snapshot and live graph follow the VS Code theme instead. Node dots, edges, and text use theme variables, so the graph stays consistent with the sidebar.
- **No extra libraries.** The sidebar is React with one CSS token sheet and inline SVG icons. The bundle stays small and offline.

## What you get

- **Guided setup.** Install the CLI, initialize the repository, connect an agent, and run `icm doctor` from one path.
- **Sidebar with stages and lessons.** Five stages with the active one marked. Search lessons, filter by stage, save a lesson with a stage and pin. Every lesson opens its line in `LESSONS.md`.
- **Remember from the editor.** Select code, right-click, and choose **ICM: Remember Selection as Lesson**.
- **Graph inside the editor.** Open `graphify-out/graph.html` as a snapshot, or start a live view with `icm graph serve --port 0`. Right-click a symbol for **Explain** and **Show impact**.
- **Status bar.** Setup health, lesson count, and graph age at a glance. Click to open the sidebar or fix setup.
- **Lesson from a failure.** When a terminal command fails and shell integration is active, the extension offers to save a lesson. It never saves without your click.
- **Every ICM command.** A Tools tab lists all commands: session, recall, guide, clean, status, doctor, detect, init, connect, graph update, query, explain, path, affected, top nodes, export, benchmark, cluster, label, auto status/run/enable/disable, hook install/uninstall, MCP info, and version.
- **MCP control.** The MCP tab tests the local `icm mcp` server, registers ICM with the agent in the current editor (VS Code and compatible forks with the MCP provider API), and connects or removes the `icm` entry in project MCP configs for VS Code/Copilot (`.vscode/mcp.json`), Cursor (`.cursor/mcp.json`), Claude Code (`.mcp.json`), and Gemini CLI (`.gemini/settings.json`). Other servers and settings stay unchanged.
- **Custom UI.** The sidebar uses React with a small accessible component layer and the Paper & Clay theme: tab keyboard navigation, labelled fields, focus rings, and light, dark, and high-contrast support.

## Install

Install **ICM Agent Memory** from the [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory) or [Open VSX](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory), or run:

```bash
code --install-extension AkashdeepPatra.icm-agent-memory      # VS Code
cursor --install-extension AkashdeepPatra.icm-agent-memory    # Cursor
```

The same package works in VS Code, Cursor, Windsurf, VSCodium, and other VS Code based editors. It runs as a workspace extension, so it works over SSH, WSL, Dev Containers, and Codespaces.

Extension `0.5.1` works with CLI `v1.5.2`. MCP features need CLI `1.3.3` or newer (`icm mcp`). The extension and the CLI have separate versions and release tags. See [CHANGELOG.md](CHANGELOG.md) for extension history and [RELEASING.md](../../RELEASING.md#vs-code-extension-releases) for release steps.

Choose one CLI path:

1. **Bundled.** Platform packages such as `icm-agent-memory-darwin-arm64.vsix` include the `icm` binary. Nothing else to install.
2. **Extension-managed download.** In the general package, click **Install CLI**. The extension downloads the release binary for your platform and checks its SHA-256 against the release `SHA256SUMS` file. The binary is stored in the extension storage folder.
3. **Your own install.** Install `icm` with Homebrew, Scoop, winget, or Go, or set `icm.path`. See [Installation](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/installation.md).

## Use it

1. Open a project folder. Trust the workspace when VS Code asks; the extension runs the CLI on repository files and requires Workspace Trust.
2. Open the ICM icon in the activity bar.
3. Click **Set Up Repository** (or **Install CLI** first when the general package asks).
4. Save a lesson in the **Lessons** tab, or select code and right-click **ICM: Remember Selection as Lesson**.
5. Open the **Graph** panel. Use **Build graph**, then open the snapshot or the live view.
6. Use the **Tools** tab for every other command. Output goes to the **ICM Agent Memory** output channel.
7. Open the **MCP** tab to test `icm mcp`, check that the agent in this editor can see ICM, and connect or remove project MCP configs for other clients. Codex CLI uses its global `~/.codex/config.toml`; the extension does not edit global config files.

## Links

- [Main project README](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/README.md)
- [VS Code agent guide](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/agents/vscode.md)
- [Releasing](../../RELEASING.md) · [Testing](../../TESTING.md) · [Project management](../../docs/project-management.md)

## MCP

`icm mcp` is an optional local stdio MCP server. It exposes `recall_lessons`, `remember_lesson`, and `graph_query`. The extension's **MCP** tab controls it:

- **Test MCP server** starts `icm mcp`, runs `initialize`, `tools/list`, and `recall_lessons`, and shows the tools and latency.
- **Agent in this editor** registers ICM with the current editor through the VS Code MCP provider API, so the agent in this window can use ICM tools.
- **Project MCP configs** adds or removes the `icm` entry in `.vscode/mcp.json` (VS Code/Copilot), `.cursor/mcp.json` (Cursor), `.mcp.json` (Claude Code), and `.gemini/settings.json` (Gemini CLI). Other servers, settings, comments, and trailing commas are kept. Broken JSON is never overwritten.
- Commands: `icm.mcpTest`, `icm.mcpConnect`, `icm.mcpDisconnect`, `icm.mcpRefresh`, and `icm.mcpInfo`.

MCP control needs CLI `1.3.3` or newer. The extension does not edit global config files. Codex CLI reads its MCP config from `~/.codex/config.toml`; add the `icm` server there yourself.

## Commands

All commands are in the Command Palette under **ICM**:

`icm.open`, `icm.installCli`, `icm.updateCli`, `icm.setup`, `icm.init`, `icm.connect`, `icm.remember`, `icm.rememberSelection`, `icm.openStage`, `icm.openLessons`, `icm.searchLessons`, `icm.refresh`, `icm.graphOpen`, `icm.graphLive`, `icm.graphUpdate`, `icm.graphExplain`, `icm.graphAffected`, `icm.graphQuery`, `icm.graphPath`, `icm.graphGodNodes`, `icm.graphStatus`, `icm.graphExport`, `icm.graphBenchmark`, `icm.session`, `icm.recall`, `icm.guide`, `icm.clean`, `icm.status`, `icm.doctor`, `icm.detect`, `icm.autoStatus`, `icm.autoEnable`, `icm.autoDisable`, `icm.autoRunDryRun`, `icm.hookInstall`, `icm.hookUninstall`, `icm.mcpInfo`, `icm.mcpTest`, `icm.mcpConnect`, `icm.mcpDisconnect`, `icm.mcpRefresh`, `icm.version`.

## Settings

| Setting | Default | Effect |
|---------|---------|--------|
| `icm.path` | empty | Path to the `icm` executable. Empty uses the bundled binary, then the managed download, then `PATH` and common install folders. |
| `icm.showStatusBar` | `true` | Show setup health, lesson count, and graph age in the status bar. |
| `icm.autoRefresh` | `true` | Refresh the sidebar when ICM files change. |
| `icm.releaseVersion` | `latest` | Release tag or `latest` used by **Install CLI**. |

`icm.path` is a restricted configuration. Workspace values are ignored until the workspace is trusted.

## Safety and limits

- Commands run with argument arrays, never through a shell. The binary is found in this order: `icm.path`, bundled binary, managed download, `PATH`, common install folders.
- `icm init` never overwrites files. `icm connect claude` also writes `~/.claude/skills/icm-guide/SKILL.md`, so the extension asks first.
- MCP setup writes only project config files, and only the `icm` server entry. Existing servers, settings, comments, and trailing commas are preserved. A config file that is not valid JSON is left untouched and an error is shown. The extension never edits global agent config files.
- The editor MCP provider starts `icm mcp` through the editor's own MCP API from the project root. `icm mcp` is a local stdio server with no network calls.
- `icm clean`, `icm guide`, `icm init`, `icm connect`, and `icm hook install` ask for confirmation.
- Lessons are plain Markdown and may contain secrets from code or logs. The extension shows the lesson text before save. Review lessons before you commit.
- The live graph panel starts `icm graph serve` on a free localhost port and stops it when the panel closes or the extension deactivates. In remote workspaces the URL is mapped with `vscode.env.asExternalUri`, and only that forwarded host is allowed with `--allow-host`. The server listens on `127.0.0.1` only and rejects other `Host` headers.
- **Check for CLI Updates** compares the CLI in use with the newest stable GitHub release, asks before installing, verifies SHA-256, caps downloads at 64 MiB, and writes the binary through a temporary file. For a bundled CLI, update the extension instead. For an `icm.path` binary, update that file with your own install method.
- MCP config files are written atomically (temporary file, then rename), so an interrupted write never leaves a half-written config. Tool arguments are validated against the documented options and passed after `--` where the CLI supports it.
- The graph panel reuses the dashboard built into the `icm` binary (`graph.html` and `icm graph serve`). The sidebar is a React webview.
- The extension requires VS Code 1.96 or newer for the best proxy support. Remote windows install the extension on the remote host, so the CLI also runs there.
- The extension does not support Restricted Mode.

## Development

```bash
cd editors/vscode
npm install
npm run build          # bundle extension and React sidebar
npm run typecheck
npm test               # unit tests plus real CLI integration tests
npm run build:production && vsce package --no-dependencies
```

The integration tests use the binary at `bin/icm` (or `ICM_TEST_BINARY`). Build it first from the repository root with `make build`.

Extension host tests run the extension inside VS Code:

```bash
npm run test:vscode
```

UI end-to-end and performance tests:

```bash
make build             # from the repository root: builds bin/icm
npm run test:e2e:ui       # real VS Code window, Playwright, screenshots in out/e2e/
npm run test:e2e:controls # full controls test: setup, every button, tools, MCP, graph, commands
# out/e2e/docs-*.png are the dark and light sidebar shots shown in this README
npm run test:perf      # bundle size and CLI latency budgets
```

Package all platform VSIX files (needs `make release` in the repository root and `vsce` on `PATH`):

```bash
npm run package:all
```
