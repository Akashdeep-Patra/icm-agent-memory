# Contributing

Thanks for improving `icm-agent-memory`. The project favors small, portable, well-tested changes.

## Development setup

Requirements:

- Go 1.26 or newer
- Git
- `make` (optional; you can run the Go commands directly)

```bash
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
make build
./bin/icm version
```

## Checks before a pull request

```bash
gofmt -l cmd embed.go        # must print nothing
make vet                     # go vet ./...
make test                    # unit + integration with race detector
make test-short              # unit tests only
make test-cover              # coverage.out + summary
make docs-check              # Markdown link and docs index checks
```

See [Testing](../TESTING.md) for the test layers, mocks, and fuzz test.

## Products and project management

This repository ships two products: the `icm` CLI and the VS Code extension in `editors/vscode/`. They have separate versions, changelogs, and release tags. See [Project Management](project-management.md) for scope, labels, compatibility, and release checklists.

Extension changes need the extension checks:

```bash
cd editors/vscode
npm run typecheck
npm test
npm run test:vscode
npm run test:e2e:ui
npm run test:perf
```

Useful labels: `product:cli`, `product:vscode`, `product:shared`, and `mcp`. Use the pull request template to mark which product changed and which checks ran.

## Code style

- Use the Go standard library for production code. Keep third-party modules test-only.
- Keep OS calls inside the `app` struct so tests can inject fakes.
- Use `filepath` helpers and `0o755`/`0o644` permissions.
- Never overwrite existing user files. New writes to project files should use `writeIfMissing` or an explicit replace path.
- Keep cleanup patterns narrow and update docs/tests when adding one.
- Return exit code `2` for usage errors, `1` for runtime or guardrail errors, and `4` for graph lookups with no match.
- Write clear error messages to stderr and normal output to stdout.

## Changing the graph engine

- Keep graph extraction, clustering, queries, and exports in the `cmd/icm/graph_*.go` files.
- Use the standard library only. Do not add runtime dependencies or network calls.
- Keep extraction and clustering deterministic so generated outputs are stable.
- When adding an extractor, export format, or graph command, update `graphUsage()` and `docs/graphify.md` and `docs/cli-reference.md`.
- Add unit tests and an integration test that runs with an empty `PATH`.

## Changing embedded files

`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `HARNESSES.md`, `SKILL.md`, `LICENSE`, `icm/*/CONTEXT.md`, and `.cursor/rules/icm-agent-memory.mdc` are embedded in the binary.

If you change one:

1. Update the file.
2. Check tests that compare generated files with embedded assets.
3. Rebuild and smoke test `icm init` in a temp folder.

Keep embedded rule files self-contained. They are copied into user projects, so do not link to repo-only `docs/` paths from them.

## Changing documentation

- Every `docs/*.md` file must be linked from [docs/README.md](README.md).
- Relative Markdown links must point to real files and headings. `make docs-check` verifies this.
- Update `README.md` when you add a major user-facing feature.
- For extension changes, update `editors/vscode/README.md` and `editors/vscode/CHANGELOG.md` when user-facing behavior changes.
- Keep the documentation ownership map in [Project Management](project-management.md#documentation-ownership) current.
- Keep commands accurate for macOS, Linux, and Windows.
- Do not add internal brand names or private paths to tracked files.
- Keep brand assets on the Paper & Clay palette. `make docs-check` fails if old violet colors or unused images appear.
- When the extension version changes, update the version lines listed in `docs_test.go`. `make docs-check` fails when they do not match `editors/vscode/package.json`.

## Adding a command or option

1. Add usage text in `cmd/icm/main.go` or `graphUsage()` for graph commands.
2. Dispatch the command in `(*app).run` or `cmdGraph`.
3. Implement it using `app` fields, not direct OS calls.
4. Add unit tests in `cmd/icm/*_test.go`.
5. Add an integration test in `cmd/icm/integration_test.go` when it touches the CLI boundary.
6. Update [CLI Reference](cli-reference.md) and the root README.

## Adding a harness

1. Add environment hints in `detectFromEnv` (`cmd/icm/harness.go`).
2. Add connect behavior in `connectHarness`.
3. Add rule file mapping in `ruleFileFor` if needed.
4. Add tests for detection and connect.
5. Add a guide in `docs/agents/` and link it from `docs/agents/README.md` and `docs/README.md`.
6. Update `HARNESSES.md` (embedded) if users need a new rule file.

## Adding a cleanup pattern

1. Add the pattern to `defaultCleanupPatterns` in `cmd/icm/cleanup.go`. Keep pattern resolution in `resolveCleanupPatterns`; do not add separate hard-coded pattern checks.
2. Add unit tests for default removal, configured override, and files that must be kept.
3. Update docs: [Automatic Memory and Cleanup](auto.md), [Concepts](concepts.md), [CLI Reference](cli-reference.md), [Security and Privacy](security-privacy.md), and guardrail text in rule files if needed.

## Commits and pull requests

- Keep each commit focused. Use a short imperative message that says why.
- Do not commit generated binaries, `dist/`, `bin/`, `coverage.out`, or local lesson files unless the change is about them.
- Do not include secrets, personal paths, or internal tool names.
- Describe what you changed and what checks you ran.
- Link related issues.

## Branch protection for `main`

The `main` branch uses the `main-pr-only` ruleset. The rule is simple: change `main` only through a pull request.

- Direct pushes, force pushes, and deletion of `main` are blocked for everyone, including maintainers.
- Pull requests are squash-merged only. Merge commits and rebase merges are disabled.
- A pull request must pass the `test (ubuntu-latest)`, `test (windows-latest)`, and `race detector` checks before merge. macOS is validated locally because GitHub-hosted macOS runners are not available on the free plan.
- All review conversations must be resolved before merge.
- The head branch is deleted automatically after merge.
- Required approvals are set to `0` so a maintainer can merge their own pull request after checks pass. Contributors should still request review when the change is substantial.

Create a branch, push it, open a pull request, and wait for CI:

```bash
git switch -c fix/short-description origin/main
# make and test your change
git push -u origin fix/short-description
gh pr create --fill
```

The pull request template lists the checks to run. Report security issues privately as described in [SECURITY.md](../SECURITY.md).

## Releases

The CLI releases from the GitHub Actions **release** workflow with one click, or by pushing a `v*` tag. The extension releases by pushing an `extension-v*` tag. Release tags are not affected by the `main` pull request rule. See [Releasing](../RELEASING.md) for both workflows and [Project Management](project-management.md#release-checklists) for the checklists.

## License

By contributing, you agree that your contributions are licensed under the MIT License. See [LICENSE](../LICENSE).
