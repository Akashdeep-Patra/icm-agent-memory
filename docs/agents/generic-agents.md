# Any Other Agent

This system does not depend on a specific agent. If an agent can read files or run shell commands, it can use the same memory and graph.

## Setup

```bash
cd your-project
icm init --harness agents
```

This creates `AGENTS.md` plus the ICM folders, rule files, and `LESSONS.md`. Many agents read `AGENTS.md` by convention. If yours does not, paste its content into the agent's instructions.

## Prompt for any agent

Paste this into the agent's system prompt or project instructions:

> Use the plain-file memory and built-in graph system in this repo.
>
> Commands:
> - Session start: `icm session`
> - Guided workflow: `icm guide`
> - Save lesson: `icm remember "lesson text" <stage>`
> - Recall lessons: `icm recall`
> - Build graph: `icm graph update .`
> - Search graph: `icm graph query "question"`
> - Cleanup: `icm clean`
>
> Rules:
> - Lessons live in `graphify-out/memory/LESSONS.md`. Stage context lives in `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`. Graph output lives in `graphify-out/graph.json`.
> - Never delete `icm/`, `graphify-out/memory/LESSONS.md`, `graphify-out/graph.json`, or tracked files.
> - Do not edit shell profiles or global agent config.
> - No network or API keys are needed.
> - Report success only when a command exits `0`.

## Custom agent frameworks

For an agent defined in code, add two hooks or instructions:

1. At session start, call `icm session` and include the output in the context.
2. After each stage or task, call `icm remember "... " <stage>` and `icm clean`.

Example shell sequence:

```bash
icm init --harness agents
icm session
icm graph update . --no-viz
# ... run agent work ...
icm remember "Agent learned X" 03-implementation
icm clean
```

## No tool use?

If the agent cannot run commands, give it the files directly:

- Read `AGENTS.md` for rules.
- Read `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md` for stages.
- Read `graphify-out/memory/LESSONS.md` for past lessons.
- Read `graphify-out/graph.json` or `GRAPH_REPORT.md` for the project graph.

A human can run `icm remember`, `icm graph update`, and `icm clean` on the agent's behalf.

## Headless and CI agents

Use `icm` with `--harness agents` in scripts:

```bash
icm init --harness agents
icm session
icm graph update . --no-viz
icm remember "Deployment check passed" 04-testing
icm clean
```

The binary has no runtime dependencies, so it works in minimal containers and runners.
