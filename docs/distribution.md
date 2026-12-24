# Distribution and listings

Plan to list ICM on skill and MCP directories, and to launch it. Listing is free on every platform in phases 1 to 3. Do not pay for listings now.

## Status

| Platform | Type | Action | Cost | Status |
|----------|------|--------|------|--------|
| [skills.sh](https://skills.sh) | Skill directory | Install with the skills CLI so the repo is indexed | Free | Waiting for indexing |
| [ClawHub](https://docs.openclaw.ai/clawhub/publishing) | Skill registry | Publish a skill folder with the ClawHub CLI | Free | Live (`icm-guide@1.0.0`) |
| [MCP Market](https://mcpmarket.com/submit) | MCP and skill directory | Submit the GitHub repo | Paid | Skipped ($29) |
| [Glama](https://glama.ai/mcp/servers) | MCP directory | Add the GitHub repo | Free | Needs login |
| [MCP.Directory](https://mcp.directory/submit) | MCP directory | Submit the GitHub repo | Free | Submitted |
| [mcpservers.org](https://mcpservers.org/submit) | MCP directory | Submit the GitHub repo | Free | Live |
| [Cline MCP Marketplace](https://github.com/cline/mcp-marketplace/issues/new/choose) | MCP directory | Open an issue with the repo and logo | Free | Submitted (issue #5307) |
| [Cursor Directory](https://cursor.directory/mcp) | MCP directory | Submit the GitHub repo | Free | Ready to submit |
| [LobeHub](https://lobehub.com/mcp) | MCP directory | Publish with the LobeHub CLI | Free | Published (`icm-agent-memory@1.3.3`, processing) |
| [Tessl](https://tessl.io) | Skill registry | Publish a plugin | Free | Later |
| [Official MCP Registry](https://registry.modelcontextprotocol.io/) | MCP registry | Publish with `mcp-publisher` after a package exists | Free | Later |
| [Docker MCP Catalog](https://hub.docker.com/mcp) | MCP catalog | Open a pull request with a Dockerfile | Free | Later |

## Phase 1: skill directories

### skills.sh

skills.sh has no upload form. It indexes a public repo after someone installs it with the skills CLI. The root `SKILL.md` now has the required `name` and `description` frontmatter.

1. Run this once from a test folder:

   ```bash
   npx skills add Akashdeep-Patra/icm-agent-memory
   ```

2. Check that `icm-guide` installs and that `SKILL.md` is found.
3. Wait a few days, then search for the repo at `skills.sh/Akashdeep-Patra/icm-agent-memory`.
4. Put the command in the README and launch posts so more people trigger indexing.

### ClawHub

1. Install the ClawHub CLI and run `clawhub login`.
2. Make a clean skill folder with `SKILL.md` and `ICM_RULES.md` from this repo.
3. Publish:

   ```bash
   clawhub skill publish ./icm-guide --slug icm-guide --name "ICM Agent Memory" --changelog "Initial release"
   ```

4. Wait for the automated security check to pass.

Status: `icm-guide@1.0.0` is published. The security scans passed.

### MCP Market

Use the submit form at https://mcpmarket.com/submit. Pick "Agent Skill" and paste the repository URL. Do not choose the paid option.

## Phase 2: MCP directories

These directories accept a GitHub repo and your install steps. That fits `icm mcp` because it is a local stdio server.

Submit the same repository URL to each:

- Glama: https://glama.ai/mcp/servers (use "Add MCP Server")
- MCP.Directory: https://mcp.directory/submit
- MCP Market: https://mcpmarket.com/submit (pick "MCP Server"; paid, skipped)
- mcpservers.org: live at https://mcpservers.org/servers/akashdeep-patra/icm-agent-memory. README has the badge.
- Cursor Directory: https://cursor.directory/mcp
- Cline: https://github.com/cline/mcp-marketplace/issues/new/choose

The Cline issue needs:

- GitHub repo URL: `https://github.com/Akashdeep-Patra/icm-agent-memory`
- Logo: `https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/docs/brand/icon-400.png`
- Reason: a local-first memory and code graph tool for coding agents, with an optional stdio MCP server and one-line install for macOS, Linux, and Windows.

After Glama lists the server, open a pull request to `punkpeye/awesome-mcp-servers` with the Glama score badge. Then do the same for `wong2/awesome-mcp-servers` if its format allows it.

## Phase 3: launch

Do one launch after the listings are live.

- Show HN: title `Show HN: ICM – local agent memory and code graph in one binary`. Link the repo. Write a short first comment on the problem, the design, and the benchmarks.
- Product Hunt: use a demo recording and the hero image.
- Reddit: post to r/mcp, r/ClaudeAI, r/cursor, r/LocalLLaMA, and r/golang. Share the problem and the workflow, not just a link.
- X and LinkedIn: a 30 to 60 second screen recording of `icm init`, `icm remember`, and `icm graph query`.
- GitHub topics: `agent-memory`, `ai-agents`, `cli`, `code-graph`, `developer-tools`, `golang`, `graph-visualization`, `knowledge-graph`, `local-first`, `static-binary`, `mcp`, `mcp-server`, `agent-skills`, `claude-code`, `cursor`, `codex`.

## Phase 4: later

- Official MCP Registry: it needs an npm, PyPI, NuGet, Docker, or MCPB package, or a remote URL. ICM is a Go binary. Publish a Docker image or an MCPB bundle first, then run `mcp-publisher init`, `mcp-publisher login`, and `mcp-publisher publish`.
- Docker MCP Catalog: open a pull request to `docker/mcp-registry` with a `server.yaml` and a Dockerfile.
- Tessl: publish after the first listings and launch.
- LobeHub: published with `lhm plugin publish`. The manifest is `lhm.plugin.json` in the repo root.
- Skip paid options such as mcp.so. PulseMCP submissions are paused.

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
