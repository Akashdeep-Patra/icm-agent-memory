# Workflows

Patterns for daily use, stage work, teams, multiple agents, and automation.

## Daily loop

```bash
cd your-project
icm session                              # start of session
icm graph update .                       # refresh the graph
icm graph query "how does this feature work"
icm remember "Use the fake clock in tests" 04-testing
icm clean                                # finish clean
```

Next session, `icm session` or `icm recall` shows saved lessons.

## Stage-by-stage work

| Stage | What the agent does | Lesson to save |
|-------|---------------------|----------------|
| 01-problem | Read goal, constraints, starting point | The real problem and constraints found |
| 02-planning | Choose approach and trade-offs | Why this approach was chosen |
| 03-implementation | Write code; update `CONTEXT.md` if facts change | Non-obvious implementation detail |
| 04-testing | Run tests and checks | Test command, environment quirk, or failure cause |
| 05-reflection | Review what worked and what to improve | Reusable lesson for future sessions |

`icm guide` walks through the stages, saves two sample lessons, and runs cleanup. Use it to check wiring, then save real lessons with `icm remember`.

## Explore the graph

```bash
icm graph update .
open graphify-out/graph.html             # macOS; xdg-open on Linux
icm graph explain Handler
icm graph affected Handler --depth 2
icm graph path main Handler
icm graph god-nodes
head -60 graphify-out/GRAPH_REPORT.md
```

Export for other tools:

```bash
icm graph export svg
icm graph export graphml
icm graph export neo4j
icm graph export wiki
icm graph export obsidian
icm graph export callflow-html
```

For live editing, run `icm graph serve . --port 8765` and open `http://127.0.0.1:8765`; the page refreshes when the graph rebuilds. For terminal-only watch mode, use `icm graph watch . --interval 2s`.

## Share memory with a team

Memory lives in the repository, so git can share it:

- Stage context: `icm/**/CONTEXT.md`
- Lessons: `graphify-out/memory/LESSONS.md`

This repo ignores `graphify-out/` because it also holds generated graph files. To commit lessons in a project, either force-add the file or update `.gitignore`:

```bash
git add -f graphify-out/memory/LESSONS.md
```

```gitignore
graphify-out/*
!graphify-out/memory/
!graphify-out/memory/LESSONS.md
```

Then commit:

```bash
git add icm graphify-out/memory/LESSONS.md
git commit -m "Update agent memory and lessons"
```

Review lessons before committing. They may contain internal details, paths, or secrets. See [Security and Privacy](security-privacy.md).

## Multiple agents in one repo

1. Run `icm init --harness auto` once, or run `icm init --harness agents` and connect agents later.
2. Each agent reads its rule file: `CLAUDE.md`, `GEMINI.md`, `.cursor/rules/icm-agent-memory.mdc`, or `AGENTS.md`.
3. Every agent uses the same `icm session`, `icm remember`, `icm graph`, and `icm clean` commands.
4. Lessons flow through `graphify-out/memory/LESSONS.md`; graph data flows through `graphify-out/graph.json`.

Example handoff: Cursor plans in stage 02, Claude Code implements in stage 03, Codex writes tests in stage 04. Each sees the earlier lessons and queries the same graph.

## Multiple repositories

Run `icm init` in each repository:

```bash
for repo in ~/code/project-a ~/code/project-b; do
  (cd "$repo" && icm init --harness auto)
done
```

Memory stays per repository. To combine graphs locally:

```bash
icm graph merge-graphs project-a/graphify-out/graph.json project-b/graphify-out/graph.json --out graphify-out/global.json
icm graph global ~/code --out graphify-out/global.json
```

## CI and headless agents

```bash
icm init --harness agents
icm session
icm graph update . --no-viz
# run build and tests
if [ $? -eq 0 ]; then
  icm remember "CI build and tests passed on $(uname -s)" 04-testing
fi
icm clean
```

Lessons are visible inside the job. Commit or upload `graphify-out/memory/LESSONS.md` to keep them between runs.

## Git hooks and automatic mode

`icm init` does not install hooks. After you review the hook, run `icm hook install` to add the managed `post-commit` hook. Remove it with `icm hook uninstall`.

The hook runs `icm auto run --trigger post-commit` when `icm` is on PATH. It captures `Lesson:` lines from the commit message, removes stale artifacts, writes `graphify-out/auto/audit.log`, and never fails the commit. Enable more events in `icm/auto.json`, for example `"post_merge": true` or `"pre_push": true` under `hooks`.

```bash
icm auto status
icm auto run --dry-run --json
icm auto disable
icm auto enable
```

See [Automatic Memory and Cleanup](auto.md) for every setting and rule.

## Graph automation

```bash
icm graph update . --no-viz              # rebuild without the HTML page
icm graph explain RequiredSymbol >/dev/null   # fail when a symbol is missing (exit 4)
icm graph save-result "Refactored the extraction pipeline"
icm graph reflect "Watch mode needs ignore rules for generated files"
```

## Memory hygiene

- Write lessons that are short, specific, and reusable.
- Save causes and decisions, not raw logs.
- Never store secrets, tokens, or private customer data.
- Remember the `memory.max_lines` window (default 100 lines total, including two headers). Trimming keeps the highest local rule scores, breaks ties toward newer lessons, and protects `[pinned]` lessons; use `icm remember --pin` for critical lessons. Only explicit rules or `icm remember` save a lesson; there is no semantic model.
- Keep `icm/*/CONTEXT.md` current when project facts change.
- Run `icm recall` before starting in an old repo.
