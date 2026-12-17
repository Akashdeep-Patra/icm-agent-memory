# CLI Reference

The `icm` binary is the interface for memory, harness setup, cleanup, and the built-in graph engine.

## Syntax

```bash
icm <command> [args...]
icm graph <subcommand> [args...]
```

On Windows, the executable is `icm.exe`; type `icm` in PowerShell or Command Prompt once it is on your PATH.

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | Runtime error, write failure, or guardrail refusal |
| `2` | Usage error, unknown command, unknown harness, or missing required argument |
| `4` | Graph query, path, explain, or affected lookup found no match |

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
- `icm/auto.json` (automatic memory and cleanup config)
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
- After saving, the command refreshes `graphify-out/graph.json` with the built-in graph engine unless `ICM_SKIP_GRAPH=1`. Refresh failures do not fail the save.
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
- Files matching `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`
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
- Built-in graph state: node and edge counts, or a hint to run `icm graph update`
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
- Info line for built-in graph engine state

```bash
icm doctor
```

### `icm auto run|status|enable|disable`

Automatic lesson capture and safe cleanup driven by `icm/auto.json`.

```bash
icm auto run [--trigger manual|post-commit|post-merge|pre-push] [--dry-run] [--json]
icm auto status [--json]
icm auto enable
icm auto disable
```

`run` reads the commit message from `.git/COMMIT_EDITMSG` (or `.git/MERGE_MSG` for `post-merge`), extracts lines matching the configured patterns (default: `Lesson: <text>`), maps each lesson to a stage, skips empty and duplicate lessons, and appends them to `graphify-out/memory/LESSONS.md` with the configured line cap. It then cleans stale artifacts using the configured patterns, minimum age, exclusions, and tracked-file protection. A non-dry run uses a lock file, writes atomically, refreshes `graph.json` once when new lessons exist unless `ICM_SKIP_GRAPH=1`, and appends one JSON line to the audit log.

- `--dry-run` predicts saved lessons and removals without changing files, the audit log, or the lock.
- `--json` prints one machine-readable object.
- A disabled config or environment override exits `0` and changes nothing.
- Exit `0` on success, `1` on config, lock, guardrail, or write errors, and `2` on usage errors.

`status` prints enabled state, config path, memory and cleanup settings, hook state, lesson count, and audit log path. `enable` and `disable` update only the `enabled` field in `icm/auto.json`.

See [Automatic Memory and Cleanup](auto.md) for the config format, defaults, rules, and audit log.

### `icm hook install|uninstall`

Manage managed git hooks (`post-commit`, `post-merge`, `pre-push`) selected in `icm/auto.json` (default: `post-commit` only).

Hook body for `post-commit`:

```sh
#!/bin/sh
# >>> icm-agent-memory managed block >>>
# icm-agent-memory post-commit cleanup
(command -v icm >/dev/null 2>&1 && icm auto run --trigger post-commit >/dev/null 2>&1) || true
# <<< icm-agent-memory managed block <<<
```

Behavior:

- `install` requires a `.git` directory in the project root.
- `install` updates only the marked block and keeps lines outside it.
- `install` refuses to overwrite an existing foreign hook with no managed marker.
- `uninstall` removes only the managed block. A foreign hook is left in place and exits `0`.
- `icm init` installs enabled hooks when `.git` exists, never overwrites a foreign hook, and reports skipped hooks.
- Missing or unknown subcommand exits `2` with usage.

```bash
icm hook install
icm hook uninstall
```

## Graph commands

`icm graph` is the built-in local knowledge graph engine. It extracts code, docs, notes, and lessons, clusters the graph, queries it, and writes visualizations and exports. Run `icm graph help` for built-in usage.

### `icm graph update [path] [--no-cluster] [--no-viz] [--force] [--out DIR]`

Scan a repository and write `graphify-out/graph.json`, `GRAPH_REPORT.md`, and `graph.html`. `--no-cluster` skips communities, `--no-viz` skips the HTML view, `--force` bypasses the change check, and `--out DIR` changes the output directory.

### `icm graph extract [path] [--code-only] [--deep] [--out DIR]`

Extraction-focused entry point. `--code-only` skips docs and notes; `--deep` enables larger files and deeper relations.

### `icm graph watch [path] [--interval 2s] [--once]`

Rebuild the graph when files change. `--once` runs one update and exits.

### `icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false]`

Start a local live dashboard at `http://127.0.0.1:8765`. The server builds the graph if it is missing, serves the dashboard at `/`, serves graph JSON at `/api/graph` with ETag support, and rebuilds the graph when files change. Use `--watch=false` to serve a fixed snapshot. The server binds to localhost only.

### `icm graph cluster-only [path] [--no-label] [--no-viz] [--graph PATH]`

