# Claude Code

Claude Code reads `CLAUDE.md` from the project root and can load skills from `~/.claude/skills/`.

## Setup with the binary

```bash
cd your-project
icm init --harness claude
```

During `init`, `CLAUDECODE=1` is usually set inside Claude Code, so `icm init --harness auto` also detects Claude.

What this does:

- Creates `CLAUDE.md` with project rules if it is missing.
- Creates the five ICM folders, `LESSONS.md`, `AGENTS.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`, and the Cursor rule.
- Copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md` when `~/.claude` exists.

To copy the skill explicitly (even when `~/.claude` does not exist yet):

```bash
icm connect claude
```

## Setup with the legacy scripts

```bash
./install.sh
./icm-memory.sh connect claude
```

`install.sh` copies the skill when `~/.claude` exists. `connect claude` always copies it.

## Start of session

Claude Code reads `CLAUDE.md` automatically. The rules tell it to run:

```bash
icm session
```

or

```bash
./icm-memory.sh session
```

That prints saved lessons and the stage files.

If the skill is installed and your Claude Code setup supports skill invocation, `/icm-guide` is available. The binary and wrapper commands work without the skill.

## Saving lessons

After a stage or a useful discovery:

```bash
icm remember "Learned that the API needs a trailing slash" 03-implementation
```

If Graphify is installed, `icm` also refreshes the code graph best-effort.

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

Do not edit global Claude configuration by hand for this tool. Only the skill file above is written outside the project, and only when you run `connect claude` or `install.sh`.
