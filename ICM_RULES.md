# icm-agent-memory canonical agent rules

This file is the single source of truth for icm project rules. Other agent files (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.cursor/rules/icm-agent-memory.mdc`, `SKILL.md`) point to this file.

## Commands

Use the `icm` Go binary. It walks up from the current folder to the folder containing `icm/`.

```bash
icm init --harness auto
```

Set up a new repo. This creates ICM folders, rule files, and the lessons file without overwriting existing files.

```bash
icm session                                         # start of session: detect harness, show rules, health, and lessons
icm recall                                          # load earlier lessons
icm recall --query "database migrations" --budget 150  # load ranked lessons within a token budget
icm mcp [--root <workspace>]                        # optional local MCP server on stdin/stdout (no network)
icm guide                                           # run the ICM workflow
icm remember "lesson text" 05-reflection            # save a lesson
icm remember --pin "lesson text" 05-reflection     # save a critical lesson
icm remember --global --kind preference "text"      # save a lasting user preference in ~/.icm
icm remember --kind failed "text"                    # save a failed approach and why
icm recall --scope all --kind decision              # recall with scope and kind filters
icm memory list|show|edit|pin|archive|restore|history|link|merge  # manage records
icm memory check [--dry-run]                        # local conflict scan (adds links unless dry-run)
icm memory review <keep> <other> <keep|keep_other|merge|dismiss>
icm handoff create|list|show|claim|update|close|reopen
icm skills list|show|diff|sync                      # read-only inventory; sync needs --write
icm knowledge                                       # memory grouped by topic
icm ui [--port 8765] [--no-open] [--read-only]      # local workspace UI on 127.0.0.1
icm clean                                           # remove stale artifacts
icm status                                          # show setup state
icm doctor                                          # check guardrails and health
icm doctor --fix                                    # repair safe health issues (missing baseline files, graph rebuild)
icm doctor --strict                               # fail when health warnings remain (CI)
icm metrics [--json] [--export PATH]                # local value metrics; aggregate counts only
icm detect                                          # print detected harness
icm connect [claude|cursor|codex|gemini|vscode|agents] [--with-global]  # connect a harness; global paths opt in
icm graph update .                                  # build graph.json, GRAPH_REPORT.md, graph.html
icm graph query "question"                          # search the graph with a token budget
icm graph path <from> <to>                          # shortest graph path
icm graph explain <symbol>                          # inspect one symbol and its edges
icm graph export html                               # interactive visualization
icm hook install                                    # optional git post-commit cleanup
icm ai hook install --client claude                 # optional AI capture hook (opt-in, edits .claude/settings.json)
```

## Guardrails

1. **Plain files are the source of truth.** Lessons live in `graphify-out/memory/LESSONS.md`. Stage context lives in `icm/*/CONTEXT.md`. The graph lives in `graphify-out/graph.json`. Links, history, and archives live beside lessons in `LINKS.md`, `HISTORY.md`, and `ARCHIVE.md`. Global memory uses the same layout under `$ICM_HOME` (default `~/.icm`). Do not add a database. Core commands must not require MCP; `icm mcp` is an optional local stdio server only. `icm ui` is an optional local server on `127.0.0.1` with a per-run write token.
2. **Scope rule.** Read project memory first, then global memory. Save to project memory unless the record is a lasting user preference that applies across repositories. Nothing is deleted for good: archive keeps the record and its history. Conflict checks only flag and link; a person or an explicit review call resolves them.
3. **Recall first.** Run `icm session` or `icm recall` before starting work. Use `icm recall --query "task words"` to get ranked lessons inside a token budget.
4. **Save after each stage.** Run `icm remember "text" <stage>` after finishing an ICM stage, or `icm remember --pin "text" <stage>` for critical lessons. Automatic capture saves only commit-message lines matching `memory.patterns` in `icm/auto.json`.
5. **Cleanup is limited.** `clean`, `guide`, and `auto run` remove only paths selected by `cleanup.patterns` in `icm/auto.json` (defaults: `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`), plus empty directories when `remove_empty_dirs` is true. `cleanup.enabled: false` skips cleanup in all three. They never touch `.git`. They refuse `/`, the Windows root, and the home directory.
6. **Do not delete source-of-truth files.** Never delete `icm/`, `graphify-out/memory/LESSONS.md`, `graphify-out/graph.json`, `SKILL.md`, or any tracked file.
7. **Project files only.** Do not edit shell profiles (`~/.bashrc`, `~/.zshrc`, PowerShell profiles) or global agent config. Only `connect claude --with-global` (or the extension plan's explicit opt-in) copies `SKILL.md` to `~/.claude/skills/icm-guide/`.
8. **Local-first.** Core commands need no network, API key, or external graph tool. `icm graph clone` uses git only when you run it explicitly. Do not install anything without user consent.
9. **Report real results.** Only say a lesson was saved, cleanup ran, or a graph was built when the command exited 0.

## ICM stages

- `icm/01-problem/CONTEXT.md` - problem, goal, constraints
- `icm/02-planning/CONTEXT.md` - approach, steps, trade-offs
- `icm/03-implementation/CONTEXT.md` - code structure and decisions
- `icm/04-testing/CONTEXT.md` - test strategy and verification
- `icm/05-reflection/CONTEXT.md` - what worked, improvements, lessons learned

## Design limits and current behavior

These limits are documented truthfully. The implementation addresses them as follows.

1. **Lesson retention uses importance scoring, not pure FIFO.** Trimming keeps the first two header lines plus the highest-scoring lesson lines. The score is local and deterministic: `[pinned]` adds 1000, and each distinct important phrase adds 10. Equal scores keep newer lessons. Selected lessons stay in original order. Use `icm remember --pin` for critical lessons.
2. **No semantic importance scoring exists.** Scoring uses only local phrase rules. There is no model, embedding, or LLM call.
3. **Manual saves and guide take the same lesson lock.** All lesson writers serialize through `graphify-out/memory/LESSONS.lock`, including `icm remember`, `icm guide`, `icm auto run`, and `icm init` placeholder creation.
4. **No single audit entry can exceed 256 KiB.** Audit JSON lines are compacted to fit 256 KiB by truncating strings and dropping tail items. The entry is marked `truncated` when compaction occurs.
5. **`--deep` works; `--force` is unsupported.** `--deep` raises the file size limit to 16 MiB and the generic call cap to 1000 per file. `--force` is not supported and exits 2.

6. **Lesson staleness via `decay_days`.** Set `decay_days` in `icm/auto.json` (default 0 = no decay). Lessons older than `decay_days` that are not pinned get a lower effective score during trimming, so they drop first. Use `icm remember --pin` to keep critical lessons forever.
7. **`icm clean` honors `cleanup.enabled`.** `icm clean`, `icm guide`, and `icm auto run` all honor `cleanup.enabled`. When it is false, cleanup is skipped.
8. **Graph and memory health is local and deterministic.** `icm graph update` skips `.gitignore` matches and build folders, so generated files do not pollute results. `icm graph query` ranks production code above tests, docs, and generated data, and its `--budget` counts the complete output. `icm doctor` reports stale, polluted, or mismatched graph state, stale or placeholder lessons, and untouched stage templates. `icm doctor --fix` repairs only safe items: it creates missing baseline files, never overwrites existing lessons or stage context, and rebuilds a missing, stale, or polluted graph. `icm metrics` stores local aggregate counts in `graphify-out/metrics.json`; exports contain no code, paths, query text, or lesson text. Set `ICM_NO_METRICS=1` to disable metrics writes.

## Files

- `AGENTS.md` - points to this file
- `CLAUDE.md` - Claude Code entry point
- `GEMINI.md` - Gemini CLI entry point
- `.cursor/rules/icm-agent-memory.mdc` - Cursor rule
- `.github/copilot-instructions.md` - VS Code and GitHub Copilot rule
- `SKILL.md` - skill format and details
- `HARNESSES.md` - setup steps for each harness
- `icm/01-problem` ... `icm/05-reflection` - stage context
- `graphify-out/graph.json` - built-in Go graph output (generated)
- `graphify-out/graph.html` - self-contained graph visualization (generated)
- `graphify-out/memory/LESSONS.md` - saved lessons