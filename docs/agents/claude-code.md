# Claude Code

Claude Code reads `CLAUDE.md` from the project root and can load skills from `~/.claude/skills/`.

## Setup

```bash
cd your-project
icm init --harness claude
```

During `init`, `CLAUDECODE=1` is usually set inside Claude Code, so `icm init --harness auto` also detects Claude.

What this does:

- Creates `CLAUDE.md` with project rules if it is missing.
- Creates the five ICM folders, `LESSONS.md`, `AGENTS.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`, and the Cursor rule.
- Does not touch global files by default.

To copy the skill explicitly, opt in with `--with-global` (writes `~/.claude/skills/icm-guide/SKILL.md` when `~/.claude` exists):

```bash
icm connect claude --with-global
```

## Start of session

Claude Code reads `CLAUDE.md` automatically. The rules tell it to run:

```bash
icm session
```

That prints saved lessons and the stage files.

If the skill is installed and your Claude Code setup supports skill invocation, `/icm-guide` is available. The commands work without the skill.

## Saving lessons and using the graph

After a stage or a useful discovery:

```bash
icm remember "Learned that the API needs a trailing slash" 03-implementation
```

Build the graph and open the visualization:

```bash
icm graph update .
open graphify-out/graph.html
```

`icm remember` also refreshes `graphify-out/graph.json` best-effort. Use `icm graph query`, `explain`, or `affected` to inspect the graph from the terminal.

## Detection hints

Set by Claude Code or checked from the environment/process:

- `CLAUDECODE`
- `CLAUDE_CODE_ENTRYPOINT`
- `CLAUDE_CODE`
- Parent process name containing `claude`

## Windows

Use `icm` in PowerShell. The skill path is `%USERPROFILE%\.claude\skills\icm-guide\SKILL.md`.

## Files

| Path | Purpose |
|------|---------|
| `CLAUDE.md` | Project rules for Claude Code |
| `AGENTS.md` | Full shared rules and guardrails |
| `SKILL.md` | Skill definition and workflow details |
| `~/.claude/skills/icm-guide/SKILL.md` | Installed skill copy |
| `graphify-out/memory/LESSONS.md` | Shared lessons |
| `graphify-out/graph.json` | Shared graph data |

Do not edit global Claude configuration by hand for this tool. Only the skill file above is written outside the project, and only when you run `connect claude --with-global` or opt in in the extension.
