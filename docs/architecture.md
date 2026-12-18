# Architecture

## Tech stack

| Layer | Technology | Notes |
|-------|------------|-------|
| Core CLI | Go 1.26 | Static binaries, production uses only the standard library |
| Embedded files | Go `embed` | Rule files, guides, license, stage templates |
| Graph engine | Go standard library | Extraction, clustering, queries, reports, HTML visualization, exports |
| Tests | Go `testing`, `testify`, `afero` | Test-only dependencies; not linked into the binary |
| CI | GitHub Actions | Test matrix, race detector, coverage, cross-compile |
| Release | GitHub Actions + `gh` | One-click version bumps, tag pushes, GitHub Releases |
| Docs | Markdown | `README.md`, `docs/`, top-level rule docs |

### Runtime dependencies

The `icm` binary imports only the Go standard library:

- `embed` for bundled templates and rule files
- `os`, `io`, `io/fs`, `path/filepath` for filesystem work
- `os/exec` for parent-process detection and explicit `graph clone`
- `go/parser`, `go/ast`, `go/token` for Go source extraction
- `encoding/json` for graph data and exports
- `runtime`, `runtime/debug`, `runtime.GOOS` handling for OS and version info
- `time` for lesson timestamps, graph timings, and watch intervals

There are no third-party runtime packages, no CGO, and no shared libraries.

### Test dependencies

- `github.com/stretchr/testify` for assertions
- `github.com/spf13/afero` for an in-memory filesystem in unit tests

See [Testing](../TESTING.md) for the test layers.

## Components

```text
cmd/icm/
├── main.go           Command dispatch, help text, version resolution, project root walking
├── app.go            OS dependency container: filesystem, env, commands, clock, process info
├── harness.go        Harness detection, init, connect, session, status, rule file handling
├── memory.go         Lessons file read/write, remember, recall, guide, graph refresh hook
├── cleanup.go        Safe artifact removal, options, guardrails
├── auto.go           Auto config, `icm auto`, lesson extraction, lock, audit log
├── hooks.go          Managed git hook blocks and doctor checks
├── graph_types.go    Graph schema, paths, load/save/normalize, stats
├── graph_extract.go  Local extraction, clustering orchestration, default graph outputs
├── graph_cluster.go  Deterministic label-propagation communities and labels
├── graph_export.go   Report, HTML, callflow, SVG, GraphML, Cypher, wiki, Obsidian exports
├── graph_query.go    Query, explain, path, affected, god-nodes, tree, benchmark, merge/global
├── graph_cmd.go      `icm graph` dispatch, flags, watch, export, cluster-only, provider, clone
└── *_test.go         Unit, adapter, integration, and fuzz tests

embed.go              Embeds AGENTS.md, CLAUDE.md, GEMINI.md, HARNESSES.md, SKILL.md,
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
icm remember ────────────┤──► LESSONS.md (+ best-effort built-in graph refresh)
icm guide ───────────────┤──► LESSONS.md + cleanup
icm auto run ────────────┤──► commit `Lesson:` rules ──► LESSONS.md
                         │    cleanup rules ──► removed paths
                         │    audit log ──► graphify-out/auto/audit.log
icm clean ───────────────┘──► removes only generated artifacts

icm graph update . ──────► scan code/docs/notes/lessons
                         │
                         ├──► graphify-out/graph.json
                         ├──► graphify-out/GRAPH_REPORT.md
                         ├──► graphify-out/graph.html
                         └──► export formats on request
```

### OS abstraction

`app` in `cmd/icm/app.go` holds every OS call:

- `fs` - production `osFS`, tests `aferoFS` over an in-memory filesystem
- `getenv`, `lookPath`, `homeDir`, `getwd`, `getppid`, `goos`
- `runCmd`, `runOutput` for explicit git clone and process inspection
- `now`, `stdout`, `stderr`

Commands are methods on `*app`. `run()` creates the production app. Tests create a fake app with deterministic time, env, commands, and filesystem.

### Project root resolution

`init` uses the current directory. All other commands call `resolveRoot`, which walks up from the current directory until it finds a folder named `icm/`. If none exists, the current directory is used. This lets commands run from nested subfolders.

### Graph engine

The graph engine is part of the `icm` binary and writes JSON with a stable schema:

- Nodes have an ID, label, kind, source file, line, community, and metadata.
- Edges have a source, target, relation, confidence label, and optional rationale.
- Communities have an ID, label, and member count.
- Stats record file, node, edge, and community counts.

