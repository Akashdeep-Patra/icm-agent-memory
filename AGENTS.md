# icm-agent-memory - agent instructions

This repo stores agent memory in plain files. It works with any harness that can read `AGENTS.md` or run commands.

## Commands

Use `icm <command>` when the binary is installed, or `./icm-memory.sh <command>` in a clone. The wrapper finds the repo root from its own path. The binary walks up from the current folder to the folder containing `icm/`.

Set up a new repo with the binary:

```bash
icm init --harness auto
```

This creates ICM folders, rule files, and the lessons file without overwriting existing files.

```bash
icm session                                         # start of session: detect harness, show rules and lessons
icm recall                                          # load earlier lessons
icm guide                                           # run the ICM workflow
icm remember "lesson text" 05-reflection            # save a lesson
icm clean                                           # remove stale artifacts
icm status                                          # show setup state
icm doctor                                          # check guardrails
icm detect                                          # print detected harness
icm connect [claude|cursor|codex|gemini|agents]     # connect a harness
icm hook install                                    # optional git post-commit cleanup
```

In a clone without the binary, use `./icm-memory.sh` with the same commands except `init` and `version`.

## Guardrails

1. **Plain files are the source of truth.** Lessons live in `graphify-out/memory/LESSONS.md`. Stage context lives in `icm/*/CONTEXT.md`. Do not add a database or MCP server.
2. **Recall first.** Run `icm session` or `icm recall` before starting work.
3. **Save after each stage.** Run `icm remember "text" <stage>` after finishing an ICM stage.
4. **Cleanup is limited.** `clean` removes only `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, `.graphify_learning.json.bak`, and empty directories inside this repo. It never touches `.git`. It refuses `/`, the Windows root, and the home directory.
5. **Do not delete source-of-truth files.** Never delete `icm/`, `graphify-out/memory/LESSONS.md`, `SKILL.md`, or any tracked file.
6. **Project files only.** Do not edit shell profiles (`~/.bashrc`, `~/.zshrc`, PowerShell profiles) or global agent config. Only `connect claude` copies `SKILL.md` to `~/.claude/skills/icm-guide/` when requested.
7. **No network, no keys.** If `graphify` is missing, the local fallback runs. Do not install anything without user consent.
8. **Report real results.** Only say a lesson was saved or cleanup ran when the command exited 0.

## ICM stages

- `icm/01-problem/CONTEXT.md` - problem, goal, constraints
- `icm/02-planning/CONTEXT.md` - approach, steps, trade-offs
- `icm/03-implementation/CONTEXT.md` - code structure and decisions
- `icm/04-testing/CONTEXT.md` - test strategy and verification
- `icm/05-reflection/CONTEXT.md` - what worked, improvements, lessons learned

## Files

- `CLAUDE.md` - Claude Code entry point
- `GEMINI.md` - Gemini CLI entry point
- `.cursor/rules/icm-agent-memory.mdc` - Cursor rule
- `SKILL.md` - skill format and details
- `HARNESSES.md` - setup steps for each harness
- `icm/01-problem` ... `icm/05-reflection` - stage context
