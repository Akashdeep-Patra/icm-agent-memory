# Testing icm-agent-memory

The repo uses a layered Go test setup: fast unit tests with mocked OS features, real-filesystem adapter tests, and end-to-end tests against the compiled binary.

## Run the tests

```bash
make test          # go test -race ./...  (unit + integration)
make test-short    # go test -race -short ./...  (unit tests only)
make test-cover    # race + coverage.out + summary line
make test-e2e      # compiled-binary end-to-end tests
make test-load     # load tests with wall-clock bounds
make bench         # Go microbenchmarks for memory, conflicts, UI status, handoffs
make test-ui-e2e   # deterministic UI E2E and visual test (needs Node and Chromium)
make docs-check    # Markdown links, anchors, docs index, brands
go test ./...      # all packages, including root docs checks and cmd/icm tests
make vet           # go vet ./...
```

Focused commands:

```bash
go test -run TestIntegration ./cmd/icm
go test -run TestE2E ./cmd/icm
go test -run TestLoad ./cmd/icm
go test -run TestCleanRoot ./cmd/icm
go test -run TestSaveLessonRefreshesBuiltInGraph ./cmd/icm
go test -fuzz=FuzzSaveLesson -fuzztime=10s ./cmd/icm
cd ui && npm run test:e2e
```

## Test layers

| Layer | Files | What it covers |
|-------|-------|----------------|
| Unit tests | `cmd/icm/*_test.go`, `cmd/icm/ext_unit_test.go` | Command logic, graph engine, guardrails, detection, lesson persistence, cleanup, hooks, doctor, update check, MCP protocol negotiation, dashboard host checks, memory typing/history/links/conflicts, handoff lifecycle, AI scrubber patterns, AI proposal and UI route edges |
| OS adapter | `TestCleanRootWithOSFS`, `TestHookFileIsExecutableOnOSFS` | Real temp directories, symlinks, executable bits |
| Integration | `cmd/icm/integration_test.go`, `cmd/icm/e2e_test.go` | Compiled binary run in temp repos with an isolated environment: deterministic clock, memory and handoff lifecycles, skills inventory/diff/sync, MCP stdio tools, UI HTTP read/write/auth/read-only/SSE, AI summary CLI and MCP flow, graph workflow with empty `PATH`, `check-update` against a local HTTP test server, and `graph serve` on an OS-assigned port with an unknown-Host 403 check |
| Load and performance | `cmd/icm/load_integration_test.go`, `cmd/icm/load_ext_test.go`, `editors/vscode/test/load.test.ts` | Concurrent dashboard reads during graph rewrites, 20,000-line and 5,000-line lesson files, memory save/search and conflict scans, concurrent UI API reads/writes via `httptest`, concurrent memory writes with audit appends under `-race`, parallel compiled-binary writers, large MCP configs, tool argument build loops, and Go benchmarks (`make bench`) |
| UI E2E and visual | `ui/e2e/run.mjs`, `ui/e2e/fakeprovider.mjs` | Real `icm ui` server seeded through `bin/icm`; Playwright drives all 11 views, checks palette and contrast, fixed viewport layout, no overflow, DOM interactions for memory, conflicts, handoffs, stages, graph, skills, sessions and AI proposals, verifies files on disk, and saves screenshots plus `ui/e2e/out/report.json` |
| Fuzz | `FuzzSaveLesson` | Newline/stage injection, line cap, and empty input handling |
| Embedded assets | `TestEmbeddedAssetsPresent` | Every required template, doc, and rule file is embedded and non-empty |
| Documentation | `docs_test.go` | Required docs exist, `docs/README.md` links every doc, relative links and anchors resolve, no internal brand names, Paper & Clay brand palette and icon files, current extension version in docs, and no unused image assets |

## Mocking OS features

The production CLI uses a small `app` struct (`cmd/icm/app.go`) with injectable fields for every OS dependency:

