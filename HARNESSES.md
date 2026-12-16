# Using icm-agent-memory with different agent harnesses

This repo keeps memory in plain files and runs through simple commands. It does not depend on one agent tool, an MCP server, a database, or an API key.

Use `icm <command>` when the Go binary is installed. In a clone without the binary, use `./icm-memory.sh <command>` instead. The wrapper needs bash and Python 3; the binary has no runtime dependencies.

## Quick reference

| Harness | Auto-read file | Connect command | Manual fallback |
|---------|----------------|-----------------|-----------------|
| Claude Code | `CLAUDE.md`, `~/.claude/skills/icm-guide/SKILL.md` | `icm connect claude` | Paste `AGENTS.md` into project instructions |
| Cursor | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | `icm connect cursor` | Add the rule in Cursor Settings → Rules |
| Codex | `AGENTS.md` | `icm connect codex` | Paste `AGENTS.md` into custom instructions |
| Gemini CLI | `GEMINI.md` | `icm connect gemini` | Add `GEMINI.md` as a context file |
| Any other harness | `AGENTS.md` (if it reads it) | `icm connect agents` | Give the agent the prompt below |

## Start a new repository

```bash
cd your-project
icm init --harness auto
```

`init` creates the ICM folders, `LESSONS.md`, and all rule files. It never overwrites existing files.

In a clone without the binary, run `./install.sh` once in the cloned repo. The wrapper runs against that repo only.

## Auto-detect the harness

```bash
icm detect     # prints: claude, cursor, codex, gemini, or unknown
icm session    # detect + rule file + recent lessons + stages
icm connect    # connect using the detected harness (falls back to agents)
```

`detect` checks environment variables first, then parent process names up to five levels. It is a best-effort hint, not a plugin protocol. If it cannot detect the harness, it prints `unknown` and the system uses `AGENTS.md` and the same commands.

Detection hints:

- **Claude Code**: `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT`, `CLAUDE_CODE`, process name `claude`
- **Cursor**: `CURSOR_TRACE_ID`, `CURSOR_AGENT`, `TERM_PROGRAM=cursor`, process name `cursor`
- **Codex**: `CODEX_HOME`, `CODEX_SANDBOX`, `CODEX_THREAD_ID`, `CODEX_MANAGED_BY_NPM`, process name `codex`
- **Gemini CLI**: `GEMINI_CLI`, `GEMINI_CLI_VERSION`, `GCLI_SESSION_ID`, process name `gemini`

## Claude Code

1. Run `icm init --harness claude`, or `./install.sh` plus `./icm-memory.sh connect claude` in a clone.
2. This keeps `CLAUDE.md` in the project and copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`.
3. Start Claude Code in the repo. It reads `CLAUDE.md` automatically. If slash commands are enabled and the skill is installed, `/icm-guide` works.
4. Without the skill, Claude Code can still run `icm session`, `icm remember`, `icm clean`, and `icm guide`.

During `icm init`, the skill is copied only if `~/.claude` already exists. Run `icm connect claude` to copy it explicitly.

## Cursor

1. Open the repo in Cursor. Cursor reads `.cursor/rules/icm-agent-memory.mdc` automatically because the rule has `alwaysApply: true`.
2. Run `icm connect cursor` to confirm the rule file and `AGENTS.md` are in place.
3. In Cursor's terminal or agent, use `icm session`, `icm remember`, `icm clean`, and `icm guide`.
4. Manual connection: open Cursor Settings → Rules, add a project rule, and paste the content of `AGENTS.md`.

## Codex

1. Codex reads `AGENTS.md` from the project root.
2. Run `icm connect codex` to confirm it exists.
3. Manual connection: paste the content of `AGENTS.md` into Codex custom instructions if your setup does not read project files.
4. Headless and CI runs can call the binary directly.

## Gemini CLI

1. Gemini CLI reads `GEMINI.md` from the project root.
2. Run `icm connect gemini` to confirm it exists.
3. Manual connection: add `GEMINI.md` to your context files if your setup does not load it automatically.

## Any other harness

If the harness reads `AGENTS.md`, no extra step is needed. If it reads no rule files, give the agent this instruction:

> Use the plain-file memory system in this repo. Run `icm session` at session start, `icm remember "lesson" <stage>` after each ICM stage, and `icm clean` after a task. Never delete `icm/` or `graphify-out/memory/LESSONS.md`. Do not edit shell profiles or global config. No network or API keys are needed.

Or paste the content of `AGENTS.md` into the agent's system prompt or project instructions.

## Self-contained binary

The Go binary `icm` has the same commands and embedded templates. It needs no Python or bash, so it works on Windows too.

```bash
icm init --harness auto    # set up this repo (writes only missing files)
icm connect auto           # connect to the detected harness
icm session                # start of session
icm doctor                 # check guardrails
```

Each `./icm-memory.sh <command>` below also works as `icm <command>` when the binary is installed.

## Commands every harness can use

```bash
icm session                                      # start of session
icm guide                                        # run the ICM workflow
icm remember "lesson text" 05-reflection         # save a lesson
icm recall                                       # print saved lessons
icm clean                                        # remove stale artifacts
icm status                                       # show project, harness, graphify and lesson state
icm doctor                                       # check guardrails
icm hook install                                 # optional git post-commit cleanup
```

In a clone without the binary, use `./icm-memory.sh <command>` with the same arguments. The wrapper does not have `init` or `version`.

## Guardrails that make this portable

- **No harness lock-in**: plain files and simple commands only. No MCP server, database, or API key.
- **Safe cleanup**: removes only generated artifacts inside the repo. Skips `.git`. Refuses `/`, the Windows volume root, and the home directory.
- **No global edits**: scripts never edit shell profiles. `connect claude` only writes `~/.claude/skills/icm-guide/SKILL.md` when you ask for it.
- **No clobber**: `init` and `connect` never overwrite existing files; `hook install` refuses to overwrite a foreign post-commit hook.
- **No false claims**: a command is done only when it exits 0.
- **Works from any folder**: the binary walks up to the folder containing `icm/`; `./icm-memory.sh` finds the repo root from its own path.

## Tested behavior

- `detect` returns `claude` when `CLAUDECODE=1` is set, `cursor` when `CURSOR_TRACE_ID` is set, `codex` when `CODEX_HOME` is set, `gemini` when `GEMINI_CLI=1` is set, and `unknown` with no hints.
- `session` prints the detected harness, its rule file, recent lessons, and ICM stages.
- `connect claude` copies `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`.
- `connect cursor`, `connect codex`, `connect gemini`, and `connect agents` confirm the matching rule file.
- `doctor` passes in an initialized repo and from a subfolder.
