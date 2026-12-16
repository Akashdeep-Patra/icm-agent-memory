# CLI Reference

The `icm` binary is the main interface. In a cloned repo you can use `./icm-memory.sh` instead for most commands.

## Syntax

```bash
icm <command> [args...]
```

On Windows, the executable is `icm.exe`; type `icm` in PowerShell or Command Prompt once it is on your PATH.

Legacy wrapper (bash + Python 3, run from anywhere inside the cloned repo):

```bash
./icm-memory.sh <command> [args...]
```

The wrapper supports: `guide`, `remember`, `recall`, `clean`, `status`, `doctor`, `detect`, `session`, `connect`, `hook`, `help`. It does not have `init` or `version`.

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | Runtime error, write failure, or guardrail refusal |
| `2` | Usage error, unknown command, unknown harness, or missing required argument |

## Commands

### `icm help`

Aliases: `icm -h`, `icm --help`

Print usage and the command list.

```bash
icm help
```

### `icm version`

Aliases: `icm --version`

Print the version.

```bash
icm version
# icm 1.2.3
```

Release builds stamp the version from the release tag. `go install ...@version` builds report the module version. A direct `go build` without ldflags prints `icm 0.0.0-dev`.

### `icm init [--harness <name>]`

Set up the current directory as an ICM repository.

- `--harness auto` (default): detect the harness and fall back to `agents`.
- `--harness claude|cursor|codex|gemini|agents`: connect a specific harness.
- `--harness=name` is also accepted.

What it creates if missing:

- `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`
- `graphify-out/memory/LESSONS.md`
- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`
- `.cursor/rules/icm-agent-memory.mdc`

Existing files are never overwritten. If a file exists, it is left as-is.

```bash
cd my-project
icm init
icm init --harness cursor
```

### `icm connect [harness]`

Connect the repository to a harness. Default target is `auto`.

| Target | Action |
|--------|--------|
| `auto` | Detect harness, fall back to `agents` |
| `claude` | Ensure `CLAUDE.md` exists; copy `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md` |
| `cursor` | Ensure `.cursor/rules/icm-agent-memory.mdc` and `AGENTS.md` exist |
| `codex` | Ensure `AGENTS.md` exists |
| `gemini` | Ensure `GEMINI.md` exists |
| `agents` | Ensure `AGENTS.md` exists |

Notes:

- During `icm init`, `claude` only copies the skill if `~/.claude` already exists. Explicit `icm connect claude` creates the skill folder.
- `connect` adds missing rule files and does not overwrite them.
- Unknown harness names print an error and exit with code `2`.

```bash
icm connect
icm connect claude
icm connect gemini
```

### `icm detect`

Print the detected harness: `claude`, `cursor`, `codex`, `gemini`, or `unknown`.

Detection checks environment variables first, then parent process names up to five levels. See [Agent Overview](agents/README.md).

```bash
$ icm detect
claude
```

### `icm session`

Start-of-session output. Prints:

- Detected harness
- Rule file for that harness
- Last up to 30 lines of `graphify-out/memory/LESSONS.md` (or `(no lessons yet)`)
- Existing ICM stage files
- Next-step command hints

```bash
icm session
```

### `icm recall`

Print the full `graphify-out/memory/LESSONS.md`. If the file does not exist, print `(no lessons yet)` and exit `0`.

```bash
icm recall
```

### `icm guide`

Run the built-in guided workflow:

1. List existing `icm/0*/CONTEXT.md` files.
2. Save a lesson for stage `01-problem`.
3. Save a lesson for stage `02-planning`.
4. Clean stale artifacts.

The two lessons are the same each run; exact duplicates at the same second are skipped.

```bash
icm guide
```

### `icm remember "<text>" [stage]`

Save a lesson to `graphify-out/memory/LESSONS.md`.

- Text is required; missing or blank text exits `2` with usage.
- Newlines and carriage returns are replaced with spaces in text and stage.
- Stage is optional. When present it is shown as `[stage]`.
- If `graphify` is on PATH and `ICM_SKIP_GRAPHIFY` is not `1`, the command also runs `graphify update <root> --no-cluster` best-effort.
- If the file does not exist, it is created with a header.
- The file keeps its two header lines and is capped at 100 lines total.

```bash
icm remember "Run migrations before integration tests" 03-implementation
icm remember "Check PowerShell quoting on Windows"
```

### `icm clean`

Remove stale artifacts under the repository root.

Removed:

- `__pycache__` directories and their contents
- Files matching `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, `.graphify_learning.json.bak`
- Empty directories, deepest first

