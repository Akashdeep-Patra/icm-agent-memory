# Getting Started

This guide takes you from zero to a working agent memory and graph setup in one repository.

![Quick start terminal session: icm init, doctor, remember, session, and clean](assets/quickstart.jpg)

## What you need

- The `icm` binary. It is self-contained and includes the built-in graph engine.
- No repository clone is needed.
- For the Go install path only: Go 1.26 or newer.

You can use any coding agent: Claude Code, Cursor, Codex, Gemini CLI, or any tool that reads files or runs shell commands.

## 1. Install `icm`

Pick one option:

```bash
# Option 1: Homebrew (macOS and Linux)
brew install Akashdeep-Patra/tap/icm

# Option 2: Scoop (Windows)
scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket
scoop install icm

# Option 3: install with Go
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest

# Option 4: build from a clone
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
make build          # writes bin/icm
```

Make sure `icm` is on your PATH if you installed it with `go install` or downloaded it. See [Installation](installation.md) and [Operating Systems](operating-systems.md).

Check it runs:

```bash
icm version
```

## 2. Initialize your repository

Open the repository where you want agent memory:

```bash
cd your-project
icm init --harness auto
```

`init` creates the files below and never overwrites existing files:

```text
icm/
  01-problem/CONTEXT.md
  02-planning/CONTEXT.md
  03-implementation/CONTEXT.md
  04-testing/CONTEXT.md
  05-reflection/CONTEXT.md
  auto.json
graphify-out/memory/LESSONS.md
AGENTS.md
CLAUDE.md
GEMINI.md
SKILL.md
HARNESSES.md
.cursor/rules/icm-agent-memory.mdc
```

`--harness auto` detects your agent from environment variables and parent process names. If detection is unclear, it connects generic `AGENTS.md` rules. You can also pick one explicitly: `--harness claude`, `cursor`, `codex`, `gemini`, or `agents`.

If the folder is a git repository, `init` also installs the managed `post-commit` hook and prints `hook installed:`. A foreign hook is reported and left untouched.

## 3. Build the knowledge graph

```bash
icm graph update .
```

This scans source code, docs, notes, and lessons and writes:

- `graphify-out/graph.json` - graph data
- `graphify-out/GRAPH_REPORT.md` - report and communities
- `graphify-out/graph.html` - self-contained interactive visualization

Open `graphify-out/graph.html` in a browser to explore the graph, or run `icm graph serve .` for a live dashboard at `http://127.0.0.1:8765`.

## 4. Check the setup

```bash
icm doctor
icm status
```

`doctor` checks the ICM folders, rule files, cleanup guardrails, harness detection, and graph state. `status` shows the project root, detected harness, version, graph counts, and lesson count.

## 5. Start a session

```bash
icm session
```

This prints the detected harness, the matching rule file, the latest saved lessons, and the ICM stage files. It is safe to run at the start of every agent session.

## 6. Use the loop

- Read the relevant `icm/0*/CONTEXT.md` files before and during work.
- Save a lesson after each meaningful step or stage:

  ```bash
  icm remember "Always run migrations before tests" 03-implementation
  ```

- Or let automatic mode capture `Lesson:` commit trailers and clean stale artifacts after each commit:

  ```bash
  icm auto status
  icm auto run --dry-run
  ```

  See [Automatic Memory and Cleanup](auto.md).

- Read lessons back at any time:

  ```bash
  icm recall
  ```

- Query the graph:

  ```bash
  icm graph query "where is authentication handled"
  icm graph explain Handler
  icm graph affected Handler
  ```

- Clean stale build artifacts after a task:

  ```bash
  icm clean
  ```

Your next session, or a different agent in the same repo, starts with the same rules, lessons, and graph.

## Next steps

- Learn the model in [Concepts](concepts.md).
- Explore graph commands in [Built-in Graph Engine](graphify.md).
- Connect your specific agent in [Agent Overview](agents/README.md).
- See all commands in [CLI Reference](cli-reference.md).
- Read team and automation patterns in [Workflows](workflows.md).
