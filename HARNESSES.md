# Using icm-agent-memory with different agent harnesses

This repo keeps memory in plain files and runs through shell commands. It does not depend on one agent tool, an MCP server, a database, or an API key.

There are two ways to connect it to a harness:

1. **Automatic**: the harness reads its own rule file in this repo (`CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, or `.cursor/rules/icm-agent-memory.mdc`). Many harnesses do this on their own when they open the project.
2. **Manual**: the agent runs one shell command at session start: `./icm-memory.sh session`. This command detects the harness and prints the rules and saved lessons. Any harness that can run shell commands can use it.

## Auto-detect the harness at runtime

```bash
./icm-memory.sh detect     # prints: claude, cursor, codex, gemini, or unknown
./icm-memory.sh session    # detect + rule file + recent lessons + next steps
./icm-memory.sh connect    # connect using the detected harness (falls back to AGENTS.md)
```

`detect` checks common environment variables and parent process names. This is a best-effort hint, not a plugin protocol. If it cannot detect the harness, it prints `unknown` and the system uses `AGENTS.md` and the shell commands. Nothing breaks.

Example: a harness sets `CLAUDECODE=1`. Then `./icm-memory.sh detect` prints `claude`, and `session` points to `CLAUDE.md`. With no hints, it prints `unknown` and points to `AGENTS.md`.

## Quick reference

| Harness | Auto-read file | Connect command | Manual fallback |
|---------|----------------|-----------------|-----------------|
| Claude Code | `CLAUDE.md`, `~/.claude/skills/icm-guide/SKILL.md` | `./icm-memory.sh connect claude` | Paste `AGENTS.md` content into the project instructions |
| Cursor | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | `./icm-memory.sh connect cursor` | Add the rule in Cursor Settings → Rules, or run the shell commands |
| Codex | `AGENTS.md` | `./icm-memory.sh connect codex` | Add `AGENTS.md` to the project, or paste it into custom instructions |
| Gemini CLI | `GEMINI.md` | `./icm-memory.sh connect gemini` | Add `GEMINI.md` to the project, or paste its content into context |
| Any other harness | `AGENTS.md` (if it reads it) | `./icm-memory.sh connect agents` | Give the agent the command list below |

## Claude Code

1. From the repo root, run `./install.sh` or `./icm-memory.sh connect claude`.
2. This keeps the project rule file `CLAUDE.md` and copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`.
3. Start Claude Code in the repo. It reads `CLAUDE.md` automatically. If you use slash commands, `/icm-guide` works when the skill is installed.
4. Without the skill, Claude Code can still run `./icm-memory.sh session`, `remember`, `clean`, and `guide`.

## Cursor

1. Open the repo in Cursor. Cursor reads `.cursor/rules/icm-agent-memory.mdc` automatically because the rule has `alwaysApply: true`.
2. Run `./icm-memory.sh connect cursor` to confirm the rule file is in place.
3. In Cursor's terminal or agent, the same shell commands work: `./icm-memory.sh session`, `remember`, `clean`, `guide`.
4. Manual connection: open Cursor Settings → Rules, add a new project rule, and paste the content of `AGENTS.md`.

## Codex

1. Codex reads `AGENTS.md` from the project root. It ships with this repo.
2. Run `./icm-memory.sh connect codex` to confirm.
3. Manual connection: paste the content of `AGENTS.md` into your Codex custom instructions if your setup does not read project files.

## Gemini CLI

1. Gemini CLI reads `GEMINI.md` from the project root. It ships with this repo.
2. Run `./icm-memory.sh connect gemini` to confirm.
3. Manual connection: add `GEMINI.md` to your context files if your setup does not load it automatically.

## Any other harness

If the harness reads `AGENTS.md`, no extra step is needed. If it reads no rule files, use the manual connection:

1. Give the agent this instruction:
   > Use the plain-file memory system in this repo. Run `./icm-memory.sh session` at session start, `./icm-memory.sh remember "lesson" <stage>` after each ICM stage, and `./icm-memory.sh clean` after a task. Never delete `icm/` or `graphify-out/memory/LESSONS.md`. Do not edit shell profiles. No network or API keys are needed.
2. Or paste the content of `AGENTS.md` into the agent's system prompt or project instructions.
3. The agent only needs to run shell commands. Nothing else is required.

## Self-contained binary

The Go binary `icm` has the same commands and embedded templates. It needs no Python or bash, so it works on Windows too.

```bash
icm init --harness auto    # set up this repo (writes only missing files)
icm connect auto           # connect to the detected harness
icm session                # start of session
icm doctor
```

Each `./icm-memory.sh <command>` below also works as `icm <command>` when the binary is installed.

## Commands every harness can use

```bash
./icm-memory.sh session                          # start of session
./icm-memory.sh guide                            # run the ICM workflow
./icm-memory.sh remember "lesson text" 05-reflection
./icm-memory.sh recall                           # print saved lessons
./icm-memory.sh clean                            # remove stale artifacts
./icm-memory.sh status                           # show project, harness, graphify and loop state
./icm-memory.sh doctor                           # check guardrails
./icm-memory.sh hook install                     # optional git post-commit cleanup
```

## Guardrails that make this portable

- **No harness lock-in**: plain files and shell commands only. No MCP server, database, or API key.
- **Safe cleanup**: removes only generated artifacts inside the repo. Skips `.git`. Refuses `/` and the home directory.
- **No global edits**: scripts never edit shell profiles. `connect claude` only writes `~/.claude/skills/icm-guide/SKILL.md` when you ask for it.
- **No clobber**: `hook install` refuses to overwrite a foreign post-commit hook.
- **No false claims**: a command is done only when it exits 0.
- **Works from any folder**: `./icm-memory.sh` finds the repo root from its own path.

## Tested behavior

- `./icm-memory.sh detect` returns `claude` when `CLAUDECODE=1` is set, `cursor` when `CURSOR_TRACE_ID` is set, `codex` when `CODEX_HOME` is set, `gemini` when `GEMINI_CLI=1` is set, and `unknown` with no hints.
- `./icm-memory.sh session` prints the detected harness, its rule file, recent lessons, and ICM stages.
- `./icm-memory.sh connect claude` copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`.
- `./icm-memory.sh connect cursor`, `connect codex`, `connect gemini`, and `connect agents` confirm the matching rule file.
- `./icm-memory.sh doctor` passes in the repo and from a subfolder.