Never touched:

- `.git` and everything inside it
- Paths outside the repository root

Refused with exit code `1`:

- `/` and the Windows volume root
- The home directory (`HOME` or `USERPROFILE`)
- Missing paths or non-directories
- Symlinks that resolve to a refused path

```bash
icm clean
```

### `icm status`

Print:

- Project root
- Detected harness
- `icm` version
- Graphify state: installed path or local fallback
- Lessons file path and lesson count, or a hint to run `icm init`

```bash
icm status
```

### `icm doctor`

Check the setup and guardrails. Prints `ok`, `FAIL`, and `info` lines and exits `1` if any check fails.

Checks:

- All five ICM `CONTEXT.md` files exist
- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, and the Cursor rule exist
- Cleanup refuses `/`
- Cleanup refuses the home directory
- Harness detection runs
- Info line for Graphify availability

```bash
icm doctor
```

### `icm hook install|uninstall`

Manage an optional git `post-commit` hook that runs cleanup after each commit.

Hook body:

```sh
#!/bin/sh
# icm-agent-memory post-commit cleanup
(command -v icm >/dev/null 2>&1 && icm clean >/dev/null 2>&1) || python3 graphify/auto_cleanup.py >/dev/null 2>&1 || true
```

Behavior:

- `install` requires a `.git` directory in the project root.
- `install` refuses to overwrite an existing hook that does not contain the `# icm-agent-memory post-commit cleanup` marker.
- `uninstall` removes the hook only if it is managed by this tool. A foreign hook is left in place and exits `0`.
- Missing or unknown subcommand exits `2` with usage.

```bash
icm hook install
icm hook uninstall
```

## Environment variables

| Variable | Used by | Effect |
|----------|---------|--------|
| `ICM_SKIP_GRAPHIFY` | `remember`, `guide` | Set to `1` to skip the optional `graphify update` call |
| `ICM_GIT_DIR` | `hook` | Override the `.git` directory path (mainly for tests and custom layouts) |
| `HOME` / `USERPROFILE` | `connect`, `clean`, `doctor` | Home directory used for the Claude skill path and home cleanup guardrail |
| Harness variables | `detect`, `session`, `init`, `connect` | See [Agent Overview](agents/README.md) |

## Files written

| Path | Written by |
|------|------------|
| `icm/01-problem/CONTEXT.md` ... `icm/05-reflection/CONTEXT.md` | `init` (only if missing) |
| `graphify-out/memory/LESSONS.md` | `init` (if missing), `remember`, `guide` |
| `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`, `.cursor/rules/icm-agent-memory.mdc` | `init`/`connect` (only if missing) |
| `~/.claude/skills/icm-guide/SKILL.md` | `connect claude` |
| `.git/hooks/post-commit` | `hook install` |

## Legacy wrapper differences

`./icm-memory.sh` runs the Python and bash implementations from the cloned repo:

- Always runs in the repo where the script lives.
- Requires `python3`.
- Supports `status` fields for Python version and background loop PID.
- `guide` delegates to `./icm-guide.sh`, which may start the background trigger loop.
- `remember`/`clean` use `graphify/auto_memory.py` and `graphify/auto_cleanup.py`.
- Does not have `init` or `version`.

Use the binary when you want fast setup in any repo, Windows support, or no Python dependency.
