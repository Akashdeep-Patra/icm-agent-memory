# Troubleshooting

## `icm: command not found`

- Confirm the binary is on PATH: `icm version`.
- `go install` puts binaries in `$(go env GOPATH)/bin`, usually `~/go/bin`.
- After editing PATH, open a new terminal.
- On Windows, make sure the folder containing `icm.exe` is in your user or system PATH, then reopen PowerShell.
- You can always run the binary with an absolute path, for example `~/.local/bin/icm doctor`.

## Binary will not start on macOS

- Check the architecture: `uname -m`. Use `icm-darwin-arm64` for `arm64`, `icm-darwin-amd64` for `x86_64`.
- Make it executable: `chmod +x icm`.
- Unsigned binaries may hit Gatekeeper. Allow the binary in System Settings or build from source with `make build`.
- Remove the quarantine flag only if you trust the source: `xattr -d com.apple.quarantine /path/to/icm`.

## Windows SmartScreen warning

Release binaries are unsigned. Click "More info" and allow it if you trust the release, or build with `make build` from source. Verify the SHA-256 hash against `SHA256SUMS`.

## `doctor` reports missing ICM folders or rule files

Run `icm init` in the project root:

```bash
cd your-project
icm init --harness auto
icm doctor
```

If the repo already has an `icm/` folder but you are in a subfolder, commands find the root by walking up. `init` itself uses the current folder, so run it from the repo root.

## Commands clean or write in the wrong folder

- All commands except `init` walk up to the nearest folder containing `icm/`. Run `icm init` at the repo root first.
- If no `icm/` folder exists anywhere above the current folder, commands use the current folder.

## `clean` refuses a path

`clean` refuses `/`, the Windows volume root, your home directory, missing paths, non-directories, and symlinks to those paths.

Run it inside a project repo:

```bash
cd your-project
icm clean
```

Check what `HOME` or `USERPROFILE` is set to in your shell.

## `icm clean` removed an empty folder I wanted

`clean` removes empty directories. Add a file such as `.gitkeep` to keep the folder.

## `detect` prints `unknown`

That is normal when no known agent hints exist. Options:

- Connect explicitly: `icm connect agents` or `icm connect claude`.
- Set a supported environment variable if your tool uses one.
- Use `AGENTS.md`; all rule files contain the same core rules.

## Claude skill was not copied

During `icm init --harness claude`, the skill is only copied when `~/.claude` already exists. Run:

```bash
icm connect claude
```

On Windows, the skill path is `%USERPROFILE%\.claude\skills\icm-guide\SKILL.md`. Check that `HOME`/`USERPROFILE` points to your user folder.

## `hook install` refuses to overwrite

The existing `.git/hooks/post-commit` has no managed block marker (`# >>> icm-agent-memory managed block >>>`). The tool protects foreign hooks.

Options:

- Add this line to your existing hook manually:
  ```sh
  (command -v icm >/dev/null 2>&1 && icm auto run --trigger post-commit >/dev/null 2>&1) || true
  ```
- Inspect and remove the foreign hook if you do not need it, then run `icm hook install`.
- Use a custom git dir with `ICM_GIT_DIR=/path/to/gitdir icm hook install`.

`hook install` also fails if the project root has no `.git` directory. Initialize git first.

## The post-commit hook does not run

- Confirm `.git/hooks/post-commit` exists and is executable.
- The hook runs on `git commit`, not on `git add`.
- On Windows, Git for Windows runs hooks with its bundled shell. Make sure `icm` is on PATH for that shell.
- Check for a foreign hook manager that rewrites hooks.

## Graph commands say the graph is not found

Build the graph first:

```bash
cd your-project
icm graph update .
icm graph status
```

`graph status`, `query`, `explain`, `path`, `affected`, `god-nodes`, `tree`, `benchmark`, `cluster-only`, and `label` read `graphify-out/graph.json` by default. Use `--graph PATH` for a graph stored elsewhere.

## Graph query or path returns exit code `4`

Exit code `4` means the command ran correctly but found no match:

- `query`: no nodes matched the terms. Try a shorter term or raise the budget.
- `explain` or `affected`: the symbol is not in the graph. Run `icm graph update .` after changing code, or check the exact name with `icm graph query`.
- `path`: no path connects the two symbols. Try `--undirected` or check that both nodes exist.

## Automatic graph refresh does not run

`icm remember` refreshes only `graphify-out/graph.json` and only when `ICM_SKIP_GRAPH` is not `1`. Run `icm graph update .` directly to also get clustering, the report, and HTML visualization. Refresh failures never block lesson saving.

## Graph visualization looks empty or incomplete

- Confirm `graphify-out/graph.json` has nodes: `icm graph status`.
- Rebuild with `icm graph update . --force`.
- Open `graphify-out/graph.html` directly in a browser. It needs no server; it embeds its own styles and scripts.
- For live updates while editing, run `icm graph serve .` and open `http://127.0.0.1:8765`. Check that the port is free or pass `--port`.
- For code-only extraction, skip docs with `icm graph extract . --code-only`.

## Graph output directory is wrong

Use `--out DIR` with `graph update`, `graph extract`, or `graph export` to choose a different output location. Print commands accept `--graph PATH`.

## Lessons do not appear in `session` or `recall`

- Check the path: `<repo>/graphify-out/memory/LESSONS.md`.
- Run commands inside the repo or a subfolder of it.
- `session` shows only the last 30 lines. Use `icm recall` for the full file.
- The file is capped at 100 lines; very old lessons are dropped.
- If you saved from a subfolder before running `icm init`, the files may be in that subfolder. Move them to the repo root and run `icm init`.

## Permission denied errors

- The repo folder is not writable by your user.
- A file is read-only or locked by another program.
- On Windows, check that the file is not open in another tool.
- Run `icm doctor` after fixing permissions.

## Tests or build fail locally

- Check Go version: `go version` must be 1.26 or newer. Go 1.26 or newer is also required on macOS 26, where older Go toolchains fail with `missing LC_UUID load command`.
- Run `go mod tidy` and `go test ./...` from the repo root.
- If integration tests fail to build the binary, make sure `go` is on PATH.
- See [Testing](../TESTING.md) for test commands and [Contributing](contributing.md).

## Line ending or merge issues in `LESSONS.md`

Lessons are line-based. Conflicts can happen when two branches edit the same lesson file. Resolve them like any other Markdown merge conflict and keep the header lines.

## Still stuck?

Run these and include the output in an issue (remove any sensitive paths or content):

```bash
icm version
icm status
icm doctor
icm graph status
uname -a
```
