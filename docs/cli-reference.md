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

### `icm init [--harness <name>] [--force]`

Set up the current directory as an ICM repository.

- `--harness auto` (default): detect the harness and fall back to `agents`.
- `--harness claude|cursor|codex|gemini|vscode|agents`: connect a specific harness.
- `--harness=name` is also accepted.
- `--force`: rerun setup in an initialized repo to add missing files. Existing files are still not overwritten.
- An unknown harness exits `2` before any files are created.

If the current directory or any parent already contains ICM stage files or `ICM_RULES.md`, `init` prints the existing root and exits `0` without creating files. Run it from that root instead of a subfolder.

What it creates if missing:

- `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`
- `icm/auto.json` (automatic memory and cleanup config)
- `graphify-out/memory/LESSONS.md`
- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `ICM_RULES.md`, `SKILL.md`, `HARNESSES.md`
- `.cursor/rules/icm-agent-memory.mdc`, `.github/copilot-instructions.md`

Existing files are never overwritten. If a file exists, it is left as-is. `init` also does not rewrite an unchanged managed hook and never writes global agent config or `~/.claude` files.

```bash
cd my-project
icm init
icm init --harness cursor
icm init --force
```

### `icm connect [harness] [--with-global]`

Connect the repository to a harness. Default target is `auto`. Global paths require `--with-global`.

| Target | Action |
|--------|--------|
| `auto` | Detect harness, fall back to `agents` |
| `claude` | Ensure `CLAUDE.md` exists; with `--with-global`, copy `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md` when that folder exists |
| `cursor` | Ensure `.cursor/rules/icm-agent-memory.mdc` and `AGENTS.md` exist |
| `codex` | Ensure `AGENTS.md` exists |
| `gemini` | Ensure `GEMINI.md` exists |
| `vscode` | Ensure `AGENTS.md` and `.github/copilot-instructions.md` exist |
| `agents` | Ensure `AGENTS.md` exists |

Notes:

- `icm init` and `icm connect claude` skip the global skill by default. `--with-global` explicitly opts in; it skips the copy if `~/.claude` does not exist.
- `connect` adds missing rule files and does not overwrite them. An existing `~/.claude/skills/icm-guide/SKILL.md` is kept and the output says `existing file kept`.
- `remember`, `guide`, `auto run`, `init`, `connect`, `graph update`, MCP audit appends, and extension rule/config writes serialize through the workspace mutation lock `graphify-out/.icm.lock` (PID, time, token; stale locks expire safely). Lesson append and trimming keep the inner `LESSONS.lock` so direct writers cannot race.
- Unknown harness names print an error and exit with code `2`.

```bash
icm connect
icm connect claude
icm connect gemini
```

### `icm detect`

Print the detected harness: `claude`, `cursor`, `codex`, `gemini`, `vscode`, or `unknown`.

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

### `icm recall [query] [--query Q] [--limit N] [--budget N]`

Print `graphify-out/memory/LESSONS.md`. If the file does not exist, print `(no lessons yet)` and exit `0`.

- With no query, print the full file, same as before.
- With a query (positional words or `--query Q`), rank lessons by query word overlap, recency, pinning, and local importance. Placeholder and test lessons are skipped. `--limit N` caps matches (default `10`). `--budget N` limits the approximate output tokens (characters divided by four).
- Recall writes aggregate counts to `graphify-out/metrics.json`; it does not store query text or lesson text there.

```bash
icm recall
icm recall --query "database migrations" --budget 150
icm recall "release checks" --limit 3
```

### `icm mcp [--root <workspace>]`

Run an optional local MCP server on stdin/stdout. Messages are newline-delimited JSON-RPC 2.0. It makes no network calls and needs no API key. `--root` pins the workspace path instead of using the current folder; `initialize` returns that path as `workspaceRoot` in the result. When an agent saves a lesson through MCP, the server appends an audit line with the client name and version to `graphify-out/mcp/audit.log`.

Tools:

| Tool | Arguments | Result |
|------|-----------|--------|
| `recall_lessons` | optional `query`, `limit`, `budget` | Full `graphify-out/memory/LESSONS.md` text, or ranked matches for `query` inside `budget` tokens |
| `remember_lesson` | `text` (required), `stage`, `pin` | Saves a lesson the same way as `icm remember` |
| `graph_query` | `query` (required), `budget` | Runs the same lookup as `icm graph query` |

Example client config (stdio):

```json
{
  "mcpServers": {
    "icm": {
      "command": "icm",
      "args": ["mcp"]
    }
  }
}
```

