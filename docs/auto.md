# Automatic Memory and Cleanup

`icm` can capture lessons from explicit commit-message rules and clean stale artifacts automatically. One small JSON config file controls both jobs, with safe defaults and a disable switch.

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
    "patterns": ["*.pyc", "*.pyo", "*.bak", ".DS_Store"],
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
- `ICM_AUTO=0` (or `false`, `off`, `no`, `disabled`) disables it for one process.
- `ICM_AUTO_DISABLE=1` also disables it for one process.
- A disabled run exits `0` and changes nothing.

### Memory rules

- `sources` accepts `commit_message`. The command reads `.git/COMMIT_EDITMSG`, or `.git/MERGE_MSG` for `post-merge`.
- `patterns` is a list of Go regular expressions. The first capture group is the lesson text. The default matches `Lesson: <text>` in any case.
- Empty text is ignored. A lesson that already exists in `graphify-out/memory/LESSONS.md` is skipped, even with a different timestamp.
- `stage_map` maps keywords in the lesson text to stages; the longest matching key wins. `default_stage` applies when nothing matches.
- `max_lines` keeps two header lines plus the newest entries and is clamped between `3` and `100`.
- `refresh_graph: true` refreshes `graph.json` once after new lessons are saved, unless `ICM_SKIP_GRAPH=1`.
- Lesson text and stage are sanitized to stay on one line.

### Cleanup rules

- `patterns` are narrow file-name globs. Path separators and `..` are rejected.
- `__pycache__` directories are removed when cleanup is enabled.
- `min_age_minutes` skips newer files; `0` removes matches regardless of age.
- `exclude` lists relative paths or globs to skip.
- `remove_empty_dirs: true` removes empty directories, deepest first.

Always protected, even if config allows them:

- `.git` and everything inside it
- `icm/` (stage context and auto config)
- `graphify-out/memory/` (lessons and work memory)
- Files tracked by git, when `git` is available
- Source files, because cleanup matches only the narrow configured patterns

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
| `icm auto run [--trigger <name>] [--dry-run] [--json]` | Run memory capture and cleanup once. Triggers: `manual`, `post-commit`, `post-merge`, `pre-push`. `--dry-run` writes nothing; `--json` prints one object. Uses `graphify-out/auto.lock` to stop overlapping runs and writes atomically. Exits `0` on success (including disabled runs), `1` on runtime or config errors, `2` on usage errors. |
| `icm auto status [--json]` | Show effective state, config path, memory and cleanup settings, hook state per event, lesson count, and audit path. |
| `icm auto enable` / `icm auto disable` | Update only `enabled` in `icm/auto.json`. Create the file with defaults if missing. |

## Audit log

Each non-dry, enabled run appends one JSON line to `graphify-out/auto/audit.log`:

```json
{"time":"2026-12-17T10:30:00Z","trigger":"post-commit","saved":["Run tests before commit"],"removed":["/repo/src/a.bak"],"skipped":[{"text":"Keep code small","reason":"duplicate"}]}
```

The log records saved lessons, skipped duplicates, removed paths, and errors. It is a local file you can review or delete.

## Safety summary

- No network calls or external runtime. The only optional command is `git ls-files` to protect tracked files.
- A lock file stops concurrent runs.
- Lesson, audit, config, and hook writes are atomic.
- Hooks ignore failures and never block a commit.
- Existing files and foreign hooks are never overwritten.

See [CLI Reference](cli-reference.md) and [Security and Privacy](security-privacy.md) for details.
