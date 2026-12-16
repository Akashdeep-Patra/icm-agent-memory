# icm-agent-memory — agent instructions

This repo stores agent memory in plain files. It works with any harness that can read `AGENTS.md` or run shell commands.

## Commands

Run these from any directory. The wrapper finds the repo root itself. If the `icm` binary is installed, every command also works as `icm <command>` (for example `icm session`, `icm init`, `icm remember`).

New repo setup with the binary: `icm init --harness auto` creates ICM folders, rule files, and the lessons file without cloning this repo.

```bash
./icm-memory.sh session                         # start of session: detect harness, show rules and lessons
./icm-memory.sh recall                          # load earlier lessons at session start
./icm-memory.sh guide                           # run the ICM workflow
./icm-memory.sh remember "lesson text" 05-reflection   # save a lesson
./icm-memory.sh clean                           # remove stale artifacts
./icm-memory.sh status                          # show setup state
./icm-memory.sh doctor                          # check guardrails
```

## Guardrails

1. **Plain files are the source of truth.** Lessons live in `graphify-out/memory/LESSONS.md`. Stage context lives in `icm/*/CONTEXT.md`. Do not use a database or MCP server.
2. **Recall first.** Run `./icm-memory.sh recall` before starting work.
3. **Save after each stage.** Run `./icm-memory.sh remember "text" <stage>` after finishing an ICM stage.
4. **Cleanup is limited.** `clean` removes only `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, and empty directories inside this repo. It never touches `.git` or tracked files.
5. **Do not delete source-of-truth files.** Never delete `icm/`, `graphify-out/memory/LESSONS.md`, `SKILL.md`, or any tracked file.
6. **Project files only.** Do not edit shell profiles (`~/.bashrc`, `~/.zshrc`) or global agent config. Only `install.sh` copies `SKILL.md` to `~/.claude/skills/icm-guide/` when `~/.claude` exists.
7. **No network, no keys.** If `graphifyy` is missing, the local fallback runs. Do not install anything without user consent.
8. **Report real results.** Only say a lesson was saved or cleanup ran when the command exited 0.

## Files

- `CLAUDE.md` — Claude Code entry point
- `GEMINI.md` — Gemini CLI entry point
- `.cursor/rules/icm-agent-memory.mdc` — Cursor rule
- `SKILL.md` — skill format and details
- `HARNESSES.md` — setup steps for each harness (Claude Code, Cursor, Codex, Gemini CLI, others)
- `icm/01-problem` … `icm/05-reflection` — stage context
