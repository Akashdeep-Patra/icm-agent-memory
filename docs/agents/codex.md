# Codex

Codex reads `AGENTS.md` from the project root.

## Setup

```bash
cd your-project
icm init --harness codex
```

or later:

```bash
icm connect codex
```

This ensures `AGENTS.md` exists if missing. The file tells the agent to:

- Run `icm session` at the start of work.
- Run `icm guide` for the stage workflow.
- Run `icm remember "lesson text" <stage>` after each stage.
- Run `icm graph update .` to build or refresh the local graph.
- Run `icm clean` after finishing a task.

## Manual connection

If your Codex setup does not read project files, paste the content of `AGENTS.md` into custom instructions.

Short version:

> Use the plain-file memory and built-in graph system in this repo. Run `icm session` at session start, `icm remember "lesson text" <stage>` after each ICM stage, `icm graph update .` to refresh the graph, and `icm clean` after a task. Never delete `icm/`, `graphify-out/memory/LESSONS.md`, or `graphify-out/graph.json`. Do not edit shell profiles or global config.

## Detection hints

- `CODEX_HOME`
- `CODEX_SANDBOX`
- `CODEX_THREAD_ID`
- `CODEX_MANAGED_BY_NPM`
- Parent process name containing `codex`

## Windows and headless use

Use `icm` in PowerShell or in CI. The binary has no runtime dependencies, which makes it suitable for headless Codex runs:

```bash
icm session
icm graph update . --no-viz
icm remember "CI run passed on Linux" 04-testing
icm clean
```

## Files

- `AGENTS.md` - shared rules and guardrails
- `icm/01-problem` ... `icm/05-reflection` - stage context
- `graphify-out/memory/LESSONS.md` - lessons
- `graphify-out/graph.json` - graph data