Extraction is deterministic: Go files use the standard AST, other languages use line and pattern extraction, Markdown uses headings and links, and lessons become memory nodes. Clustering uses deterministic label propagation with stable tie-breaking. All outputs derive from the same graph data, so reports, HTML visualization, and exports stay consistent.

`icm graph serve` runs a local HTTP server bound to `127.0.0.1`. It serves an embedded dashboard (HTML, CSS, and JavaScript) at `/`, graph JSON at `/api/graph` with ETag and `304` support, and a health check at `/api/health`. A watcher rebuilds the graph when source files change. The dashboard uses only browser APIs and has no external assets.

### Guardrails in code

- `writeIfMissing` checks for an existing file before creating it.
- `writeFileAtomic` writes a temporary file and renames it into place for lessons, audit, config, and hooks.
- `isSafeBase` rejects filesystem roots, home directories, missing paths, and non-directories. It resolves symlinks when the filesystem supports them.
- `cleanRootWithOptions` protects `.git`, `icm`, and `graphify-out/memory`, skips excluded and tracked files, honors minimum age, and never follows a path outside the root.
- `managedHookContent` updates only the marked block and rejects foreign hooks.
- `auto run` uses `graphify-out/auto.lock` to stop overlapping runs.
- `saveLesson` rejects empty text and sanitizes newlines in text and stage.
- Graph refresh after `saveLesson` and `auto run` is best-effort and skipped when `ICM_SKIP_GRAPH=1`.

## Embedded assets

`embed.go` (package `icmassets`) embeds:

- `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `HARNESSES.md`, `SKILL.md`, `LICENSE`
- `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`
- `.cursor/rules/icm-agent-memory.mdc`

If you change a template or rule file, the next binary build includes the change. Tests check that every required asset exists and contains no internal brand markers.

## CI and release

- `.github/workflows/ci.yml`: tests on Ubuntu, macOS, and Windows; separate Ubuntu race job; cross-compiles six binaries after tests pass.
- `.github/workflows/release.yml`: runs on `v*` tags and manual dispatch. Manual dispatch supports patch/minor/major bumps, an explicit version, and a dry-run mode. It tests, builds all six binaries with the version stamped, verifies `SHA256SUMS`, creates the tag, publishes a GitHub Release, and updates the Homebrew tap and Scoop bucket when the `PACKAGE_REPO_TOKEN` secret is set.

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
├── Makefile                   Build, test, graph, release, clean targets
├── embed.go                   Embedded asset list
├── go.mod, go.sum             Go module
├── cmd/icm/                   Go CLI, graph engine source, and tests
├── packaging/                 Package manager notes and output
├── tools/packagegen/          Generates Homebrew, Scoop, and winget manifests
├── docs/                      Full documentation
├── docs/assets/               Screenshots and visual assets
├── .cursor/rules/             Cursor rule
├── .github/workflows/         CI and release workflows
├── icm/                       Stage templates
└── graphify-out/              Local generated graph output (gitignored)
```

## Extension points

- **New language extractor**: add an extractor in `cmd/icm/graph_extract.go`, register file extensions, and add tests.
- **New export format**: add a renderer in `cmd/icm/graph_export.go`, wire it into `cmdGraphExport`, and document it.
- **New query command**: add parsing and output in `cmd/icm/graph_query.go`, dispatch in `graph_cmd.go`, and tests.
- **New cleanup pattern**: add to `stalePatterns` in `cmd/icm/cleanup.go` and add tests.
- **New harness**: add env hints in `detectFromEnv`, connect behavior in `connectHarness`, rule mapping in `ruleFileFor`, and docs in `docs/agents/`.
- **New command**: add usage text, dispatch in `(*app).run`, implementation, unit tests, integration tests, and CLI reference docs.
- **New embedded asset**: add the path to `embed.go` and update `icm init`/`connect` if it should be copied.

## Design decisions

1. **Plain files over a database.** Readable, diffable, portable, and easy to share through git.
2. **One static binary.** Includes the graph engine and needs no external runtime, working on Windows too.
3. **Small injectable app struct.** Keeps production code stdlib-only while making OS behavior fully testable.
4. **No clobber.** Existing project files are user-owned.
5. **Narrow cleanup.** Refuses dangerous paths and removes only known artifact patterns and empty directories.
6. **Local-first graph engine.** Deterministic extraction and clustering with no network, model, or API key.
7. **Honest limits.** Per-repo memory, no network, no hosted service, no encryption.