`icm mcp --help` prints usage and exits `0`. Unknown arguments exit `2`. Tool failures return `isError: true` in the result content so the client can show them.

```bash
icm mcp --help
```

### `icm guide`

Run the built-in guided workflow. It requires an initialized repository; an uninitialized folder exits `1` and creates no files.

1. List existing `icm/0*/CONTEXT.md` files.
2. Save a lesson for stage `01-problem`.
3. Save a lesson for stage `02-planning`.
4. Run cleanup using the configured cleanup rules, unless `cleanup.enabled` is false.

The two guide lessons use text deduplication, so repeated runs do not append them again.

```bash
icm guide
```

### `icm remember [--pin] "<text>" [stage]`

Save a lesson to `graphify-out/memory/LESSONS.md`.

- Text is required; missing or blank text exits `2` with usage.
- Newlines and carriage returns are replaced with spaces in text and stage.
- Stage is optional. When present it is shown as `[stage]`.
- `--pin` adds the `[pinned]` marker to the lesson text so retention keeps it ahead of unpinned lessons.
- If an identical formatted line already exists (same timestamp, stage, and text), the save is a no-op. A lesson saved at a different second is added.
- Lesson writes take `graphify-out/memory/LESSONS.lock`; concurrent saves wait briefly and serialize.
- After saving, the command refreshes only `graphify-out/graph.json` with the built-in graph engine unless `ICM_SKIP_GRAPH=1`. It does not write the report, HTML, or cluster data. Refresh failures do not fail the save.
- If the file does not exist, it is created with a header.
- The file keeps its two header lines and is capped at `memory.max_lines` from `icm/auto.json` (default 100 lines total). Values `1` and `2` become `3`; values above `100` and values `0` or less become `100`. Trimming keeps `max_lines - 2` lesson lines, highest local rule score first (`[pinned]` adds 1000; each distinct important phrase adds 10). Equal scores keep newer lessons. Selected lessons stay in chronological order. Other lines drop on the first trim.

```bash
icm remember "Run migrations before integration tests" 03-implementation
icm remember "Check PowerShell quoting on Windows"
```

### `icm clean`

Remove artifacts selected by `cleanup.patterns` in `icm/auto.json` under the repository root. It uses the same config loading and pattern resolution as `icm auto run`.

Rules:

- Patterns are simple file or directory name globs. A matching directory and everything inside it are removed.
- When `icm/auto.json` is missing, or `patterns` is absent or empty, the built-in defaults apply: `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`.
- `cleanup.min_age_minutes`, `cleanup.exclude`, and `cleanup.remove_empty_dirs` also apply. Empty directories are removed deepest first when `remove_empty_dirs` is true (the default).
- When `cleanup.enabled` is false, `icm clean` prints `cleanup: disabled (cleanup.enabled=false)` and removes nothing.
- `icm clean` runs on demand when the top-level automatic mode `enabled` is false, as long as `cleanup.enabled` is true.
- Invalid config exits `1` without removing files.

Never touched:

- `.git` and everything inside it
- `icm/`, `graphify-out/memory/`, `graphify-out/auto/`
- `graphify-out/auto.lock`, `graphify-out/memory/LESSONS.lock`, stale lock quarantine files, and the configured audit log with its backups
- Files tracked by git. Inside a git repository, a failure to get the tracked-file list is reported and exits `1`.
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

### `icm doctor [--fix] [--json] [--strict]`

Check the setup, guardrails, and health. Prints `ok`, `FAIL`, and `info` lines and exits `1` if a core check fails or a health error exists. Warnings alone exit `0`, unless `--strict` is set. `--json` prints one machine-readable object.

Core checks:

- All five ICM `CONTEXT.md` files exist
- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, and the Cursor rule exist
- Cleanup refuses `/`
- Cleanup refuses the home directory
- Harness detection runs
- Auto config is valid
- Info line for built-in graph engine state

Health warnings:

- Graph is missing, empty, unreadable, or built for a different folder
- Graph is behind git `HEAD`
- Graph includes ignored or generated nodes from an old build
- Graph report or HTML outputs are missing or older than `graph.json`
- Graph exists but the lessons file is missing
- Latest lesson is stale (7 or more days and 5 or more commits old)
- Lessons look like test or starter placeholders
- All stage `CONTEXT.md` files still match starter templates

`--fix` runs safe repairs under the workspace mutation lock. It creates missing baseline files and rebuilds the graph when a graph issue is present. It never overwrites existing lessons or edited stage context. Fixes that need human judgment (low-signal lessons, template stage context) print a manual fix hint.

