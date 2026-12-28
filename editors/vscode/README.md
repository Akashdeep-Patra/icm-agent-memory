# ICM Agent Memory for VS Code

[![VS Code Marketplace](https://img.shields.io/badge/VS%20Code-Marketplace-b0563a?labelColor=1f1d1a)](https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory)
[![Open VSX](https://img.shields.io/open-vsx/v/AkashdeepPatra/icm-agent-memory?labelColor=1f1d1a&color=b0563a)](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory)
[![Open VSX downloads](https://img.shields.io/open-vsx/dt/AkashdeepPatra/icm-agent-memory?labelColor=1f1d1a&color=b0563a)](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory)
[![Extension release](https://img.shields.io/github/v/release/Akashdeep-Patra/icm-agent-memory?filter=extension-v%2A&display_name=tag&label=release&labelColor=1f1d1a&color=b0563a)](https://github.com/Akashdeep-Patra/icm-agent-memory/releases?q=extension-v&expanded=true)

The human-side view of [ICM Agent Memory](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/README.md). See your stages and lessons, save lessons from code or a failing command, open the local code graph inside the editor, test and control MCP from the sidebar, and set up the `icm` CLI without leaving VS Code.

All memory logic stays in the `icm` Go binary. The extension calls the CLI and shows the result. It never edits `LESSONS.md`, `CONTEXT.md`, or `graph.json` directly.

| Stages and setup | Lessons |
|---|---|
| ![ICM sidebar with setup health and five stages](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-stages.png) | ![Lessons tab with lesson form, search, and pinned lessons](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-lessons.png) |
| **Tools** | **MCP control** |
| ![Tools tab with grouped ICM commands and run buttons](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-tools.png) | ![MCP tab with connection summary, agents, plan preview, and shared rule files](https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/assets/extension-mcp.png) |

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

- **Full setup from the sidebar.** When the `icm` CLI is missing, a one-time prompt asks before downloading it. It can install the CLI, initialize the repository, connect an agent, and run `icm doctor` in one path. You can also install only the CLI.
- **Sidebar with stages and lessons.** Five stages with the active one marked. Search lessons, filter by stage, save a lesson with a stage and pin. Every lesson opens its line in `LESSONS.md`. Running **Session brief** shows a spinner on the button and the result below it.
- **Remember from the editor.** Select code, right-click, and choose **ICM: Remember Selection as Lesson**.
- **Graph inside the editor.** Open `graphify-out/graph.html` as a snapshot, or start a live view with `icm graph serve --port 0`. Right-click a symbol for **Explain** and **Show impact**.
- **Status bar.** Setup health, lesson count, and graph age at a glance. Click to open the sidebar or fix setup.
- **Lesson from a failure.** When a terminal command fails and shell integration is active, the extension offers to save a lesson. It never saves without your click.
- **Every ICM command.** A Tools tab lists all commands: session, recall, guide, clean, status, doctor, detect, init, connect, graph update, query, explain, path, affected, top nodes, export, benchmark, cluster, label, auto status/run/enable/disable, hook install/uninstall, MCP info, and version.
- **MCP control.** The MCP tab has three sections: **This editor**, **Agents**, and **Shared rule files**, with a top summary such as "2 configured, 1 verified, 1 needs attention". It never uses one "Connected" label. **Configured — not tested** means the entry is valid; **Verified** means the real command passed an MCP handshake, tool list, `recall_lessons`, version, workspace root, and latency check; **Needs attention** shows the reason and a Fix/Repair action. **Connect agents** opens a plan with one checkbox per agent, the files it will change, and a diff. Writes preserve JSONC comments and key order, use a shared workspace lock and conflict check, and support Undo. VS Code uses the provider by default; **Write .vscode/mcp.json (shared)** is explicit opt-in and duplicates show Needs attention. Codex gets **Copy Codex snippet**; the extension does not edit `~/.codex/config.toml`.
- **Custom UI.** The sidebar uses React with a small accessible component layer and the Paper & Clay theme: tab keyboard navigation, labelled fields, focus rings, and light, dark, and high-contrast support.

## Install

Install **ICM Agent Memory** from the [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory) or [Open VSX](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory), or run:

```bash
code --install-extension AkashdeepPatra.icm-agent-memory      # VS Code
cursor --install-extension AkashdeepPatra.icm-agent-memory    # Cursor
```

The same package works in VS Code, Cursor, Windsurf, VSCodium, and other VS Code based editors. It runs as a workspace extension, so it works over SSH, WSL, Dev Containers, and Codespaces.

Extension `0.9.0` is tested with CLI `v1.9.0` and works with any CLI `v1.3.3` or newer. The **Open Workspace** command needs CLI `1.9.0` or newer. MCP features need CLI `1.3.3` or newer (`icm mcp`). Connection Test and Repair with a pinned workspace need CLI `v1.6.0` or newer. The extension and the CLI have separate versions and release tags. See [CHANGELOG.md](CHANGELOG.md) for extension history and [RELEASING.md](../../RELEASING.md#vs-code-extension-releases) for release steps.

Choose one CLI path:

1. **Bundled.** Platform packages such as `icm-agent-memory-darwin-arm64.vsix` include the `icm` binary. Nothing else to install.
2. **Extension-managed download.** In the general package, open a trusted folder. The extension asks once per workspace to install the CLI and set up the repository. It downloads the release binary for your platform, checks its SHA-256 against the release `SHA256SUMS` file (64 MiB limit), and stores the binary in the extension storage folder. You can also choose **Install CLI Only** or click **Install CLI & Set Up** in the sidebar.
3. **Your own install.** Install `icm` with Homebrew, Scoop, winget, or Go, or set `icm.path`. See [Installation](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/installation.md).

## Use it

1. Open a project folder. Trust the workspace when VS Code asks; the extension runs the CLI on repository files and requires Workspace Trust.
2. Open the ICM icon in the activity bar.
3. Click **Install CLI & Set Up** when the general package asks, or **Set Up Repository** when the CLI is already available.
4. Save a lesson in the **Lessons** tab, or select code and right-click **ICM: Remember Selection as Lesson**.
5. Open the **Graph** panel. Use **Build graph**, then open the snapshot or the live view.
6. Use the **Tools** tab for every other command. Output goes to the **ICM Agent Memory** output channel.
7. Open the **MCP** tab to test `icm mcp`, check that the agent in this editor can see ICM, and connect or remove project MCP configs for other clients. Codex CLI uses its global `~/.codex/config.toml`; the extension does not edit global config files.
8. Run **ICM: Open Workspace (Memory, Graph, Handoffs)** to view memory, conflicts, handoffs, stages, graph, skills, sessions, and AI summaries in an editor panel. It needs CLI `1.9.0` or newer (`icm ui`).

## Links

- [Main project README](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/README.md)
- [VS Code agent guide](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/agents/vscode.md)
- [Releasing](../../RELEASING.md) · [Testing](../../TESTING.md) · [Project management](../../docs/project-management.md)

## MCP

`icm mcp` is an optional local stdio MCP server. It exposes 41 tools, including `recall_lessons`, `remember_lesson`, `graph_query`, `memory_save`, `memory_search`, `memory_check_conflicts`, `handoff_create`, `knowledge_topics`, `skills_list`, `stage_get`, `session_brief`, `ai_status`, `ai_summarize`, `ai_proposals`, and `ai_review_proposal`. See [MCP Tools](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/mcp-tools.md) for the full list. The extension's **MCP** tab controls it:

- **This editor** shows the VS Code MCP provider status separately from project config files. The provider starts the CLI with `mcp --root <workspace>`. **Test MCP server** starts the CLI, runs `initialize`, `tools/list`, and `recall_lessons`, and shows tools and latency.
- **Agents** shows one row per adapter (VS Code/Copilot, Cursor, Claude Code, Gemini CLI, Codex, and generic AGENTS.md) with external evidence, an honest state label, and Test, Open file, Repair, Remove, and Connect/Copy Codex snippet actions. Detection evidence is env vars, installed extensions, and user config folders; files ICM writes are never evidence. Global paths such as `~/.claude/skills/icm-guide/SKILL.md` need the explicit opt-in checkbox in the plan. Remove deletes only ICM entries and deletes a copied skill only when its content still matches the ICM template.
- **Shared rule files** shows each shared rule file as Created by ICM, Custom, or Missing. Created by ICM appears only when the file still matches the template.
- Commands: `icm.mcpTest`, `icm.mcpConnect`, `icm.mcpDisconnect`, `icm.mcpRefresh`, `icm.mcpPlan`, `icm.mcpUndo`, `icm.mcpRepair`, `icm.mcpCopyCodex`, and `icm.mcpInfo`.

MCP control needs CLI `1.3.3` or newer for `icm mcp`. Per-agent verification and `--root` need the CLI that includes those options. The extension does not edit global config files automatically. Codex CLI reads `~/.codex/config.toml`; use **Copy Codex snippet** and add the section yourself.

## Commands

All commands are in the Command Palette under **ICM**:

`icm.open`, `icm.installCli`, `icm.updateCli`, `icm.setup`, `icm.init`, `icm.connect`, `icm.remember`, `icm.rememberSelection`, `icm.openStage`, `icm.openLessons`, `icm.searchLessons`, `icm.openWorkspace`, `icm.refresh`, `icm.graphOpen`, `icm.graphLive`, `icm.graphUpdate`, `icm.graphExplain`, `icm.graphAffected`, `icm.graphQuery`, `icm.graphPath`, `icm.graphGodNodes`, `icm.graphStatus`, `icm.graphExport`, `icm.graphBenchmark`, `icm.session`, `icm.recall`, `icm.guide`, `icm.clean`, `icm.status`, `icm.doctor`, `icm.detect`, `icm.autoStatus`, `icm.autoEnable`, `icm.autoDisable`, `icm.autoRunDryRun`, `icm.hookInstall`, `icm.hookUninstall`, `icm.mcpInfo`, `icm.mcpTest`, `icm.mcpConnect`, `icm.mcpDisconnect`, `icm.mcpRefresh`, `icm.mcpPlan`, `icm.mcpUndo`, `icm.mcpRepair`, `icm.mcpCopyCodex`, `icm.version`.

## Settings

| Setting | Default | Effect |
|---------|---------|--------|
| `icm.path` | empty | Path to the `icm` executable. Empty uses the bundled binary, then the managed download, then `PATH` and common install folders. |
| `icm.showStatusBar` | `true` | Show setup health, lesson count, and graph age in the status bar. |
| `icm.autoRefresh` | `true` | Refresh the sidebar when ICM files change. |
| `icm.releaseVersion` | `latest` | Release tag or `latest` used by **Install CLI** and full setup. |
| `icm.promptFullSetup` | `true` | Ask once per workspace to install the `icm` CLI and set up the repository when the CLI is missing. |
| `icm.updatePolicy` | `prompt` | `off` disables automatic checks. `prompt` checks once per day on startup and asks before updating. `auto` also installs CLI updates without asking when the CLI is managed, on `PATH`, or in a common install folder. |

`icm.path` is a restricted configuration. Workspace values are ignored until the workspace is trusted.

## Safety and limits

- Commands run with argument arrays, never through a shell. The binary is found in this order: `icm.path`, bundled binary, managed download, `PATH`, common install folders.
- `icm init` never overwrites files. `icm connect claude --with-global` writes `~/.claude/skills/icm-guide/SKILL.md`; the CLI and extension ask or opt in first.
- MCP setup uses a visible plan and diff. It writes only the `icm` server entry and preserves comments, key order, unrelated settings, and trailing commas. If a file changed since the plan was made, the write is skipped and reported. Broken JSON is never overwritten. A global path needs an explicit opt-in checkbox; a custom file is never overwritten.
- Each agent Test reads that agent's actual config entry, runs its exact command, args, and workspace path, and checks initialize, expected tools, `recall_lessons`, version, workspace root, and latency. The test proves the MCP server, not that an agent session is active.
- The editor MCP provider starts `icm mcp --root <workspace>` through the editor's own MCP API. `icm mcp` is a local stdio server with no network calls.
- `icm clean`, `icm guide`, `icm init`, `icm connect`, and `icm hook install` ask for confirmation.
- Lessons are plain Markdown and may contain secrets from code or logs. The extension shows the lesson text before save. Review lessons before you commit.
- The live graph panel starts `icm graph serve` on a free localhost port and stops it when the panel closes or the extension deactivates. In remote workspaces the URL is mapped with `vscode.env.asExternalUri`, and only that forwarded host is allowed with `--allow-host`. The server listens on `127.0.0.1` only and rejects other `Host` headers.
- **Check for Updates** compares the CLI in use, the CLI this extension is tested with (`icm.cliVersion`), and the newest stable CLI and extension releases. Extension and CLI releases are independent. The extension is tested with CLI `1.9.0` and works with any CLI `1.3.3` or newer. A newer CLI is supported and never asks for an extension update. The sidebar health strip, footer, status bar tooltip, and **Version check** card show the extension version, tested CLI version, minimum CLI version, and selected CLI version separately.
- CLI selection order is `icm.path`, extension-managed CLI, `PATH`, common install folders, then the bundled CLI as a fallback. CLI updates download the newest stable CLI release into the extension-managed folder, which wins over the bundled copy without changing it. Extension updates open the extension page and are offered only when a newer extension release exists. A binary set by `icm.path` points to `icm.path` settings or the install docs. Every CLI download asks before installing unless `icm.updatePolicy` is `auto` and the CLI is managed, on `PATH`, in a common folder, or bundled; in those cases the update installs into the extension-managed folder and leaves an existing copy untouched. Downloads are verified with SHA-256, capped at 64 MiB, and written through a temporary file.
- Startup checks run at most once per day when `icm.updatePolicy` is `prompt` or `auto`, and each available version is prompted once until you run **Check for Updates** again. `off` disables automatic checks but keeps the manual command.
- Full setup asks for consent before any download or file write. It refuses untrusted workspaces, missing folders, and an invalid `icm.path`. It downloads only from GitHub Releases, checks `SHA256SUMS`, caps downloads at 64 MiB, and writes the binary atomically. It runs `icm init --harness auto` (existing files are not overwritten), connects one agent, and runs `icm doctor`. The prompt appears once per workspace; set `icm.promptFullSetup` to `false` to turn it off. A second setup or install cannot start while one is running.
- MCP config files use a shared workspace lock with PID/time/token and stale-lock recovery, a conflict check, and atomic replace via a temporary file, so an interrupted write never leaves a half-written config. Tool arguments are validated against the documented options and passed after `--` where the CLI supports it.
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
npm run test:e2e:install  # fresh VSIX install with no CLI: prompt, cancel, full setup, guardrails
# out/e2e/docs-*.png are the dark and light sidebar shots shown in this README
npm run test:perf      # bundle size and CLI latency budgets
```

Package all platform VSIX files (needs `make release` in the repository root and `vsce` on `PATH`):

```bash
npm run package:all
```
