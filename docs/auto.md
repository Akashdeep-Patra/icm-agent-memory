# Automatic Memory and Cleanup

`icm` can capture lessons from explicit commit-message rules and clean stale artifacts automatically. One small JSON config file controls both jobs, with safe defaults and a disable switch. Automatic mode does not summarize lessons, use a semantic model, write documentation, or edit `icm/*/CONTEXT.md`. `icm graph update` builds the graph on demand; `icm auto run` only refreshes `graph.json` after new lessons are saved.

![Automatic memory and cleanup terminal output](assets/automemory.jpg)

## Quick start

```bash
cd your-project
icm init                 # creates icm/auto.json and installs managed hooks if .git exists
icm auto status          # show effective state
icm auto run --dry-run   # preview lesson capture and cleanup
icm auto disable         # turn automatic mode off
icm auto enable          # turn it back on
```

Managed hooks call `icm auto run --trigger post-commit` and ignore errors, so a commit is never blocked.

## Config file

Path: `icm/auto.json`. If missing, built-in defaults apply. A partial file overrides only the fields it contains. `icm init` creates the file with defaults only when it is missing.

Default config:

```json
{
  "version": 1,
  "enabled": true,
  "memory": {
    "enabled": true,
    "sources": ["commit_message"],
    "patterns": ["(?i)^\\s*Lesson:\\s*(.+)$"],
    "stage_map": {
      "problem": "01-problem",
      "plan": "02-planning",
      "implement": "03-implementation",
      "test": "04-testing",
      "reflect": "05-reflection"
    },
    "default_stage": "05-reflection",
    "max_lines": 100,
    "refresh_graph": true
  },
  "cleanup": {
    "enabled": true,
    "patterns": ["__pycache__", "*.pyc", "*.pyo", "*.bak", ".DS_Store"],
    "min_age_minutes": 0,
    "exclude": ["icm", "graphify-out/memory", ".git"],
    "remove_empty_dirs": true
  },
  "hooks": {
    "post_commit": true,
    "post_merge": false,
    "pre_push": false
  },
  "audit_log": "graphify-out/auto/audit.log"
}
```

### Master switch

- `enabled: false` disables all automatic work.
- `memory.enabled` and `cleanup.enabled` control each job in automatic runs. `cleanup.enabled` also controls cleanup in `icm clean` and `icm guide`.
- `ICM_AUTO=0` (or `false`, `off`, `no`, `disabled`) disables automatic mode for one process.
- `ICM_AUTO_DISABLE=1` (or `true`, `yes`, `on`) also disables automatic mode for one process.
- A disabled run exits `0` and changes nothing.

### Memory rules

- `sources` accepts only `commit_message`. For `post-merge`, the command reads `.git/MERGE_MSG` and falls back to `.git/COMMIT_EDITMSG`. Other triggers read `.git/COMMIT_EDITMSG`. `ICM_GIT_DIR` overrides the git directory.
- `patterns` is a list of Go regular expressions. Each commit-message line is tested in order and the first matching pattern wins. The first capture group is the lesson text. If a pattern has no capture group, the full match is used. The default matches `Lesson: <text>` in any case.
- Lesson text is trimmed and line breaks become spaces. Empty text is ignored. Duplicate text within one commit message is ignored silently.
- A lesson whose text already appears in `graphify-out/memory/LESSONS.md` is skipped with reason `duplicate`, even if its timestamp or stage differs. Automatic deduplication compares lesson text only, not timestamp or stage.
- `stage_map` maps keywords in the lesson text to stages. Matching is case-insensitive substring matching; the longest matching key wins, and equal-length keys are checked in lexical order. `default_stage` applies when nothing matches.
- `max_lines` is the total line limit of `LESSONS.md`, including the two header lines. The default is 100. Values `1` and `2` become `3`; values above `100` become `100`; `0` or a negative value becomes `100`. Manual `icm remember` uses the same cap. `icm init` seeds `LESSONS.md` with a third placeholder line; that line remains until the file is first trimmed by the cap.
- When the cap is exceeded, the file keeps the first two header lines and selects `max_lines - 2` lesson lines starting with `- `. Selection uses a deterministic local rule score, not a semantic model: `[pinned]` adds 1000, and each distinct phrase adds 10. Phrases are `must`, `never`, `always`, `required`, `security`, `privacy`, `secret`, `password`, `token`, `breaking`, `migration`, `rollback`, `backup`, `production`, `crash`, `race`, `deadlock`, `corruption`, `constraint`, `decision`, `trade-off`/`tradeoff`, `because`, `instead`, `data loss`, `do not`, `don't`, and `root cause`. Equal scores keep newer lessons. Selected lessons stay in their original order. `icm remember --pin` adds `[pinned]` to the text. Other lines drop on the first trim.
- All lesson writers (`icm remember`, `icm guide`, `icm auto run`, and `icm init` when it creates the placeholder) serialize through `graphify-out/memory/LESSONS.lock`. The lock is created atomically with the owner PID, start time, and token; a dead or 10-minute-old lock is reclaimed automatically. Manual saves wait briefly for the lock. Automatic text deduplication reads `LESSONS.md` under this lock.
- `refresh_graph: true` refreshes `graphify-out/graph.json` once after new lessons are saved. It runs only on a non-dry run with at least one new lesson, and it is skipped when `ICM_SKIP_GRAPH=1`. It writes only `graph.json`: no clustering, `GRAPH_REPORT.md`, or `graph.html`. On failure, `icm auto run` records a `graph refresh:` error in the result and audit entry and exits `1`. The lessons are already saved.
- Lesson text and stage are sanitized to stay on one line.