Exit codes: `0` when core checks pass and no error exists, `1` when a core check or health error exists, or when `--strict` is set and warnings remain, and `2` on usage errors.

```bash
icm doctor
icm doctor --fix
icm doctor --json
icm doctor --strict
```

### `icm metrics [--json] [--export PATH]`

Show local usage and value counts. Metrics are stored in `graphify-out/metrics.json` and use aggregate counts only: no code, paths, query text, or lesson text.

Output includes:

- Usage: active days, command counts, MCP client names, graph update count
- Value: query total, matched queries, hit rate, average nodes and tokens per query, recall counts and average tokens
- Memory: lesson count, pinned count, low-signal count, latest lesson age, stale flag, template stage count
- Graph: node and edge counts, stale flag, commits behind, ignored node and edge counts
- Audit: automatic run and save totals, MCP remember saves
- Health: status, warning count, error count, and issue codes

`--export PATH` writes the same JSON to a file. Set `ICM_NO_METRICS=1` to disable metrics writes.

```bash
icm metrics
icm metrics --json
icm metrics --export metrics.json
```

### `icm auto run|status|enable|disable`

Automatic lesson capture and safe cleanup driven by `icm/auto.json`.

```bash
icm auto run [--trigger manual|post-commit|post-merge|pre-push] [--dry-run] [--json]
icm auto status [--json]
icm auto enable
icm auto disable
```

`run` reads the commit message from `.git/COMMIT_EDITMSG` (or `.git/MERGE_MSG` then `.git/COMMIT_EDITMSG` for `post-merge`). It tests each line against `memory.patterns` in order (default: `Lesson: <text>`); the first matching pattern wins, using its first capture group or the full match when no group exists. It maps each lesson to a stage by case-insensitive substring match in `stage_map` (longest key wins, lexical order breaks ties) and otherwise uses `default_stage`.

Empty lesson text is ignored, duplicate text within one commit message is ignored silently, and text already present in `graphify-out/memory/LESSONS.md` is skipped with reason `duplicate` regardless of timestamp or stage. New lessons are appended to `LESSONS.md` with the configured `memory.max_lines` cap. Retention uses a deterministic local rule score, not a semantic model: `[pinned]` adds 1000, each distinct important phrase adds 10, and equal scores keep newer lessons. Selected lessons stay in original order.

All lesson writers take `graphify-out/memory/LESSONS.lock` around the read, trim, and write; a dead or 10-minute-old lock is reclaimed automatically. When `cleanup.enabled` is true, `icm auto run` cleans artifacts using the configured patterns, minimum age, exclusions, tracked-file protection, and empty-directory rule from the same config path as `icm clean`; when it is false, it removes nothing. A non-dry run creates `graphify-out/auto.lock` atomically with PID, start time, and token; a dead or 10-minute-old lock is reclaimed automatically. When `memory.refresh_graph` is true and new lessons exist, it refreshes only `graph.json` once unless `ICM_SKIP_GRAPH=1`. A non-dry run that gets past config and lock adds one JSON line to the audit log, rotating existing content at 256 KiB with up to three backups. Entries over 256 KiB are compacted with truncated strings and `"truncated":true` so each line fits the cap. Cleanup failures, graph refresh failures, missing git-tracked-file protection inside a repo, and other errors are recorded in the result and audit entry and exit `1`.

- `--dry-run` predicts saved lessons and removals without changing files, the audit log, or the lock.
- `--json` prints one machine-readable object; errors also go to stderr.
- A disabled config or environment override exits `0` and changes nothing.
- Exit `0` on success, `1` on config, lock, cleanup, git-protection, graph-refresh, audit, guardrail, or write errors, and `2` on usage errors.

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

### `icm graph update [path] [--no-cluster] [--no-viz] [--out DIR]`

Scan a repository and write `graphify-out/graph.json`, `GRAPH_REPORT.md`, and `graph.html`. `--no-cluster` skips communities, `--no-viz` skips the HTML view, and `--out DIR` changes the output directory. Every update scans and writes outputs. Extraction skips paths matched by root and nested `.gitignore` files and common build folders such as `dist`, `build`, and `out`. Unknown flags exit `2`.

### `icm graph extract [path] [--code-only] [--deep] [--out DIR]`

Extraction-focused entry point. `--code-only` skips all non-code files, including documentation and notes outside code. `--deep` raises the per-file size limit from 2 MiB to 16 MiB and the generic call limit from 250 to 1000 per file.

