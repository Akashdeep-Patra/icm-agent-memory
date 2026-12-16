# Cursor

Cursor reads project rules from `.cursor/rules/*.mdc`. The included rule has `alwaysApply: true`, so it applies to every session in the repo.

## Setup

```bash
cd your-project
icm init --harness cursor
```

or later:

```bash
icm connect cursor
```

This ensures these files exist if missing:

- `.cursor/rules/icm-agent-memory.mdc` (Cursor rule)
- `AGENTS.md` (shared rules)

The Cursor rule tells the agent to use the memory and graph commands:

```bash
icm session
icm guide
icm remember "lesson text" <stage>
icm graph update .
icm clean
```

## Manual connection

1. Open Cursor Settings → Rules.
2. Add a project rule.
3. Paste the content of `AGENTS.md`, or point the rule at `.cursor/rules/icm-agent-memory.mdc`.

## Detection hints

- `CURSOR_TRACE_ID`
- `CURSOR_AGENT`
- `TERM_PROGRAM=cursor` (case-insensitive)
- Parent process name containing `cursor`

## How memory is stored

Lessons go to `graphify-out/memory/LESSONS.md`. Cursor's terminal or agent can run `icm recall` to read them. Another agent in the same repo sees the same lessons. The graph lives in `graphify-out/graph.json` and `graphify-out/graph.html`.

## Windows

Use `icm` in Cursor's terminal. The Cursor rule works the same on every OS.
