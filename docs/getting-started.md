# Getting Started

Set up agent memory, a local code graph, and safe cleanup in one repository.

![Quick start: icm init, doctor, remember, session, and clean](assets/quickstart.jpg)

## Before you start

- Install the `icm` binary. It is self-contained and includes the graph engine.
- You do not need a clone of this repository. You need Go 1.26+ only for the Go install path.
- Any coding agent works: Claude Code, Cursor, Codex, Gemini CLI, or any tool that reads files or runs shell commands.

## 1. Install `icm`

Pick one method:

```bash
# macOS and Linux
brew install Akashdeep-Patra/tap/icm

# Windows
scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket
scoop install icm

# Any OS with Go 1.26+
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

More options, including binaries and checksums, are in [Installation](installation.md). If `icm` is not found after install, check [Operating Systems](operating-systems.md).

```bash
icm version
```

## 2. Initialize your repository

```bash
cd your-project
icm init --harness auto
```

`init` creates the files below and never overwrites existing files:

```text
icm/01-problem/CONTEXT.md ... icm/05-reflection/CONTEXT.md
icm/auto.json
graphify-out/memory/LESSONS.md
AGENTS.md, ICM_RULES.md, CLAUDE.md, GEMINI.md, SKILL.md, HARNESSES.md
.cursor/rules/icm-agent-memory.mdc
.github/copilot-instructions.md
```

`--harness auto` detects your agent from environment variables and parent process names, then falls back to `agents`. Pick one explicitly with `--harness claude`, `cursor`, `codex`, `gemini`, `vscode`, or `agents`.

If the current folder or any parent already has ICM stage files or `ICM_RULES.md`, `init` prints the existing root and exits without changes. Run `init` from that root, or use `icm connect` there. `--force` reruns setup in an initialized repo to add missing files; it still never overwrites existing files.

`init` never installs git hooks. In a git repository it prints a reminder to run `icm hook install`. That command adds the managed `post-commit` hook and leaves any foreign hook untouched.

## 3. Build the knowledge graph

```bash
icm graph update .
```

This scans source code, docs, notes, and lessons and writes `graphify-out/graph.json`, `GRAPH_REPORT.md`, and `graph.html`. Open `graphify-out/graph.html` in a browser, or run `icm graph serve .` for a live dashboard at `http://127.0.0.1:8765`.

## 4. Check the setup

```bash
icm doctor
icm status
```

`doctor` checks stage folders, rule files, cleanup guardrails, agent detection, and graph state. It also warns about a stale or polluted graph, missing graph outputs, stale or placeholder lessons, and untouched stage templates. Run `icm doctor --fix` to repair safe items, or `icm doctor --strict` in CI to fail on warnings. `status` shows the project root, detected agent, version, graph counts, and lesson count.

## 5. Start a session

```bash
icm session
```

This prints the detected agent, the matching rule file, the latest lessons, and the stage files. Run it at the start of every agent session.

## 6. Use the loop

Read the relevant `icm/0*/CONTEXT.md` files as you work. Save lessons after each stage:

```bash
icm remember "Always run migrations before tests" 03-implementation
icm recall
icm recall --query "migrations" --budget 150
icm metrics
```

Or let automatic mode capture `Lesson:` commit trailers and clean stale artifacts:

```bash
icm auto status
icm auto run --dry-run
```

Query the graph and clean up when you finish:

```bash
icm graph query "where is authentication handled"
icm graph explain Handler
icm clean
```

Your next session, or a different agent in the same repo, starts with the same rules, lessons, and graph.

## Next steps

- [Concepts](concepts.md): how the pieces fit together.
- [Built-in Graph Engine](graphify.md): queries, dashboard, and exports.
- [Agent Overview](agents/README.md): connect your specific agent.
- [CLI Reference](cli-reference.md): every command and flag.
- [Workflows](workflows.md): team and automation patterns.