Recompute communities from an existing graph and rewrite outputs.

### `icm graph label [path] [--graph PATH]`

Assign readable community labels in the existing graph.

### `icm graph query "<question>" [--budget N] [--dfs] [--seed X] [--context C] [--graph PATH]`

Search the graph and print matching nodes with a token budget. Exits `4` when nothing matches.

### `icm graph explain <symbol> [--graph PATH]`

Show a symbol's incoming and outgoing relations with files and lines. Exits `4` when the symbol is not found.

### `icm graph path <from> <to> [--undirected] [--graph PATH]`

Print the shortest path between two symbols. Exits `4` when no path exists.

### `icm graph affected <symbol> [--depth N] [--relation R] [--graph PATH]`

Find dependents of a symbol. Structural edges are ignored by default. Exits `4` when nothing is found.

### `icm graph god-nodes [--limit N] [--graph PATH]`

List the most connected nodes.

### `icm graph tree [--graph PATH]`

Print a compact hierarchy view of the graph.

### `icm graph benchmark [--iterations N] [--json] [--graph PATH]`

Measure load, query (BFS and DFS), explain, shortest path, affected, clustering, report, HTML, JSON, and save speed. `--iterations N` sets the sample count (default 20); `--json` prints machine-readable results.

### `icm graph export <format> [--graph PATH] [--out PATH]`

Export the graph. Formats: `html`, `callflow-html`, `wiki`, `obsidian`, `svg`, `graphml`, `neo4j`, `falkordb`, `json`.

### `icm graph save-result "<text>"` and `icm graph reflect "<text>"`

Append work results to `graphify-out/memory/RESULTS.md` or reflections to `graphify-out/memory/REFLECTIONS.md`.

### `icm graph merge-graphs <graph.json>... [--out PATH]`

Merge graph files into one graph.

### `icm graph global [path] [--out PATH]`

Build or merge a global graph from multiple repositories.

### `icm graph status [--graph PATH]`

Print graph file location and counts.

### `icm graph provider` and `icm graph check-update`

`provider` prints the local built-in extractor. `check-update` prints the current version and update channel.

### `icm graph clone <url> [dest] [--no-graph]`

Clone a repository with git, then build its graph unless `--no-graph` is set. This is the only command that uses the network, and only when you run it.

### `icm graph hook install|uninstall`

Same behavior as `icm hook install|uninstall`.

See [Built-in Graph Engine](graphify.md) for outputs, extraction details, and visualization formats.

## Environment variables

| Variable | Used by | Effect |
|----------|---------|--------|
| `ICM_SKIP_GRAPH` | `remember`, `guide`, `auto` | Set to `1` to skip the automatic graph refresh |
| `ICM_AUTO` | `auto`, `init`, `hook` | Set to `0`, `false`, `off`, `no`, or `disabled` to disable automatic mode for one process |
| `ICM_AUTO_DISABLE` | `auto`, `init`, `hook` | Set to `1` (or `true`, `yes`, `on`) to disable automatic mode for one process |
| `ICM_GIT_DIR` | `hook`, `graph clone`, `graph hook` | Override the `.git` directory path (mainly for tests and custom layouts) |
| `HOME` / `USERPROFILE` | `connect`, `clean`, `doctor` | Home directory used for the Claude skill path and home cleanup guardrail |
| Harness variables | `detect`, `session`, `init`, `connect` | See [Agent Overview](agents/README.md) |

## Files written

| Path | Written by |
|------|------------|
| `icm/01-problem/CONTEXT.md` ... `icm/05-reflection/CONTEXT.md` | `init` (only if missing) |
| `icm/auto.json` | `init` (if missing), `auto enable`, `auto disable` |
| `graphify-out/memory/LESSONS.md` | `init` (if missing), `remember`, `guide`, `auto run` |
| `graphify-out/auto/audit.log` | `auto run` (non-dry, enabled) |
| `graphify-out/auto.lock` | `auto run` (held during a non-dry run, removed after) |
| `graphify-out/memory/RESULTS.md`, `REFLECTIONS.md` | `graph save-result`, `graph reflect` |
| `graphify-out/graph.json`, `GRAPH_REPORT.md`, `graph.html` | `graph update`, `remember` (graph.json only), `cluster-only` |
| Graph exports (SVG, GraphML, Cypher, wiki, Obsidian, callflow, JSON) | `graph export` |
| `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`, `.cursor/rules/icm-agent-memory.mdc` | `init`/`connect` (only if missing) |
| `~/.claude/skills/icm-guide/SKILL.md` | `connect claude` |
| `.git/hooks/post-commit`, `post-merge`, `pre-push` | `hook install`, `init` (managed block only) |
