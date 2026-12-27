# Troubleshooting

## `icm: command not found`

- Check that the binary is on PATH: `icm version`.
- `go install` writes to `$(go env GOPATH)/bin`, usually `~/go/bin`.
- After editing PATH, open a new terminal.
- On Windows, add the folder with `icm.exe` to PATH and reopen PowerShell.
- You can always run with an absolute path: `~/.local/bin/icm doctor`.

## Binary will not start on macOS

- Check the architecture with `uname -m`: use `icm-darwin-arm64` for `arm64`, `icm-darwin-amd64` for `x86_64`.
- Make it executable: `chmod +x icm`.
- Unsigned binaries may hit Gatekeeper. Allow the binary in System Settings, or build from source with `make build`.
- Remove the quarantine flag only if you trust the source: `xattr -d com.apple.quarantine /path/to/icm`.

## Windows SmartScreen warning

Release binaries are unsigned. Click "More info" and allow the binary if you trust the release, or build from source. Verify the SHA-256 hash against `SHA256SUMS`.

## `doctor` reports missing folders or rule files

Run `icm init` in the project root:

```bash
cd your-project
icm init --harness auto
icm doctor
```

Commands other than `init` walk up to find `icm/`. `init` uses the current folder, so run it from the repo root.

## `doctor` reports a stale or polluted graph or memory

Run `icm doctor` to see the issue and its fix. Common cases:

- **Graph is stale, polluted, or built for another folder:** run `icm doctor --fix` or `icm graph update .` to rebuild. Rebuilds skip ignored and generated files and refresh the report and HTML.
- **Graph outputs are missing or old:** run `icm graph update .`.
- **Lessons look like placeholders or are stale:** edit `graphify-out/memory/LESSONS.md` by hand, or save a real lesson with `icm remember "text" <stage>`. `--fix` never deletes or rewrites lessons.
- **All stage files still match starter templates:** write project facts into the relevant `icm/0*/CONTEXT.md` files. `--fix` never overwrites edited stage context.
- **Session shows a health warning:** run `icm doctor`, then `icm doctor --fix` for safe repairs.

Use `icm doctor --strict` in CI to fail when warnings remain. `icm doctor --json` gives machine-readable issue codes and fix hints.

## Commands write in the wrong folder

- All commands except `init` walk up to the nearest folder that contains `icm/`.
- If no `icm/` folder exists above the current folder, commands use the current folder.

## `clean` refuses a path

`clean` refuses `/`, the Windows volume root, your home directory, missing paths, non-directories, and symlinks to those paths. Run it inside a project repo:

```bash
cd your-project
icm clean
```

Check what `HOME` or `USERPROFILE` is set to in your shell.

## `icm clean` removed an empty folder I wanted

`clean` removes empty directories. Add a file such as `.gitkeep` to keep one.

## `detect` prints `unknown`

That is normal when no known agent hints exist. Options:

- Connect explicitly: `icm connect agents`, `icm connect claude`, or `icm connect vscode`.
- Set a supported environment variable if your tool uses one.
- Use `AGENTS.md`; every rule file contains the same core rules.

## Claude skill was not copied

During `icm init --harness claude`, the skill is copied only when `~/.claude` already exists. Run:

```bash
icm connect claude
```

On Windows the skill path is `%USERPROFILE%\.claude\skills\icm-guide\SKILL.md`. Check that `HOME`/`USERPROFILE` points to your user folder.

## `hook install` refuses to overwrite

The existing `.git/hooks/post-commit` has no managed block marker (`# >>> icm-agent-memory managed block >>>`). The tool protects foreign hooks.

- Add this line to your existing hook manually:
  ```sh
  (command -v icm >/dev/null 2>&1 && icm auto run --trigger post-commit >/dev/null 2>&1) || true
  ```
- Or remove the foreign hook if you do not need it, then run `icm hook install`.
- For a custom git dir: `ICM_GIT_DIR=/path/to/gitdir icm hook install`.

