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

# Save lessons as you learn
icm remember "Use the fake clock in tests" 04-testing

# Finish with cleanup
icm clean
```

Next session, `icm session` or `icm recall` shows the saved lessons.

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
3. Every agent uses the same `icm session`, `icm remember`, and `icm clean` commands.
4. Lessons flow through `graphify-out/memory/LESSONS.md`.

Example handoff: Cursor plans in stage 02, Claude Code implements in stage 03, Codex writes tests in stage 04. Each agent sees the earlier lessons.

## Multiple repositories

Run `icm init` in each repository you use:

```bash
for repo in ~/code/project-a ~/code/project-b; do
  (cd "$repo" && icm init --harness auto)
done
```

Memory stays per repository. There is no hidden global database. This makes each repo self-contained and easy to copy or archive.

## CI and headless agents

Use the binary in CI to persist build and test knowledge:

```bash
icm init --harness agents
icm session
# run build and tests
if [ $? -eq 0 ]; then
  icm remember "CI build and tests passed on $(uname -s)" 04-testing
fi
icm clean
```

In CI, lessons are visible inside the job. Commit or upload `graphify-out/memory/LESSONS.md` if you want to keep them between runs.

## Git hook automation

Install the optional post-commit hook to clean artifacts after each commit:

```bash
icm hook install
```

The hook tries `icm clean` first, then falls back to `python3 graphify/auto_cleanup.py`, and never fails the commit.

Remove it with:

```bash
icm hook uninstall
```

## Legacy background loop

In the cloned repo workflow, `./install.sh` starts a background loop that:

- Cleans stale artifacts every 60 seconds.
- Checks ICM stage updates and saves lessons when stage files change.
- Stores its PID in `~/.icm_agent_bg.pid`.

Check status:

```bash
./icm-memory.sh status
```

Start manually:

```bash
source ./graphify/auto_trigger.sh
```

Stop:

```bash
kill "$(cat "$HOME/.icm_agent_bg.pid")" 2>/dev/null
rm -f "$HOME/.icm_agent_bg.pid"
```

The binary workflow does not need a background loop. Use `icm remember`, `icm guide`, and `icm hook install` when you want automation.

## Memory hygiene

- Write lessons that are short, specific, and reusable.
- Save causes and decisions, not raw logs.
- Do not store secrets, tokens, or private customer data.
- Review the 100-line window: older lessons are dropped as new ones are added.
- Keep `icm/*/CONTEXT.md` files current when project facts change.
- Use `icm recall` before starting a new session in an old repo.
