# Architecture

## Tech stack

| Layer | Technology | Notes |
|-------|------------|-------|
| Core CLI | Go 1.26 | Static binaries; production uses only the standard library |
| Embedded files | Go `embed` | Rule files, guides, license, stage templates |
| Graph engine | Go standard library | Extraction, clustering, queries, reports, HTML, exports |
| Tests | Go `testing`, `testify`, `afero` | Test-only dependencies; not linked into the binary |
| CI | GitHub Actions | Test matrix, race detector, coverage, cross-compile |
| Release | GitHub Actions + `gh` | One-click version bumps, tag pushes, GitHub Releases |
| Docs | Markdown | `README.md`, `docs/`, top-level rule docs |

### Runtime dependencies

The binary imports only the Go standard library: `embed` for templates, `os`/`io`/`path/filepath` for filesystem work, `os/exec` for parent-process detection and explicit `graph clone`, `go/parser`/`go/ast`/`go/token` for Go extraction, `encoding/json` for graph data, and `time` for timestamps and intervals. No third-party runtime packages, CGO, or shared libraries.

Test dependencies are `github.com/stretchr/testify` for assertions and `github.com/spf13/afero` for in-memory filesystems. See [Testing](../TESTING.md).

## Components

```text
cmd/icm/
├── main.go           Dispatch, help text, version resolution, project root walking
├── app.go            OS dependency container: fs, env, commands, clock, process info
├── harness.go        Harness detection, init, connect, session, status, rule files
├── memory.go         Lessons read/write, remember, recall, guide, graph refresh hook
├── cleanup.go        Safe artifact removal, options, guardrails
├── auto.go           Auto config, `icm auto`, lesson extraction, lock, audit log
├── hooks.go          Managed git hook blocks and doctor checks
├── graph_types.go    Graph schema, paths, load/save/normalize, stats
├── graph_extract.go  Local extraction, clustering orchestration, default outputs
├── graph_cluster.go  Deterministic label-propagation communities and labels
├── graph_export.go   Report, HTML, callflow, SVG, GraphML, Cypher, wiki, Obsidian, JSON
├── graph_query.go    Query, explain, path, affected, god-nodes, tree, benchmark, merge
├── graph_cmd.go      `icm graph` dispatch, flags, watch, export, cluster-only, clone
└── *_test.go         Unit, adapter, integration, and fuzz tests

agents.json            Shared adapter registry: rules, evidence, MCP config shape, tools, min CLI version
embed.go              Embeds agents.json, AGENTS.md, CLAUDE.md, GEMINI.md, HARNESSES.md, ICM_RULES.md, SKILL.md,
                      LICENSE, icm/*/CONTEXT.md, and .cursor/rules
```

## Data flow

```text
icm init ──► stage folders, rule files, LESSONS.md, auto.json (never overwrites)

icm session / recall ◄── LESSONS.md
icm remember ──────────► LESSONS.md + best-effort graph.json refresh
icm guide ─────────────► LESSONS.md + cleanup
icm auto run ──────────► lesson rules ──► LESSONS.md (+ graph.json if new)
                         cleanup rules ──► removed paths
                         audit log ──────► graphify-out/auto/audit.log
icm clean ─────────────► uses configured cleanup patterns (defaults fallback)

icm graph update . ────► scan code/docs/notes/lessons
                         ├──► graphify-out/graph.json
                         ├──► graphify-out/GRAPH_REPORT.md
                         ├──► graphify-out/graph.html
                         └──► exports on request
```

### OS abstraction

`app` in `cmd/icm/app.go` holds every OS call: `fs` (production `osFS`, tests `aferoFS`), `getenv`, `lookPath`, `homeDir`, `getwd`, `getppid`, `goos`, `runCmd`, `runOutput`, `now`, `stdout`, and `stderr`. Commands are methods on `*app`; `run()` creates the production app and tests create a fake app with deterministic time, env, commands, and filesystem.

### Project root resolution

`init` checks the current directory and its parents for ICM stage files or `ICM_RULES.md`. If it finds an initialized root, it reports that root and exits without creating files, so a nested folder never becomes a second ICM repo. With `--force`, or when no initialized root exists, `init` uses the current directory. All other commands call `resolveRoot`, which walks up until it finds a folder named `icm/`, or uses the current directory. This lets commands run from nested subfolders. `guide` requires an initialized root.

### Graph engine

The engine writes JSON with a stable schema: nodes (ID, label, kind, file, line, community, metadata), edges (source, target, relation, confidence, rationale), communities (ID, label, member count), and stats. Extraction is deterministic: Go AST, line and pattern extraction for other languages, Markdown headings and links, keyword-filtered notes, and memory nodes for lessons. Notes are filtered by keyword and deduplicated by file-and-line ID, not scored or ranked by importance. Lessons come from explicit rules or `icm remember`; retention uses a local rule score with an explicit pin marker, not a semantic model. Clustering uses label propagation with stable tie-breaking. Reports, HTML, and exports all derive from the same graph data.

`icm graph serve` runs an HTTP server bound to `127.0.0.1`. It serves the embedded dashboard at `/`, graph JSON at `/api/graph` with ETag and `304` support, and `/api/health`. A watcher rebuilds the graph on source changes. The dashboard uses only browser APIs and no external assets.