### `icm graph watch [path] [--interval 2s] [--once]`

Rebuild the graph when files change. `--once` runs one update and exits.

### `icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false]`

Start a local live dashboard at `http://127.0.0.1:8765`. The server builds the graph if it is missing, serves the dashboard at `/`, serves graph JSON at `/api/graph` with ETag support, and rebuilds the graph when files change. Use `--watch=false` to serve a fixed snapshot. The server binds to localhost only.

### `icm graph cluster-only [path] [--no-label] [--no-viz] [--graph PATH]`

Recompute communities from an existing graph and rewrite outputs.

### `icm graph label [path] [--graph PATH]`

Assign readable community labels in the existing graph.

### `icm graph query "<question>" [--budget N] [--dfs] [--seed X] [--context C] [--graph PATH]`

Search the graph and print matching nodes with a token budget. Ranking puts production code above tests, docs, modules, and generated paths. `--budget` counts the complete output, including the header and edge lines. `--json` prints an object with nodes, edges, `approx_tokens`, and `truncated`. Exits `4` when nothing matches.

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

Append one timestamped line to `graphify-out/memory/RESULTS.md` or `graphify-out/memory/REFLECTIONS.md`. These files have no duplicate check, line cap, or importance score, and they are not loaded into `graph.json`.

### `icm graph merge-graphs <graph.json>... [--out PATH]`

Merge graph files into one graph.

### `icm graph global [path] [--out PATH]`

Build or merge a global graph from multiple repositories.

### `icm graph status [--graph PATH]`

Print graph file location and counts.

### `icm check-update [--json]`

Check GitHub Releases for the newest stable CLI release (a `vX.Y.Z` tag) and compare it with this binary. Extension releases (`extension-vX.Y.Z`), drafts, and prereleases are skipped. The check uses the network only when you run this command, times out after 5 seconds, and reads at most 2 MiB of JSON.

Output shows `current`, `latest`, and either `up to date` or `update available` with the release URL. `--json` prints the same data as JSON (`current`, `latest`, `update_available`, `release_tag`, `release_url`). Set `ICM_UPDATE_API_URL` to read the release list from a mirror or a local test server.

Exit codes: `0` when the check ran (also when an update is available), `1` when the check failed (offline, HTTP error, or no stable release), `2` on usage errors.

`icm graph check-update [--json]` is an alias. `icm graph provider` prints the local built-in extractor.

### `icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false] [--allow-host HOST]`

The dashboard listens on `127.0.0.1` only. Requests with a `Host` header other than `127.0.0.1`, `localhost`, or `[::1]` get `403 Forbidden` (this blocks DNS rebinding). Repeat `--allow-host` to accept a forwarded host name, for example a tunnel or port-forwarding domain. Responses set `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and the page sets a strict Content-Security-Policy.

### `icm graph clone <url> [dest] [--no-graph]`

Clone a repository with git, then build its graph unless `--no-graph` is set. Pass `--` before a URL or destination that starts with a dash. Together with `check-update`, this is the only command that uses the network, and only when you run it.

### `icm graph hook install|uninstall`

Same behavior as `icm hook install|uninstall`.

See [Built-in Graph Engine](graphify.md) for outputs, extraction details, and visualization formats.

## Environment variables

| Variable | Used by | Effect |
|----------|---------|--------|
| `ICM_SKIP_GRAPH` | `remember`, `guide`, `auto` | Set to `1` to skip the automatic graph refresh |
| `ICM_NO_METRICS` | `metrics` writers | Set to `1` to skip writes to `graphify-out/metrics.json` |
| `ICM_UPDATE_API_URL` | `check-update` | Release list endpoint used by the update check (default: GitHub Releases API). Use it for a mirror or a local test server |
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
| `graphify-out/memory/LESSONS.lock` | `init` (placeholder creation), `remember`, `guide`, `auto run` (held during a lesson write, removed after) |
| `graphify-out/auto/audit.log` | `auto run` (non-dry, enabled, after config and lock) |
| `graphify-out/auto.lock` | `auto run` (held during a non-dry run, removed after) |
| `graphify-out/.icm.lock` | `remember`, `guide`, `auto run`, `init`, `connect`, `graph update`, MCP audit append, and extension rule/config writes (held during a mutation, removed after; includes PID, time, token) |
| `graphify-out/mcp/audit.log` | MCP `remember_lesson` (client name, version, stage, text preview; bounded) |
| `graphify-out/memory/RESULTS.md`, `REFLECTIONS.md` | `graph save-result`, `graph reflect` (appends are serialized with the lesson lock) |
| `graphify-out/graph.json`, `GRAPH_REPORT.md`, `graph.html` | `graph update`, `cluster-only`; `remember`, `guide`, and `auto run` refresh `graph.json` only |
| `graphify-out/metrics.json` | `session`, `recall`, `remember`, `graph query`, `graph update`, `metrics` (aggregate counts only; skipped when `ICM_NO_METRICS=1`) |
| Graph exports (SVG, GraphML, Cypher, wiki, Obsidian, callflow, JSON) | `graph export` |
| `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `ICM_RULES.md`, `SKILL.md`, `HARNESSES.md`, `.cursor/rules/icm-agent-memory.mdc`, `.github/copilot-instructions.md` | `init`/`connect` (only if missing) |
| `~/.claude/skills/icm-guide/SKILL.md` | `connect claude --with-global` or extension plan opt-in only |
| `.git/hooks/post-commit`, `post-merge`, `pre-push` | `hook install`, `init` (managed block only) |