- `fs` - `fileSystem` interface; production uses `osFS`, tests use an `afero` in-memory filesystem
- `getenv` - environment lookups
- `lookPath` - binary discovery (for example git in explicit graph clone)
- `runCmd` / `runOutput` - command execution and `ps`/`tasklist` process inspection
- `homeDir`, `now`, `getwd`, `getppid`, `goos` - user home, clock, working directory, parent PID, and OS name
- `stdout` / `stderr` - captured output buffers

The binary itself has no third-party runtime dependencies. `afero` and `testify` are test-only dependencies.

`newTestEnv` (`cmd/icm/testutil_test.go`) creates a fake app with a memory filesystem, fixed clock (`2026-12-16 10:30:00`), temp root and home paths, recorded commands, and a default environment with `ICM_SKIP_GRAPH=1`.

### Deterministic clock and fixtures

`appNow()` in `cmd/icm/app.go` reads `ICM_NOW` as an RFC 3339 timestamp. Invalid values are ignored. Tests set it to pin memory, handoff, session, audit, and stage times.

- Compiled-binary tests run with `HOME` and `USERPROFILE` in a temp home, an empty `PATH`, `ICM_NOW=2026-12-28T10:00:00Z`, and `TZ=UTC`. They use `cmd/icm/testdata/fakeprovider` (built once in `TestMain`) instead of shell scripts, so they run on Linux, macOS, and Windows with no network.
- `ui/e2e/run.mjs` creates a fixed temp workspace (`icm-ui-e2e-fixture`, override with `ICM_UI_E2E_TMP`), seeds it with `bin/icm` and a fixed clock, starts `icm ui --port 0 --no-open --root`, and uses Playwright Chromium with a 1280x900 viewport, device scale factor 1, `en-US`, and `UTC`. A Node fake provider (`ui/e2e/fakeprovider.mjs`) answers AI tests with a fixed reply. It writes screenshots and `report.json` to `ui/e2e/out/` (ignored by git).
- `ui/e2e/run.mjs` needs `make build` and a Chromium binary. Install Playwright and Chromium globally with `npm install -g playwright@1.66.1` and `playwright install chromium` (or set `PLAYWRIGHT_CHROMIUM_EXECUTABLE`). The script asks the repo `playwright-core` and the global `playwright` for their browser path, then checks the Playwright browser cache (`~/Library/Caches/ms-playwright`, `~/.cache/ms-playwright`, or `%LOCALAPPDATA%\ms-playwright`), then common system installs. The script fails with a clear message when none exists.

## Integration tests

`TestMain` builds the real binary once with `go build` and a stamped version (`-X main.version=integration-test`), and builds the fake AI provider (`cmd/icm/testdata/fakeprovider`) for AI tests. Each integration test runs that binary with:

- a temp repo as the working directory
- `HOME` and `USERPROFILE` set to a temp home
- `PATH` set to an empty directory (no external runtimes or tools)
- `ICM_SKIP_GRAPH` left unset for graph workflow tests

Covered end-to-end: `version`, `init` with auto-detect, `doctor`, `detect`, `session`, `remember`, `recall`, `status`, `guide`, `clean`, `hook install|uninstall` (including foreign-hook protection), subfolder root resolution, home-directory cleanup guardrail, `connect --with-global` Claude skill opt-in, `mcp --root`, MCP client audit log, shared workspace mutation lock for lessons/graph/rules/configs, and the full `graph` workflow (update, status, query, explain, path, affected, god-nodes, cluster-only, label, all export formats, save-result, reflect, tree, benchmark, watch `--once`, merge-graphs, global, provider, check-update).

`cmd/icm/e2e_test.go` adds compiled-binary flows for the newer features: deterministic clock, memory edit/history/restore/pin/archive/restore/review/link plus conflict scan, handoff create/claim/update/close/show, skills list/diff/sync with isolated home fixtures, knowledge topics, MCP stdio memory/handoff/session tools and resources, the workspace UI over real HTTP (CSP and token injection, Host/Origin/token checks, read-only server, SSE ready event, every read and write route, on-disk Markdown checks), and the AI summary binary flow (off by default, setup/test with the fake provider, assist proposals, queue/approve/reject/undo, auto mode, malformed reply audit, capture/run, Codex import, and MCP AI tools), and the capture hook flow (hook install dry-run, `icm capture` queue entry, idempotency, Claude Code stdin payload capture, Codex notify TOML block and JSON argument, Cursor `.cursor/hooks.json` merge, manual-client refusal, and `icm ai list`).