### Guardrails in code

- `writeIfMissing` checks for an existing file before creating it.
- `writeFileAtomic` writes a unique temp file and renames it into place for lessons, audit, config, and hooks.
- `isSafeBase` rejects roots, home directories, missing paths, and non-directories; it resolves symlinks when supported.
- `cleanRootWithOptions` protects `.git`, `icm`, `graphify-out/memory`, `graphify-out/auto`, lock files, and the configured audit log; matches only resolved patterns; skips excluded and tracked files; honors minimum age; and never follows a path outside the root.
- `defaultCleanupPatterns` and `resolveCleanupPatterns` are the single built-in pattern source. Both `icm clean` and `icm auto run` resolve patterns through `cleanupOptionsFromConfig`. `cleanRoot`, `cmdClean`, and the guide step honor `cleanup.enabled`.
- `managedHookContent` updates only the marked block and rejects foreign hooks.
- `auto run` uses `graphify-out/auto.lock` to stop overlapping runs.
- All lesson writers take `graphify-out/memory/LESSONS.lock`, including `init` placeholder creation and automatic deduplication. `appendLessonMax` keeps two header lines, applies the deterministic rule score and pin marker during trimming, and writes atomically.
- `compactAuditLine` truncates and drops audit fields so each JSON line stays within 256 KiB.
- `saveLesson` rejects empty text and sanitizes newlines.
- Automatic graph refresh writes only `graph.json` and is skipped when `ICM_SKIP_GRAPH=1`. `icm remember` and `icm guide` treat refresh failure as best-effort; `icm auto run` records a refresh error and exits `1` while keeping saved lessons. `icm graph update` writes the report and HTML with clustering.

## Embedded assets

`embed.go` (package `icmassets`) embeds `agents.json`, `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `HARNESSES.md`, `ICM_RULES.md`, `SKILL.md`, `LICENSE`, `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`, and `.cursor/rules/icm-agent-memory.mdc`. Changing a template takes effect on the next build. Tests check that every required asset exists and has no internal brand markers.

## CI and release

- `.github/workflows/ci.yml`: tests on Ubuntu, macOS, and Windows; a separate Ubuntu race job; cross-compiles six binaries after tests pass.
- `.github/workflows/release.yml`: runs on `v*` tags and manual dispatch. Dispatch supports patch/minor/major bumps, an explicit version, and dry run. It tests, builds all six binaries with the version stamped, verifies `SHA256SUMS`, creates the tag, publishes a GitHub Release, and updates the Homebrew tap and Scoop bucket when `PACKAGE_REPO_TOKEN` is set.

See [Releasing](../RELEASING.md).

## Repository layout

```text
icm-agent-memory/
├── README.md                  Project overview
├── docs/                      Full documentation (index: docs/README.md)
├── docs/assets/               Screenshots and diagrams
├── cmd/icm/                   Go CLI, graph engine, and tests
├── embed.go                   Embedded asset list
├── tools/graphbench/          Reproducible Graphify comparison harness
├── tools/packagegen/          Homebrew, Scoop, and winget manifest generator
├── install.sh                 Curl installer for release binaries
├── packaging/                 Package manager notes and output
├── Makefile                   Build, test, graph, docs, release targets
├── AGENTS.md, CLAUDE.md, GEMINI.md, HARNESSES.md, ICM_RULES.md, SKILL.md
├── RELEASING.md, TESTING.md
├── .github/workflows/         CI and release workflows
├── .cursor/rules/             Cursor rule
├── icm/                       Stage templates
└── graphify-out/              Local generated output (gitignored)
```

## Extension points

- **New language extractor**: add it in `cmd/icm/graph_extract.go`, register extensions, and add tests.
- **New export format**: add a renderer in `cmd/icm/graph_export.go`, wire it into `cmdGraphExport`, and document it.
- **New query command**: parse and print in `cmd/icm/graph_query.go`, dispatch in `graph_cmd.go`, add tests.
- **New cleanup pattern**: add to `defaultCleanupPatterns` in `cmd/icm/cleanup.go` and add tests. Do not add separate hard-coded pattern checks.
- **New harness**: add the adapter to `agents.json` (rules, primary rule, external evidence, MCP config shape, tools, min CLI version), add env/process hints in `detectFromEnv`/`detectProcessHint` if runtime detection needs it, add any special connect behavior, and add a guide in `docs/agents/`. The extension reads the same `agents.json` for detection evidence, rule artifacts, MCP target definitions, and plan/repair actions.
- **New command**: add usage text, dispatch in `(*app).run`, implementation, unit and integration tests, and CLI reference docs.
- **New embedded asset**: add the path to `embed.go` and update `init`/`connect` if it should be copied.

## Design decisions

1. **Plain files over a database.** Readable, diffable, portable, easy to share through git.
2. **One static binary.** Includes the graph engine and runs on all three major OSes.
3. **Small injectable app struct.** Keeps production stdlib-only and OS behavior testable.
4. **No clobber.** Existing project files belong to the user.
5. **Narrow cleanup.** Refuses dangerous paths and removes only known artifacts.
6. **Local-first graph engine.** Deterministic extraction and clustering with no network, model, or API key.
7. **Honest limits.** Per-repo memory, no hosted service, no encryption.
