# Getting Started

This guide takes you from zero to a working agent memory setup in one repository.

## What you need

- **Recommended binary path**: nothing else. The `icm` binary is self-contained. It needs no Python, no Graphify, no bash, and no repository clone.
- **Go install path**: Go 1.24 or newer.
- **Clone + scripts path**: bash and Python 3. This is the legacy workflow.

You can use any coding agent: Claude Code, Cursor, Codex, Gemini CLI, or any tool that reads files or runs shell commands.

## Path A: use the binary (recommended)

### 1. Install `icm`

Pick one option:

```bash
# Option 1: download a release binary from GitHub Releases (see Installation for details)
# Option 2: install with Go
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest

# Option 3: build from a clone
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
make build          # writes bin/icm
```

Make sure `icm` is on your PATH if you installed it with `go install` or downloaded it. See [Installation](installation.md) and [Operating Systems](operating-systems.md).

Check it runs:

```bash
icm version
```

### 2. Initialize your repository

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
graphify-out/memory/LESSONS.md
AGENTS.md
CLAUDE.md
GEMINI.md
SKILL.md
HARNESSES.md
.cursor/rules/icm-agent-memory.mdc
```

`--harness auto` detects your agent from environment variables and parent process names. If detection is unclear, it connects generic `AGENTS.md` rules. You can also pick one explicitly: `--harness claude`, `cursor`, `codex`, `gemini`, or `agents`.

### 3. Check the setup

```bash
icm doctor
icm status
```

`doctor` checks the ICM folders, rule files, cleanup guardrails, and harness detection. `status` shows the project root, detected harness, version, Graphify state, and lesson count.

### 4. Start a session

```bash
icm session
```

This prints the detected harness, the matching rule file, the latest saved lessons, and the ICM stage files. It is safe to run at the start of every agent session.

### 5. Use the loop

- Read the relevant `icm/0*/CONTEXT.md` files before and during work.
- Save a lesson after each meaningful step or stage:

  ```bash
  icm remember "Always run migrations before tests" 03-implementation
  ```

- Read lessons back at any time:

  ```bash
  icm recall
  ```

- Clean stale build artifacts after a task:

  ```bash
  icm clean
  ```

Your next session, or a different agent in the same repo, starts with the same rules and lessons.

## Path B: clone the repository and use the scripts

This path installs the shell and Python workflow and starts its background loop.

```bash
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
./install.sh
./icm-memory.sh doctor
./icm-memory.sh status
```

The wrapper works from any folder inside the repo:

```bash
./icm-memory.sh session
./icm-memory.sh remember "lesson text" 01-problem
./icm-memory.sh recall
./icm-memory.sh clean
```

The wrapper requires bash and Python 3. On Windows, use the binary or run the scripts inside WSL or Git Bash. Details are in [Graphify Integration](graphify.md) and [Operating Systems](operating-systems.md).

## Which path should I choose?

| Need | Recommended path |
|------|------------------|
| Windows without bash or Python | Binary |
| Multiple projects, fast setup | Binary (`icm init` in each repo) |
| CI or headless agents | Binary |
| Legacy background loop and Python scripts | Clone + `./install.sh` |
| No install, inspect everything first | Clone + `./install.sh` |

## Next steps

- Learn the model in [Concepts](concepts.md).
- Connect your specific agent in [Agent Overview](agents/README.md).
- See all commands in [CLI Reference](cli-reference.md).
- Read team and automation patterns in [Workflows](workflows.md).