Integration tests skip automatically under `go test -short`.

## CI

`.github/workflows/ci.yml` runs on pushes and pull requests to `main`:

- **test matrix**: `ubuntu-latest`, `macos-latest`, `windows-latest` run `gofmt` check, `go vet`, and `go test -coverprofile=coverage.out ./...`; Ubuntu uploads `coverage.out` as an artifact
- **race**: `ubuntu-latest` runs `go test -race ./...`
- **build**: cross-compiles the 6 release binaries after tests pass

The release workflow also runs the full test suite before building release binaries.

## Extension tests

`editors/vscode/` has its own checks:

```bash
cd editors/vscode
npm run typecheck
npm test                  # unit + real CLI integration tests
npm run test:vscode       # extension host tests in a downloaded VS Code
npm run test:e2e:ui       # real VS Code UI test with Playwright
npm run test:e2e:controls # full controls test for buttons, tools, MCP, graph, and commands
npm run test:e2e:install  # fresh VSIX install with no CLI: prompt, cancel, full setup, guardrails
npm run test:perf         # bundle size and CLI latency budgets
```

- `test:e2e:ui` launches VS Code with an isolated profile, clicks the ICM sidebar, saves a pinned lesson, checks `LESSONS.md`, searches lessons, runs a tool from the Tools tab, checks the Connect picker, opens the MCP tab, checks the honest summary/provider/rules status, previews and applies `.vscode/mcp.json`, removes it, and undoes; then opens the graph panel. It writes screenshots to `out/e2e/`. It needs `bin/icm` from `make build` and a VS Code install (or `VSCODE_EXECUTABLE`; CI downloads VS Code).
- `test:e2e:controls` launches real VS Code windows and checks setup flows, every sidebar button, all 31 Tools rows, MCP summary/rules status, per-agent Test, plan preview/apply, duplicate VS Code attention, remove/undo, Cursor connect/test/repair/remove, graph panel and dashboard controls, cancel dialogs, validation errors, and command palette prompts. It runs 122 checks and needs `bin/icm` from `make build`.
- `test:e2e:install` packages the general VSIX, installs it into fresh VS Code profiles, and removes local `icm` from the test PATH and common folders. With no CLI available, it checks the full setup prompt, cancel path (no download or writes), no repeat prompt in the same workspace, invalid `icm.path` guard, full setup with a verified CLI download, and the install-only path. Move local `icm` binaries away before you run it. It needs network access to GitHub Releases for the pinned CLI release.
- Update and hardening tests: `test/releases.test.ts` covers CLI version comparison, update checks, download size caps, checksum checks, and atomic binary install; `test/tools.test.ts` covers option validation and `--` placement; `test/workspace.test.ts` covers atomic config writes.
- MCP and connection tests: `test/mcp.test.ts` covers format-preserving JSONC merge/removal for each client plus the stdio MCP client; `test/connections.test.ts` covers the shared registry, no self-detection, all six connection states, plan/diff/global opt-in, Codex TOML snippet, probe verdicts, file lock/conflict, and rule ownership. `test/integration.test.ts` runs the real `icm mcp` server, Go tests cover `mcp --root`, MCP client audit, and the repository lock, and the extension host test checks the MCP commands.
- `test:perf` checks production bundle sizes, the latency of `detect`, `status`, `recall`, `remember`, and `graph update`, and the `icm mcp` handshake latency.
- `.github/workflows/extension.yml` runs typecheck and tests on Linux, macOS, and Windows, extension host tests on Linux, the UI E2E, full controls, and fresh-install tests under `xvfb`, and performance checks.
