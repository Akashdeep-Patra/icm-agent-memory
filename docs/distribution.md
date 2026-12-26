# Distribution and listings

Plan to list ICM on skill and MCP directories, and to launch it. Listing is free on every platform in phases 1 to 3. Do not pay for listings now.

## Status

| Platform | Type | Action | Cost | Status |
|----------|------|--------|------|--------|
| [ClawHub](https://docs.openclaw.ai/clawhub/publishing) | Skill registry | Publish a skill folder with the ClawHub CLI | Free | Live (`icm-guide@1.0.0`) |
| [mcpservers.org](https://mcpservers.org/submit) | MCP directory | Submit the GitHub repo | Free | Live |
| [LobeHub](https://lobehub.com/mcp) | MCP directory | Publish with the LobeHub CLI | Free | Published (`icm-agent-memory@1.3.3`) |
| [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory) and [Open VSX](https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory) | VS Code extension | Run the `extension-publish` workflow from `editors/vscode/` | Free | Live (`AkashdeepPatra.icm-agent-memory@0.1.0`) |

## Phase 1: skill directories

### ClawHub

1. Install the ClawHub CLI and run `clawhub login`.
2. Make a clean skill folder with `SKILL.md` and `ICM_RULES.md` from this repo.
3. Publish:

   ```bash
   clawhub skill publish ./icm-guide --slug icm-guide --name "ICM Agent Memory" --changelog "Initial release"
   ```

4. Wait for the automated security check to pass.

Status: `icm-guide@1.0.0` is published. The security scans passed.

## Phase 2: MCP directories

These directories accept a GitHub repo and your install steps. That fits `icm mcp` because it is a local stdio server.

- mcpservers.org: live at https://mcpservers.org/servers/akashdeep-patra/icm-agent-memory. README has the badge.
- LobeHub: live at `icm-agent-memory@1.3.3`. Published with `lhm plugin publish`. The manifest is `lhm.plugin.json` in the repo root.

## Phase 3: launch

Do one launch.

- Show HN: title `Show HN: ICM – local agent memory and code graph in one binary`. Link the repo. Write a short first comment on the problem, the design, and the benchmarks.
- Product Hunt: use a demo recording and the hero image.
- Reddit: post to r/mcp, r/ClaudeAI, r/cursor, r/LocalLLaMA, and r/golang. Share the problem and the workflow, not just a link.
- X and LinkedIn: a 30 to 60 second screen recording of `icm init`, `icm remember`, and `icm graph query`.
- GitHub topics: `agent-memory`, `ai-agents`, `cli`, `code-graph`, `developer-tools`, `golang`, `graph-visualization`, `knowledge-graph`, `local-first`, `static-binary`, `mcp`, `mcp-server`, `agent-skills`, `claude-code`, `cursor`, `codex`.

## Listing copy

### Short description

> Portable agent memory for coding agents. Stage folders, plain-file lessons, a local code graph, safe cleanup, and an optional local MCP server. One static binary for macOS, Linux, and Windows.

### What it does

- Keeps project context in five stage folders
- Saves and recalls project lessons in plain files
- Builds a local knowledge graph from code and docs
- Removes stale artifacts safely
- Serves memory and graph queries over local MCP
- Connects to Claude Code, Cursor, Codex, and Gemini CLI

### Tags

`mcp`, `mcp-server`, `agent-memory`, `agent-skills`, `ai-agents`, `claude-code`, `cursor`, `codex`, `golang`, `developer-tools`, `code-graph`, `local-first`, `knowledge-graph`, `cli`

### Install

```bash
brew install Akashdeep-Patra/tap/icm
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

### MCP config

```json
{
  "mcpServers": {
    "icm": {
      "command": "icm",
      "args": ["mcp"]
    }
  }
}
```
