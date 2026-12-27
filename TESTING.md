# Testing icm-agent-memory

The repo uses a layered Go test setup: fast unit tests with mocked OS features, real-filesystem adapter tests, and end-to-end tests against the compiled binary.

## Run the tests

```bash
make test          # go test -race ./...  (unit + integration)
make test-short    # go test -race -short ./...  (unit tests only)
make test-cover    # race + coverage.out + summary line
make docs-check    # Markdown links, anchors, docs index, brands
go test ./...      # all packages, including root docs checks and cmd/icm tests
make vet           # go vet ./...
```

Focused commands:

```bash
go test -run TestIntegration ./cmd/icm
go test -run TestCleanRoot ./cmd/icm
go test -run TestSaveLessonRefreshesBuiltInGraph ./cmd/icm
go test -fuzz=FuzzSaveLesson -fuzztime=10s ./cmd/icm
```

## Test layers

| Layer | Files | What it covers |
|-------|-------|----------------|
| Unit tests | `cmd/icm/*_test.go` | Command logic, graph engine, guardrails, detection, lesson persistence, cleanup, hooks, doctor, update check, MCP protocol negotiation, dashboard host checks |
| OS adapter | `TestCleanRootWithOSFS`, `TestHookFileIsExecutableOnOSFS` | Real temp directories, symlinks, executable bits |
| Load and performance | `cmd/icm/load_integration_test.go`, `editors/vscode/test/load.test.ts` | Concurrent dashboard reads during graph rewrites, 20,000-line lesson files, 12 parallel `save-result` writers, large MCP configs, and tool argument build loops |
| Integration | `cmd/icm/integration_test.go`, `cmd/icm/load_integration_test.go` | Compiled binary run in temp repos with an isolated environment, including graph workflow with empty `PATH`, `check-update` against a local HTTP test server, and `graph serve` on an OS-assigned port with an unknown-Host 403 check |
| Fuzz | `FuzzSaveLesson` | Newline/stage injection, line cap, and empty input handling |
| Embedded assets | `TestEmbeddedAssetsPresent` | Every required template, doc, and rule file is embedded and non-empty |
| Documentation | `docs_test.go` | Required docs exist, `docs/README.md` links every doc, relative links and anchors resolve, no internal brand names |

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

## Integration tests

`TestMain` builds the real binary once with `go build` and a stamped version (`-X main.version=integration-test`). Each integration test runs that binary with:

- a temp repo as the working directory
- `HOME` and `USERPROFILE` set to a temp home
- `PATH` set to an empty directory (no external runtimes or tools)
- `ICM_SKIP_GRAPH` left unset for graph workflow tests

Covered end-to-end: `version`, `init` with auto-detect, `doctor`, `detect`, `session`, `remember`, `recall`, `status`, `guide`, `clean`, `hook install|uninstall` (including foreign-hook protection), subfolder root resolution, home-directory cleanup guardrail, `connect` with Claude skill copy, and the full `graph` workflow (update, status, query, explain, path, affected, god-nodes, cluster-only, label, all export formats, save-result, reflect, tree, benchmark, watch `--once`, merge-graphs, global, provider, check-update).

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
npm run test:perf         # bundle size and CLI latency budgets
```

- `test:e2e:ui` launches VS Code with an isolated profile, clicks the ICM sidebar, saves a pinned lesson, checks `LESSONS.md`, searches lessons, runs a tool from the Tools tab, checks the Connect picker, opens the MCP tab, tests the MCP server, connects and disconnects `.vscode/mcp.json`, and opens the graph panel. It writes screenshots to `out/e2e/`. It needs `bin/icm` from `make build` and a VS Code install (or `VSCODE_EXECUTABLE`; CI downloads VS Code).
- `test:e2e:controls` launches real VS Code windows and checks setup flows, every sidebar button, all 31 Tools rows, MCP actions, graph panel and dashboard controls, cancel dialogs, validation errors, and command palette prompts. It runs 110 checks and needs `bin/icm` from `make build`.
- Update and hardening tests: `test/releases.test.ts` covers CLI version comparison, update checks, download size caps, checksum checks, and atomic binary install; `test/tools.test.ts` covers option validation and `--` placement; `test/workspace.test.ts` covers atomic config writes.
- MCP tests: `test/mcp.test.ts` covers config merge and removal for each client plus the stdio MCP client (initialize, tools/list, tool calls, errors, timeouts, buffer cap), `test/integration.test.ts` runs the real `icm mcp` server, and the extension host test checks the MCP commands.
- `test:perf` checks production bundle sizes, the latency of `detect`, `status`, `recall`, `remember`, and `graph update`, and the `icm mcp` handshake latency.
- `.github/workflows/extension.yml` runs typecheck and tests on Linux, macOS, and Windows, extension host tests on Linux, the UI E2E and full controls tests under `xvfb`, and performance checks.
