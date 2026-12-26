# VS Code

VS Code is an agent-first editor. GitHub Copilot in VS Code reads repository instructions from `.github/copilot-instructions.md` and `AGENTS.md`. The ICM extension is also available for VS Code and its forks.

## Setup

```bash
cd your-project
icm init --harness vscode
```

or later:

```bash
icm connect vscode
```

This ensures these files exist if missing:

- `AGENTS.md` (shared rules)
- `.github/copilot-instructions.md` (Copilot repository instructions)

## Detection hints

- `TERM_PROGRAM=vscode` (case-insensitive)
- `VSCODE_PID`, `VSCODE_IPC_HOOK`, `VSCODE_IPC_HOOK_CLI`, `VSCODE_CWD`
- Parent process name for VS Code, such as `/Applications/Visual Studio Code.app/Contents/MacOS/Code`, `code`, `code-insiders`, or `Code.exe`

VS Code forks can set the same terminal variables. If your tool is detected as `vscode`, run `icm connect` with the right harness name.

## Using the CLI in the terminal

Open the VS Code integrated terminal and run:

```bash
icm session
icm guide
icm remember "lesson text" <stage>
icm graph update .
icm clean
```

## Extension

Install **ICM Agent Memory** from the Visual Studio Marketplace or Open VSX. The sidebar shows stages, lessons, and the graph. See [VS Code Extension](../../editors/vscode/README.md).

The extension also controls MCP setup. The **MCP** tab tests `icm mcp`, registers ICM with the agent in the current VS Code window through the MCP provider API, and adds or removes the `icm` server in `.vscode/mcp.json` (VS Code/Copilot) and the project configs for Cursor, Claude Code, and Gemini CLI. The extension does not edit global config files, such as `~/.codex/config.toml`.