A lesson is added only when it matches an explicit configured pattern or when `icm remember` is called. It leaves `LESSONS.md` only when trimming removes it by rule score, or when a user edits the file.

### Cleanup rules

- `cleanup.enabled` controls cleanup in `icm auto run`, `icm clean`, and `icm guide`. When it is false, those commands remove nothing; `icm clean` and the guide print a disabled message and exit `0`. `icm clean` still runs on demand when only the top-level automatic mode `enabled` is false, as long as `cleanup.enabled` is true.
- `patterns` are simple file or directory name globs. Path separators and `..` are rejected. A matching directory and everything inside it are removed.
- Both `icm auto run` and `icm clean` read `cleanup.patterns` from `icm/auto.json`. When the file is missing or `patterns` is absent or empty, the built-in defaults apply: `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`.
- `min_age_minutes` skips a matched file or directory when its own modification time is newer than `now - min_age_minutes`; `0` removes matches regardless of age. A matching directory is removed with all its contents once its own modification time passes.
- `exclude` lists relative paths or globs to skip.
- `remove_empty_dirs: true` removes empty directories, deepest first, even when no pattern matches the directory name. It is independent of `patterns`.

Always protected, even if config allows them:

- `.git` and everything inside it
- `icm/` (stage context and auto config)
- `graphify-out/memory/` (lessons and work memory)
- `graphify-out/auto/` (audit log and backups)
- `graphify-out/auto.lock`, `graphify-out/memory/LESSONS.lock`, and stale lock quarantine files
- The configured `audit_log` location and its rotated backups
- Files tracked by git. Inside a git repository, a failure to get the tracked-file list is reported and exits `1`.
- Files that do not match any configured pattern. The default patterns do not select normal source files.

Cleanup also refuses `/`, the Windows volume root, the home directory, missing paths, non-directories, and symlinks to those paths.

### Hooks

`icm hook install` installs managed hooks for enabled events. `icm init` does the same when `.git` exists and automatic mode is enabled. Each hook has one marked block:

```sh
#!/bin/sh
# >>> icm-agent-memory managed block >>>
# icm-agent-memory post-commit cleanup
(command -v icm >/dev/null 2>&1 && icm auto run --trigger post-commit >/dev/null 2>&1) || true
# <<< icm-agent-memory managed block <<<
```

- Install updates only the marked block and keeps other lines.
- Install refuses an existing hook with no managed marker.
- Uninstall removes only the managed block.
- During `icm init`, a foreign hook is reported and left untouched; init still succeeds.

## Commands

| Command | Behavior |
|---------|----------|
| `icm auto run [--trigger <name>] [--dry-run] [--json]` | Run memory capture and cleanup once. Triggers: `manual`, `post-commit`, `post-merge`, `pre-push`. `--dry-run` writes nothing; `--json` prints one object. Creates `graphify-out/auto.lock` atomically with the PID, start time, and a token to stop overlapping runs, and takes `graphify-out/memory/LESSONS.lock` while saving lessons. A lock whose owner is dead or older than 10 minutes is reclaimed automatically. Exits `0` on success (including disabled runs), `1` on runtime, config, cleanup, git-protection, or audit errors, and `2` on usage errors. |
| `icm auto status [--json]` | Show effective state, config path, memory and cleanup settings, hook state per event, lesson count, and audit path. |
| `icm auto enable` / `icm auto disable` | Update only `enabled` in `icm/auto.json`. Create the file with defaults if missing. |

## Audit log

Each non-dry, enabled run that gets past config loading and lock acquisition adds one JSON line to `graphify-out/auto/audit.log`:

```json
{"time":"2026-12-17T10:30:00Z","trigger":"post-commit","saved":["Run tests before commit"],"removed":["/repo/src/a.bak"],"skipped":[{"text":"Keep code small","reason":"duplicate"}]}
```

The log records saved lessons, skipped duplicates, removed paths, and errors. Each entry is compacted to fit within 256 KiB: long strings are truncated to 2 KiB with `... [truncated]`, tail items drop from `removed`, `skipped`, `errors`, then `saved`, and the entry gets `"truncated":true`. If the existing log plus the new line would exceed 256 KiB, the existing file rotates to `audit.log.1`, older backups shift, and up to three backups (`audit.log.1` to `audit.log.3`) are kept. `graphify-out/auto` is hard-protected from cleanup, so user patterns cannot delete the log or its backups. It is a local file you can review or delete.

## Safety summary

- No network calls or external runtime. The only optional command is `git ls-files` to protect tracked files.
- The lock file uses an atomic exclusive create and is reclaimed if its owner is dead or older than 10 minutes.
- Inside a git repository, a failed `git ls-files` call is reported as an error instead of silently skipping tracked-file protection.
- Per-path cleanup failures (walk, directory read, remove) are collected in the run result and audit entry, and the run exits `1`.
- Lesson, audit, config, and hook writes use a unique temp file and atomic rename; the audit log rotates and each entry stays bounded.
- Hooks ignore failures and never block a commit.
- `icm init` and `icm connect` never overwrite existing files; foreign hooks are left untouched.

See [CLI Reference](cli-reference.md) and [Security and Privacy](security-privacy.md) for details.
