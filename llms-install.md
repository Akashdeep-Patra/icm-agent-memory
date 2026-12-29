# ICM install guide for agents

ICM (agent memory) is a local-first memory and code graph tool for coding agents. It uses one static binary and plain files. It needs no database, API key, or network access.

## Install the `icm` binary

Pick one method:

```bash
# macOS and Linux
brew install Akashdeep-Patra/tap/icm

# macOS and Linux, no package manager
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh

# Any OS with Go 1.26 or newer
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

Windows users can use Scoop:

```bash
scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket
scoop install icm
```

Verify with `icm version`.

## Set up a repository

Run these commands in the repository root:

```bash
icm init --harness auto
icm doctor
icm session
```

`icm init` creates the five `icm/` stage folders, `graphify-out/memory/LESSONS.md`, and rule files for Claude Code, Cursor, Codex, Gemini CLI, VS Code, and generic agents. It never overwrites existing files. It never installs git hooks.

## Save and recall lessons

```bash
icm remember "Run migrations before integration tests" 03-implementation
icm remember --pin "Release only from green main" 05-reflection
icm recall
```

## Build and query the local graph

```bash
icm graph update .
icm graph query "where is authentication handled"
```

## Use the optional MCP server

`icm mcp` is a local stdio server. It exposes 41 tools, including the classic `recall_lessons`, `remember_lesson`, and `graph_query`. Start it from the repository root. See [MCP Tools](https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/mcp-tools.md) for the full list.

Claude Desktop or Claude Code style config:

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

Use the absolute path to `icm` if the client does not inherit your shell `PATH`.

## Cleanup and status

```bash
icm status
icm clean
```

## Requirements

- macOS, Linux, or Windows on amd64 or arm64
- No account, token, or network access
- The MCP server is optional. Core commands never need it.

## Links

- Repository: https://github.com/Akashdeep-Patra/icm-agent-memory
- Docs: https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/README.md
- License: MIT
