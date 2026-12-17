# Security and Privacy

## Local-first by design

`icm-agent-memory` stores memory and graph data as plain files in your repository. It has:

- No server, account, or cloud storage
- No telemetry or analytics
- No API keys or tokens
- No database
- No external graph service

The graph engine is built into the `icm` binary. Extraction, clustering, visualization, and exports run locally. Core commands make no network requests. `icm graph clone` runs `git` only when you explicitly ask it to clone a repository.

## What data is written

Inside the project:

- `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`
- `icm/auto.json` (automatic mode config)
- `graphify-out/memory/LESSONS.md`
- `graphify-out/memory/RESULTS.md` and `REFLECTIONS.md` when you use graph work memory
- `graphify-out/auto/audit.log` (JSON lines of automatic saved and removed items)
- `graphify-out/auto.lock` while an automatic run is active
- `graphify-out/graph.json`, `GRAPH_REPORT.md`, `graph.html`
- Optional graph exports under `graphify-out/`
- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`
- `.cursor/rules/icm-agent-memory.mdc`

Outside the project, only when you request it:

- `~/.claude/skills/icm-guide/SKILL.md` via `icm connect claude`
- `<repo>/.git/hooks/post-commit`, `post-merge`, and `pre-push` via `hook install`, or via `icm init` when `.git` exists

The tool never edits `~/.bashrc`, `~/.zshrc`, PowerShell profiles, or global agent config.

## Lessons and graph data can contain sensitive data

`LESSONS.md` and `graph.json` are plain text. Lessons can hold file paths, internal names, error messages, or secrets that an agent decides to save. Graph nodes and edges include source file paths, symbol names, code excerpts, documentation links, and rationale notes. The tool does not redact content.

- Do not save tokens, passwords, private keys, or customer data.
- Review `graphify-out/memory/LESSONS.md` before committing it.
- Treat generated graph files as a local artifact. Keep `graphify-out/` gitignored unless you intentionally share specific memory files.
- If you share memory through git, treat it like source code with the same access control.
- To remove a lesson, edit the file directly and commit or discard the change.

There is no encryption and no access control. File permissions and git repository permissions protect the data.

## Filesystem guardrails

### Cleanup

`clean` removes only:

- `__pycache__/` directories
- `*.pyc`, `*.pyo`, `*.bak`
- `.DS_Store`
- Empty directories (deepest first)

Protections:

- Refuses `/` and the Windows volume root.
- Refuses the home directory (`HOME` or `USERPROFILE`).
- Resolves symlinks before safety checks.
- Skips `.git` during traversal.
- Protects `icm` and `graphify-out/memory` from removal.
- Skips files tracked by git when `git` is available.
- Refuses missing paths and non-directories.
- Automatic cleanup also honors configured patterns, a minimum file age, and exclusions.

Caveat: empty directories are removed. If a project needs to keep an empty directory, add a file such as `.gitkeep` inside it.

### No overwrite

- `icm init` and `connect` never overwrite existing rule files, stage files, `icm/auto.json`, or `LESSONS.md`.
- `hook install` updates only its marked block and refuses an existing foreign hook.
- `icm init` reports a foreign hook and leaves it untouched.

### Hooks

The managed hook is a small shell script that runs automatic memory and cleanup and ignores errors. Review it before installing:

```sh
#!/bin/sh
# >>> icm-agent-memory managed block >>>
# icm-agent-memory post-commit cleanup
(command -v icm >/dev/null 2>&1 && icm auto run --trigger post-commit >/dev/null 2>&1) || true
# <<< icm-agent-memory managed block <<<
```

`icm hook uninstall` removes only the managed block. A foreign hook is preserved. Automatic mode can be disabled with `enabled: false` in `icm/auto.json` or with `ICM_AUTO=0` / `ICM_AUTO_DISABLE=1`; a disabled run changes nothing and exits `0`.

### Automatic mode data

The audit log records saved lesson text and removed file paths. It stays inside `graphify-out/` and follows the same handling as other local artifacts. Automatic lesson capture only picks up lines that match explicit configured rules, such as `Lesson:` commit trailers.

## Harness detection and privacy

`detect` reads:

- Environment variables set by agent tools
- Parent process names from `ps` on macOS/Linux or `tasklist` on Windows

It does not inspect process arguments, files, browser data, or network connections. Detection stays on your machine.

## Downloaded binaries

Release binaries are statically compiled and attached to GitHub Releases with a `SHA256SUMS` file. They are not code-signed.

Before running a downloaded binary:

1. Compare its SHA-256 hash with `SHA256SUMS`.
2. Download only from the official GitHub Releases page.
3. If you need full trust, build from source with `make build` and review the code.

## Environment variables

- `ICM_SKIP_GRAPH=1` disables the automatic graph refresh after saving a lesson.
- `ICM_AUTO=0` (or `false`, `off`, `no`, `disabled`) disables automatic mode for one process.
- `ICM_AUTO_DISABLE=1` disables automatic mode for one process.
- `ICM_GIT_DIR` overrides the `.git` folder path for hooks and graph clone (mainly for tests and unusual layouts).
- Harness-detection variables are listed in [Agent Overview](agents/README.md).

## Reporting issues

If you find a security issue, open a private report through GitHub if available, or open an issue with enough detail to reproduce it without including secrets or personal data.
