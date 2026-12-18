# Automatic Memory and Cleanup

`icm` can capture lessons from explicit commit-message rules and clean stale artifacts automatically. The feature is driven by one small JSON config file with safe defaults and can be disabled at any time.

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

The managed hooks call:

```sh
icm auto run --trigger post-commit
```

The hook ignores errors so a commit is never blocked.

## Config file

Path:

```text
icm/auto.json
```

If the file is missing, built-in defaults apply. A partial file overrides only the fields it contains. `icm init` creates the file with defaults only when it is missing.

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

- `sources` accepts `commit_message`. The command reads `.git/COMMIT_EDITMSG`, or `.git/MERGE_MSG` for a `post-merge` trigger.
- `patterns` is a list of Go regular expressions. The first capture group is the lesson text. The default matches `Lesson: <text>` lines in any case.
- Empty text is ignored. A lesson that already exists in `graphify-out/memory/LESSONS.md` is skipped as a duplicate, even if its timestamp differs.
- `stage_map` maps keywords in the lesson text to ICM stages. The longest matching key wins. `default_stage` is used when no key matches.
- `max_lines` keeps the two header lines plus the newest entries. The value is clamped between `3` and `100`.
- `refresh_graph: true` refreshes `graphify-out/graph.json` once after new lessons are saved, unless `ICM_SKIP_GRAPH=1`.
- Lesson text and stage are sanitized so a lesson always stays on one line.

### Cleanup rules

- `patterns` are narrow file-name globs. Path separators and `..` are rejected.
- `__pycache__` directories are removed when cleanup is enabled.
- `min_age_minutes` skips files and directories newer than the limit. `0` removes matching items regardless of age.
- `exclude` lists relative paths or globs to skip.
- `remove_empty_dirs: true` removes empty directories, deepest first.

Always protected, even if config allows them:

- `.git` and everything inside it
- `icm` (stage context and the auto config)
- `graphify-out/memory` (lessons and work memory)
- Files tracked by git, when the `git` command is available
- Source files, because cleanup only matches the narrow configured patterns

Cleanup also refuses `/`, the Windows volume root, the home directory, missing paths, non-directories, and symlinks that resolve to those paths.

### Hooks

`icm hook install` installs managed hooks for the events enabled under `hooks`. `icm init` installs them too when the folder has a `.git` directory and automatic mode is enabled.

Each hook has one marked block:

```sh
#!/bin/sh
# >>> icm-agent-memory managed block >>>
# icm-agent-memory post-commit cleanup
(command -v icm >/dev/null 2>&1 && icm auto run --trigger post-commit >/dev/null 2>&1) || true
# <<< icm-agent-memory managed block <<<
```

- Install updates only the marked block and keeps any lines outside it.
- Install refuses an existing hook that has no managed marker.
- Uninstall removes only the managed block and keeps foreign lines.
- During `icm init`, a foreign hook is reported and left untouched; init still succeeds.

## Commands

### `icm auto run [--trigger <name>] [--dry-run] [--json]`

Run memory capture and cleanup once. Triggers: `manual` (default), `post-commit`, `post-merge`, `pre-push`.

- `--dry-run` predicts saved lessons and removals without writing files, the audit log, or the lock.
- `--json` prints one JSON object.
- A non-dry run uses `graphify-out/auto.lock` to stop two runs from overlapping.
- Writes are atomic: data goes to a temporary file and is renamed into place.
- Exit `0` on success (including disabled runs), `1` on runtime or config errors, and `2` on usage errors.

### `icm auto status [--json]`

Show effective state, config path, memory and cleanup settings, hook state for each event, lesson count, and audit log path.

### `icm auto enable` and `icm auto disable`

Update `enabled` in `icm/auto.json`. Other fields are preserved. The file is created with defaults if missing.

## Audit log

Each non-dry, enabled run appends one JSON line to `graphify-out/auto/audit.log`:

```json
{"time":"2026-12-17T10:30:00Z","trigger":"post-commit","saved":["Run tests before commit"],"removed":["/repo/src/a.bak"],"skipped":[{"text":"Keep code small","reason":"duplicate"}]}
```

The log records saved lesson text, skipped duplicates, removed paths, and any errors. Review or delete it like any other local file.

## Safety summary

- No network calls and no external runtime are needed. The only optional external command is `git ls-files` to protect tracked files.
- A lock file stops concurrent runs.
- Lesson, audit, config, and hook writes are atomic.
- Automatic cleanup never blocks a commit because the hook ignores failures.
- Existing files and foreign hooks are never overwritten.

See [CLI Reference](cli-reference.md) and [Security and Privacy](security-privacy.md) for full details.
