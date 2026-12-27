# Agent Overview

`icm-agent-memory` works with any agent that can read project files or run shell commands. There is no plugin, database, or API key. An optional local `icm mcp` server is available for MCP clients.

## Support matrix

| Agent | Rule file read automatically | Connect command | Detection hints |
|-------|------------------------------|-----------------|-----------------|
| [Claude Code](claude-code.md) | `CLAUDE.md`, optional `~/.claude/skills/icm-guide/SKILL.md` | `icm connect claude` (add `--with-global` for the skill) | `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT`, `CLAUDE_CODE`, process name `claude` |
| [Cursor](cursor.md) | `.cursor/rules/icm-agent-memory.mdc`, `AGENTS.md` | `icm connect cursor` | `CURSOR_TRACE_ID`, `CURSOR_AGENT`, `TERM_PROGRAM=cursor`, process name `cursor` |
| [Codex](codex.md) | `AGENTS.md` | `icm connect codex` | `CODEX_HOME`, `CODEX_SANDBOX`, `CODEX_THREAD_ID`, `CODEX_MANAGED_BY_NPM`, process name `codex` |
| [Gemini CLI](gemini-cli.md) | `GEMINI.md` | `icm connect gemini` | `GEMINI_CLI`, `GEMINI_CLI_VERSION`, `GCLI_SESSION_ID`, process name `gemini` |
| [VS Code](vscode.md) | `.github/copilot-instructions.md`, `AGENTS.md` | `icm connect vscode` | `TERM_PROGRAM=vscode`, `VSCODE_PID`, `VSCODE_IPC_HOOK`, `VSCODE_IPC_HOOK_CLI`, `VSCODE_CWD`, process name `code` or `Code.exe` |
| [Any other agent](generic-agents.md) | `AGENTS.md` (if it reads it) | `icm connect agents` | fallback `unknown` |

## How connection works

`icm init --harness auto` does two things:

1. Writes all rule files and stage folders if they are missing.
2. Connects the detected harness, or `agents` when detection returns `unknown`.

You can connect later at any time:

```bash
icm connect            # detect automatically
icm connect claude     # or cursor, codex, gemini, vscode, agents
```

`connect` only adds missing files. It never overwrites edited rule files. Global files need explicit opt-in: `icm connect claude --with-global`.

## How auto-detection works

`icm detect` checks in this order:

1. **Environment variables** for known agents. Exact variable names are listed in the table above and in each agent guide.
2. **Parent process names**: up to five parent processes are checked for `claude`, `cursor`, `codex`, `gemini`, or `vscode`. On macOS/Linux this uses `ps`; on Windows it uses `tasklist`.
3. **Fallback**: prints `unknown`. The project still works with `AGENTS.md` and the command list.

Environment variables win over process names. For example, if `CLAUDECODE=1` is set, detection returns `claude` even if the parent process looks like something else.

Detection is a hint, not a protocol. If it guesses wrong, run `icm session` and use the rule file that exists; all rule files contain the same core rules. The extension's evidence panel uses the shared registry in `agents.json` and only external evidence, so files ICM writes never make an agent look detected.

## Manual connection for any agent

If your agent reads no rule file, paste the content of `AGENTS.md` into its system prompt or project instructions. Or give it this short instruction:

> Use the plain-file memory and built-in graph system in this repo. At session start run `icm session`. After each ICM stage run `icm remember "lesson text" <stage>`. Build or refresh the graph with `icm graph update .` and query it with `icm graph query`. After a task run `icm clean`. Never delete `icm/`, `graphify-out/memory/LESSONS.md`, or `graphify-out/graph.json`. Do not edit shell profiles or global config. No network or API keys are needed.

## Common command list

```bash
icm session                              # start of session
icm guide                                # guided workflow
icm recall                               # print all lessons
icm remember "lesson text" 01-problem    # save a lesson
icm graph update .                       # build the local graph
icm graph query "question"               # search the graph
icm clean                                # remove stale artifacts
icm status                               # show setup state
icm doctor                               # check guardrails
icm detect                               # print detected harness
```

## Multiple agents in one repo

Every agent reads the same files, so no extra setup is needed:

- Claude Code uses `CLAUDE.md`.
- Cursor uses `.cursor/rules/icm-agent-memory.mdc` and `AGENTS.md`.
- Codex uses `AGENTS.md`.
- VS Code uses `.github/copilot-instructions.md` and `AGENTS.md`.
- Gemini CLI uses `GEMINI.md`.
- Other agents use `AGENTS.md` or the pasted instruction.

Lessons saved by one agent are visible to all of them through `graphify-out/memory/LESSONS.md`. The graph built by one agent is available to all through `graphify-out/graph.json` and `graphify-out/graph.html`.