## Memory, handoff, skills, and workspace commands

These commands use the extended Markdown store described in [Memory, Scopes, and Markdown Format](memory-format.md).

| Command | Purpose |
|---------|---------|
| `remember [--pin] [--global] [--kind K] [--topic T] [--source S] "<text>" [stage]` | Save project memory (or global memory with `--global`). Kinds: lesson, decision, fact, preference, failed, question, handoff |
| `recall [query] [--limit N] [--budget N] [--scope all\|project\|global] [--kind K] [--json]` | Classic recall without the new flags; with them, reads both scopes and marks each hit |
| `memory list [--scope S] [--query Q] [--kind K] [--topic T] [--status active\|archived\|all\|pinned] [--json]` | List records |
| `memory show <id> [--json]` | Record, links, history |
| `memory edit <id> <text>` | Replace text; old text stays in `HISTORY.md` |
| `memory pin <id>` / `memory unpin <id>` | Pin or unpin |
| `memory archive <id>` / `memory restore <id>` | Move to or from `ARCHIVE.md` |
| `memory history <id> [--json]` | Change log |
| `memory restore-version <id> <n>` | Restore the n-th text version |
| `memory link <from> <kind> <to> [--note N]` / `memory unlink <from> <kind> <to>` | Manage links |
| `memory merge <keep> <other> [--text T]` | Merge text, archive other, add `supersedes` |
| `memory check [--dry-run] [--json]` | Local conflict scan; adds `conflicts_with` links unless `--dry-run` |
| `memory review <keep> <other> <keep\|keep_other\|merge\|dismiss> [--text T]` | Resolve a flagged conflict |
| `memory topics [--json]` / `knowledge [--json]` | Memory grouped by topic |
| `handoff create [--global] [--title T] --goal G` | Open a handoff |
| `handoff list [--scope S] [--status open\|claimed\|closed] [--json]` / `handoff show <id> [--json\|--prompt]` | Read handoffs |
| `handoff claim <id> [--owner name]` / `handoff update <id> <done\|blockers\|decisions\|verify> <text>` / `handoff close <id>` / `handoff reopen <id>` | Change handoff state |
| `skills list [--json] [--source S]` / `skills show <name> [--source S]` | Read-only skill inventory |
| `skills diff <name> --from S --to S` / `skills sync <name> --from S --to S [--write]` | Compare and copy skills (`--write` keeps a `.bak`) |
| `ui [--port 8765] [--root PATH] [--read-only] [--no-open] [--token TOKEN]` | Local workspace UI on `127.0.0.1` (alias `serve`) |
| `ai status \| setup \| enable \| disable \| test \| queue \| approve \| reject \| undo \| run \| capture \| import \| hook` | Optional AI summaries and proposals; off by default; `icm ai help` lists flags |
| `summarize <file> [--client C] [--dry-run] [--keep-transcript] [--json]` | Summarize one transcript file with the chosen provider and save or queue records |

New files written: `LINKS.md`, `HISTORY.md`, `ARCHIVE.md` beside `LESSONS.md`; `icm/handoffs/<id>.md`; global files under `$ICM_HOME` (default `~/.icm`). AI files: `graphify-out/ai/` (`audit.log`, `proposals.json`, `queue.json`, `batches.json`), `graphify-out/sessions/`, and user settings in `$ICM_HOME/config.json`. See [Local Workspace UI](workspace.md) for the HTTP API.
