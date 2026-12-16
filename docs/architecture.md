# Architecture

## Tech stack

| Layer | Technology | Notes |
|-------|------------|-------|
| Core CLI | Go 1.22 | Static binaries, production uses only the standard library |
| Embedded files | Go `embed` | Rule files, guides, license, stage templates |
| Tests | Go `testing`, `testify`, `afero` | Test-only dependencies; not linked into the binary |
| Legacy workflow | Bash + Python 3 | `install.sh`, `icm-memory.sh`, `graphify/*.py` |
| Optional graph | Graphify (`graphifyy`) | Called only when the `graphify` command is on PATH |
| CI | GitHub Actions | Test matrix, race detector, coverage, cross-compile |
| Release | GitHub Actions + `gh` | Release cut branches, tags, GitHub Releases |
| Docs | Markdown | `README.md`, `docs/`, top-level rule docs |

### Runtime dependencies

The `icm` binary imports only the Go standard library:

- `embed` for bundled templates and rule files
- `os`, `io`, `io/fs`, `path/filepath` for filesystem work
- `os/exec` for optional Graphify refresh and process-name detection
- `runtime`, `runtime/debug`, `runtime.GOOS` handling for OS and version info
- `time` for lesson timestamps

There are no third-party runtime packages, no CGO, and no shared libraries.

### Test dependencies

- `github.com/stretchr/testify` for assertions
- `github.com/spf13/afero` for an in-memory filesystem in unit tests

See [Testing](../TESTING.md) for the test layers.

## Components

```text
cmd/icm/
├── main.go       Command dispatch, help text, version resolution, project root walking
├── app.go        OS dependency container: filesystem, env, commands, clock, process info
├── harness.go    Harness detection, init, connect, session, status, rule file handling
├── memory.go     Lessons file read/write, remember, recall, guide, Graphify refresh
├── cleanup.go    Safe artifact removal and guardrails
├── hooks.go      Git post-commit hook management and doctor checks
└── *_test.go     Unit, adapter, integration, and fuzz tests

embed.go          Embeds AGENTS.md, CLAUDE.md, GEMINI.md, HARNESSES.md, SKILL.md,
                  LICENSE, icm/*/CONTEXT.md, and .cursor/rules
```

## Data flow

```text
                embedded assets (embed.FS)
                         │
icm init ────────────────┼──► icm/*/CONTEXT.md
                         │    AGENTS.md, CLAUDE.md, GEMINI.md
                         │    SKILL.md, HARNESSES.md, Cursor rule
                         │    graphify-out/memory/LESSONS.md
                         ▼
              project files (source of truth)
                         │
icm session / recall ◄───┤
icm remember ────────────┤──► LESSONS.md (+ optional graphify update)
icm guide ───────────────┤──► LESSONS.md + cleanup
icm clean ───────────────┘──► removes only generated artifacts
```

### OS abstraction

`app` in `cmd/icm/app.go` holds every OS call:

- `fs` - production `osFS`, tests `aferoFS` over an in-memory filesystem
- `getenv`, `lookPath`, `homeDir`, `getwd`, `getppid`, `goos`
- `runCmd`, `runOutput` for Graphify and process inspection
- `now`, `stdout`, `stderr`

Commands are methods on `*app`. `run()` creates the production app. Tests create a fake app with deterministic time, env, commands, and filesystem.

### Project root resolution

`init` uses the current directory. All other commands call `resolveRoot`, which walks up from the current directory until it finds a folder named `icm/`. If none exists, the current directory is used. This lets commands run from nested subfolders.

### Guardrails in code

- `writeIfMissing` checks for an existing file before creating it.
- `isSafeBase` rejects filesystem roots, home directories, missing paths, and non-directories. It resolves symlinks when the filesystem supports them.
- `cleanRoot` skips `.git` directories during the walk and never follows a path outside the root.
- `cmdHook` checks for the managed marker before overwriting a hook, and only removes managed hooks.
- `saveLesson` rejects empty text and sanitizes newlines in text and stage.

## Embedded assets

`embed.go` (package `icmassets`) embeds:

- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `HARNESSES.md`, `SKILL.md`, `LICENSE`
- `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`
- `.cursor/rules/icm-agent-memory.mdc`

If you change a template or rule file, the next binary build includes the change. Tests check that every required asset exists and contains no internal brand markers.

## Legacy implementation

The repo still contains the original shell and Python workflow:

- `install.sh` sets up folders and starts the background loop.
- `icm-memory.sh` wraps commands and detects harnesses.
- `icm-guide.sh` runs the guided workflow.
- `graphify/*.py` handles lesson saving, cleanup, Graphify detection, ingestion, and watching.

The Go binary and the scripts share the same file formats: `icm/*/CONTEXT.md` and `graphify-out/memory/LESSONS.md`.

## CI and release

- `.github/workflows/ci.yml`: tests on Ubuntu, macOS, and Windows; separate Ubuntu race job; cross-compiles six binaries after tests pass.
- `.github/workflows/release.yml`: runs on `release/v*` branches, `v*` tags, and manual dispatch. It tests, builds all six binaries with the version stamped, creates the tag, and publishes a GitHub Release with `SHA256SUMS`.

See [Releasing](../RELEASING.md).

## Repository layout

```text
icm-agent-memory/
├── README.md                  Project overview
├── AGENTS.md                  Universal agent rules
├── CLAUDE.md                  Claude Code rule file
├── GEMINI.md                  Gemini CLI rule file
├── HARNESSES.md               Per-harness guide
├── SKILL.md                   Skill definition
├── RELEASING.md               Release process
├── TESTING.md                 Test process
├── Makefile                   Build, test, release, clean targets
├── embed.go                   Embedded asset list
├── go.mod, go.sum             Go module
├── cmd/icm/                   Go CLI source and tests
├── docs/                      Full documentation
├── .cursor/rules/             Cursor rule
├── .github/workflows/         CI and release workflows
├── graphify/                  Legacy Python helpers
├── icm/                       Stage templates
├── git-hooks/                 Hook template
├── install.sh                 Legacy setup script
├── icm-memory.sh              Legacy wrapper
├── icm-guide.sh               Legacy guide script
└── workflow.sh                Demo script
```

## Extension points

- **New cleanup pattern**: add to `stalePatterns` in `cmd/icm/cleanup.go` and add tests.
- **New harness**: add env hints in `detectFromEnv`, connect behavior in `connectHarness`, rule mapping in `ruleFileFor`, and docs in `docs/agents/`.
- **New command**: add usage text, dispatch in `(*app).run`, implementation, unit tests, integration tests, and CLI reference docs.
- **New embedded asset**: add the path to `embed.go` and update `icm init`/`connect` if it should be copied.
- **New OS**: the code uses `filepath`, `runtime.GOOS`, and injectable OS fields. Add build/CI coverage and OS docs.

## Design decisions

1. **Plain files over a database.** Readable, diffable, portable, and easy to share through git.
2. **One static binary.** Removes Python and shell dependencies and works on Windows.
3. **Small injectable app struct.** Keeps production code stdlib-only while making OS behavior fully testable.
4. **No clobber.** Existing project files are user-owned.
5. **Narrow cleanup.** Refuses dangerous paths and removes only known artifact patterns and empty directories.
6. **Optional Graphify.** Works fully without it; uses it when present for a code graph refresh.
7. **Honest limits.** Per-repo memory, no network, no hosted service, no encryption.