`hook install` also fails when the project root has no `.git` directory. Initialize git first.

## The post-commit hook does not run

- Confirm `.git/hooks/post-commit` exists and is executable.
- The hook runs on `git commit`, not `git add`.
- On Windows, Git for Windows runs hooks with its bundled shell. Make sure `icm` is on PATH for that shell.
- Check for another hook manager that rewrites hooks.

## Graph commands say the graph is not found

Build the graph first:

```bash
cd your-project
icm graph update .
icm graph status
```

`status`, `query`, `explain`, `path`, `affected`, `god-nodes`, `tree`, `benchmark`, `cluster-only`, and `label` read `graphify-out/graph.json` by default. Use `--graph PATH` for a graph stored elsewhere.

## Graph command returns exit code `4`

The command ran but found no match:

- `query`: no nodes matched. Try a shorter term or raise the budget.
- `explain` or `affected`: symbol not in the graph. Run `icm graph update .` after changing code, or check the exact name with `icm graph query`.
- `path`: no path connects the symbols. Try `--undirected` or check that both nodes exist.

## Automatic graph refresh does not run

`icm remember` and `icm guide` refresh only `graphify-out/graph.json`, and only when `ICM_SKIP_GRAPH` is not `1`. `icm auto run` refreshes `graph.json` once after new lessons are saved when `memory.refresh_graph` is true and `ICM_SKIP_GRAPH` is not `1`. Run `icm graph update .` directly to also get clustering, the report, and HTML.

Manual saves treat refresh failure as best-effort and still succeed. `icm auto run` records a refresh error in the result and audit entry and exits `1`; the lessons are already saved.

## Graph visualization looks empty or incomplete

- Confirm `graphify-out/graph.json` has nodes: `icm graph status`.
- Rebuild with `icm graph update .` (every update scans and writes).
- Large files over 2 MiB are skipped by default; use `icm graph update . --deep` to include files up to 16 MiB and extract more generic calls.
- Open `graphify-out/graph.html` directly; it embeds its own styles and scripts.
- For live updates, run `icm graph serve .` and open `http://127.0.0.1:8765`. Check the port or pass `--port`.
- For code only, use `icm graph extract . --code-only`.

## Graph output directory is wrong

Use `--out DIR` with `graph update`, `graph extract`, or `graph export`. Print commands accept `--graph PATH`.

## Lessons do not appear in `session` or `recall`

- Check the path: `<repo>/graphify-out/memory/LESSONS.md`.
- Run commands inside the repo or a subfolder.
- `session` shows only the last 30 lines. Use `icm recall` for the full file.
- The file is capped by `memory.max_lines` in `icm/auto.json` (default 100 lines total, including two header lines). Trimming keeps higher-score lessons first and breaks ties toward newer lessons. Pin critical lessons with `icm remember --pin`.
- If you saved from a subfolder before `icm init`, files may be in that subfolder. Move them to the repo root and run `icm init`.

## Permission denied errors

- The repo folder is not writable by your user.
- A file is read-only or locked by another program.
- On Windows, check that no other tool has the file open.
- Run `icm doctor` after fixing permissions.

## Tests or build fail locally

- Check Go version: `go version` must show 1.26 or newer. Go 1.26+ is also required on macOS 26, where older toolchains fail with `missing LC_UUID load command`.
- Run `go mod tidy` and `go test ./...` from the repo root.
- If integration tests cannot build the binary, make sure `go` is on PATH.
- See [Testing](../TESTING.md) and [Contributing](contributing.md).

## Line ending or merge issues in `LESSONS.md`

Lessons are line-based. Resolve conflicts like any Markdown merge conflict and keep the header lines.

## Still stuck?

Run these and include the output in an issue (remove sensitive paths or content):

```bash
icm version
icm status
icm doctor
icm graph status
uname -a
```
