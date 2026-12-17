# Workflows

This page shows how to use the system day to day and with teams, multiple agents, and automation.

## Daily developer loop

```bash
cd your-project

# Start of session
icm session

# Work through ICM stages, reading context as needed
cat icm/01-problem/CONTEXT.md
# ...
cat icm/05-reflection/CONTEXT.md

# Refresh and query the local graph
icm graph update .
icm graph query "how does this feature work"

# Save lessons as you learn
icm remember "Use the fake clock in tests" 04-testing

# Finish with cleanup
icm clean
```

Next session, `icm session` or `icm recall` shows the saved lessons.

## Exploring the graph

```bash
# Build the graph and open the interactive view
icm graph update .
open graphify-out/graph.html        # macOS; use xdg-open on Linux

# Inspect a symbol and its callers or callees
icm graph explain Handler
icm graph affected Handler --depth 2

# Find a path between two symbols
icm graph path main Handler

# List hubs and communities
icm graph god-nodes
head -60 graphify-out/GRAPH_REPORT.md
```

Exports are useful for other tools:

```bash
icm graph export svg
icm graph export graphml
icm graph export neo4j
icm graph export wiki
icm graph export obsidian
icm graph export callflow-html
```

For a live dashboard during editing:

```bash
icm graph serve . --port 8765
```

Open `http://127.0.0.1:8765` in a browser. The page updates when the graph is rebuilt. For terminal-only watch mode, use:

```bash
icm graph watch . --interval 2s
```

## Stage-by-stage workflow

| Stage | What the agent does | Lesson to save |
|-------|---------------------|----------------|
| 01-problem | Read goal, constraints, starting point | The real problem and constraints discovered |
| 02-planning | Choose approach and trade-offs | Why this approach was chosen |
| 03-implementation | Write code and edit `CONTEXT.md` if facts change | Non-obvious implementation detail |
| 04-testing | Run tests and checks | Test command, environment quirk, or failure cause |
| 05-reflection | Review what worked and what to improve | Reusable lesson for future sessions |

Edit `icm/0*/CONTEXT.md` to keep project-specific context current. These files are plain Markdown and are meant to be updated as the project evolves.

## Guided workflow

```bash
icm guide
```

This lists existing stage files, saves two demo lessons, and runs cleanup. Use it to check that everything is wired up, or run it as a quick start for a new repo. For real work, save your own lessons with `icm remember`.

## Sharing memory with a team

Memory lives in the repository, so git can share it:

- Stage context: `icm/**/CONTEXT.md`
- Lessons: `graphify-out/memory/LESSONS.md`

By default, `graphify-out/` is ignored by this repo's `.gitignore` because it also holds generated graph files. To commit lessons in a project, either force-add the file or update `.gitignore`:

```bash
git add -f graphify-out/memory/LESSONS.md
```

Or add these lines to the project's `.gitignore`:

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

## Multiple agents in one repository

Any number of agents can share one repo:

1. Run `icm init --harness auto` once, or run `icm init --harness agents` and connect specific agents later.
2. Each agent reads its rule file (`CLAUDE.md`, `GEMINI.md`, `.cursor/rules/icm-agent-memory.mdc`, or `AGENTS.md`).
3. Every agent uses the same `icm session`, `icm remember`, `icm graph`, and `icm clean` commands.
4. Lessons flow through `graphify-out/memory/LESSONS.md`; graph data flows through `graphify-out/graph.json`.

Example handoff: Cursor plans in stage 02, Claude Code implements in stage 03, Codex writes tests in stage 04. Each agent sees the earlier lessons and can query the same graph.

## Multiple repositories

Run `icm init` in each repository you use:

```bash
for repo in ~/code/project-a ~/code/project-b; do
  (cd "$repo" && icm init --harness auto)
done
```

Memory stays per repository. There is no hidden global database. To combine graphs locally:

```bash
icm graph merge-graphs project-a/graphify-out/graph.json project-b/graphify-out/graph.json --out graphify-out/global.json
icm graph global ~/code --out graphify-out/global.json
```

## CI and headless agents

Use the binary in CI to persist build and test knowledge and check the graph:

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

In CI, lessons are visible inside the job. Commit or upload `graphify-out/memory/LESSONS.md` if you want to keep them between runs.

## Git hook automation

`icm init` installs the managed `post-commit` hook when `.git` exists. To install or reinstall hooks later:

```bash
icm hook install
```

The hook runs `icm auto run --trigger post-commit` when `icm` is on PATH. It captures `Lesson:` lines from the commit message, removes stale artifacts, writes `graphify-out/auto/audit.log`, and never fails the commit. Configure it in `icm/auto.json`; for example, add `"post_merge": true` or `"pre_push": true` under `hooks` to manage more events. Remove managed hooks with:

```bash
icm hook uninstall
```

Check or toggle automatic mode:

```bash
icm auto status
icm auto run --dry-run --json
icm auto disable
icm auto enable
```

See [Automatic Memory and Cleanup](auto.md) for every setting and safety rule.

## Graph automation

Use graph commands in scripts and checks:

```bash
# Rebuild once without the interactive page
icm graph update . --no-viz

# Fail a script when a symbol is missing from the graph
icm graph explain RequiredSymbol >/dev/null

# Save work results and reflections as plain memory
icm graph save-result "Refactored the extraction pipeline"
icm graph reflect "Watch mode needs ignore rules for generated files"
```

## Memory hygiene

- Write lessons that are short, specific, and reusable.
- Save causes and decisions, not raw logs.
- Do not store secrets, tokens, or private customer data.
- Review the 100-line window: older lessons are dropped as new ones are added.
- Keep `icm/*/CONTEXT.md` files current when project facts change.
- Use `icm recall` before starting a new session in an old repo.
