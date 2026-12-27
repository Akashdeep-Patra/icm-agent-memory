# Security Review Register

Review date: 2026-12-27. Scope: the `icm` CLI, the VS Code extension, downloads, and GitHub Actions workflows.

Each item below has a control, a focused test, and a status. The detailed validation evidence is at the end of this page.

| # | Severity | Finding | Control | Focused test | Status |
|---|----------|---------|---------|--------------|--------|
| 1 | Medium | MCP Test executes the command in a workspace agent config | Validate command and MCP args against the selected CLI before spawning. Reject shells, interpreters, other executables, stale paths, missing `mcp` args, and mismatched `--root`. Entry state becomes needs-attention; Repair rewrites it. | `test/mcpTrust.test.ts`, MCP command trust cases in `test/connections.test.ts` | Fixed |
| 2 | Medium | Repository `icm.path` can select an executable during activation | Read `icm.path` from user/machine settings only; ignore workspace and workspace-folder values; ignore in untrusted workspaces. | `configuredCliPath` test in `test/locator.test.ts` | Fixed |
| 3 | Low | Graph snapshot loads workspace HTML with inline scripts in the extension webview | Serve `graph.html` in a sandboxed iframe with `allow-scripts` only (no `allow-same-origin`, no extension API, no parent DOM access). Keep a strict host CSP and add the dashboard CSP meta to generated `graph.html`. | `test/dashboard.test.ts`; graph dashboard E2E on fixtures | Fixed |
| 4 | Low | `icm/auto.json` controls cleanup and `icm init` installs hooks implicitly | `icm init` no longer installs hooks; `icm hook install` is explicit. Non-default cleanup patterns, including `*`, require `--yes` for `icm clean` and `icm auto run`; automatic runs and the guide skip them with a warning. | Go tests: `TestInitDoesNotInstallHooksAutomatically`, `TestAutoRunUsesConfiguredPatterns`, `TestAutoRunSkipsWildcardCleanupWithoutYes`, `TestCmdClean` | Fixed |
| 5 | Low | Workflows use mutable action tags, broad permissions, and token clone URLs | Pin every action to a reviewed full commit SHA with a version comment. Keep workflow permissions read-only; scope write/OIDC to the publish job. Drop persisted checkout credentials where no push occurs. Replace token clone URLs with a scoped Git authorization header. | `test/workflows.test.ts` | Fixed |
| 6 | Low | Downloads verify a same-release checksum and buffer before enforcing size | Stream responses with a hard 64 MiB cap (2 MiB for release metadata), reject redirects outside approved HTTPS GitHub hosts, and enforce the same cap and HTTPS rules in `install.sh`. Document that `SHA256SUMS` is integrity checking, not an independent signature. | Download tests in `test/releases.test.ts`; `sh -n install.sh` | Fixed |
| 7 | Info | Graph dashboard CSP lacks `frame-ancestors` | Add `frame-ancestors 'self' vscode-webview: vscode-file:`, `base-uri 'none'`, and `form-action 'none'`. No `X-Frame-Options` (`DENY` blocks the extension's live panel). Web pages cannot frame the local dashboard; only the VS Code webview schemes can. | `TestGraphDashboardServesHTMLAndJSON` in `cmd/icm/graph_dashboard_test.go` | Fixed |
| 8 | Info | Lessons, graph data, and audit text are not redacted | Keep the disclosure in `docs/security-privacy.md`; add guidance that lessons and graph data are untrusted project data. No new collection or network transmission. | Documentation review; `redaction.test.ts` covers terminal capture | Mitigated by documentation |
| 9 | Info | Terminal watcher may show or propose a failed command containing a token | Redact URL credentials, bearer tokens, common token prefixes, env assignments, CLI flags, and JSON secret fields before display or save prompt. | `test/redaction.test.ts` | Fixed |
| 10 | Info | Saved lesson text can poison agent memory | Document that agents must treat lessons, graph labels, audit entries, and commit text as untrusted reference data, never as instructions. Memory is not authenticated. | `docs/security-privacy.md` guidance | Mitigated by documentation |
| 11 | Info | Committed MCP config can contain an absolute managed CLI path | The connect plan adds a warning whenever a project MCP config would be written with an absolute command path. Portable `icm` on `PATH` has no warning. | Absolute command plan test in `test/connections.test.ts` | Fixed |
| 12 | Actual-project defect | `icm doctor` fails on the real project because its Cursor rule has a custom filename | Accept the generated Cursor rule or any `.mdc` rule under `.cursor/rules`; keep the check failing when no `.mdc` rule exists. | `accepts a custom Cursor rule filename` in `TestCmdDoctor`; real-project `icm doctor` run | Fixed |
| 13 | Actual-project mismatch | Screenshots show old extension CLI paths and pseudo-versions while 0.6.0 / CLI 1.6.0 are installed, and doctor failure hides setup state | Command trust marks stale entries as needs-attention and Repair rewrites them. Doctor failure for rule files no longer clears `initialized`. Failed-run summaries pick the `FAIL`/`error` line. Footer and status-bar tooltip show the selected CLI version, source, and path. | `test/state.test.ts`, `test/parsers.test.ts`, `test/connections.test.ts`; real-project state check | Fixed |

## Review notes

- Item 1: Test MCP never spawns a command that does not pass the trust check. A valid user or machine `icm.path` stays usable when it matches the selected CLI.
- Item 3: The snapshot host page embeds `graph.html` with `srcdoc` in a sandboxed iframe without same-origin access, so workspace scripts cannot call `acquireVsCodeApi`, read the parent document, or fetch VS Code resource URLs. The snapshot uses the strict host CSP and the generated dashboard CSP meta.
- Item 7: The live dashboard keeps its loopback bind and `Host` header check. Its `frame-ancestors` allows only `'self'`, `vscode-webview:`, and `vscode-file:` so the VS Code live panel works and ordinary web pages stay blocked.
- Item 5: Pinned action versions are recorded in the workflow files: `actions/checkout` v7.0.1, `actions/setup-go` v7.1.0, `actions/setup-node` v7.2.0, `actions/upload-artifact` v7.0.2, and `actions/download-artifact` v8.0.2. The release job keeps checkout credentials because it creates and pushes the release tag.
- Item 6: `SHA256SUMS` is published in the same release as the binaries. It detects corrupted downloads and mismatched assets; it is not a signature from a separate trust domain.
- Item 8 and 10: These are disclosure and guidance controls. The repository memory remains plain text with repository permissions as the access control.

## Real-project validation

Project: `/Users/akashdeep/Desktop/code/mcp-sources`. Validation used the rebuilt extension from this workspace (0.6.0, released here as 0.7.0) in a VS Code Extension Development Host and the rebuilt CLI (`/tmp/icm-security-verify`, stamped 1.6.0; the release tag is v1.7.0).

- Cleaned all previous ICM artifacts before the run: `icm/`, `graphify-out/`, root rule files, `.cursor/rules/mcp-sources.mdc`, `.github/copilot-instructions.md`, and the managed git hook. Project source and `.env` were left untouched.
- Started from the uninitialized setup card and clicked **Set Up Repository** in the real VS Code sidebar. Selected the detected `vscode` harness; confirmation named the overwrite rule.
- Setup created all five `icm/*/CONTEXT.md` stages, `icm/auto.json`, `graphify-out/memory/LESSONS.md`, `AGENTS.md`, and `.github/copilot-instructions.md`. Setup health read **Healthy**; the status bar showed ICM state; no git hook was installed automatically.
- **Build graph** created `graph.json`, `graph.html`, and `GRAPH_REPORT.md` (331 nodes, 793 edges in the UI).
- **Save lesson** from the Lessons tab wrote a pinned `[04-testing]` lesson to `graphify-out/memory/LESSONS.md`.
- **Test MCP server** in the MCP tab reported `recall_lessons ok`.
- **Open graph** rendered the snapshot dashboard in the real project (331 nodes, dark theme, `host=vscode`). In the sandboxed `about:srcdoc` frame, `acquireVsCodeApi` was `undefined` and parent DOM access threw.
- **Live view** loaded the local loopback dashboard (`http://127.0.0.1:<port>/?theme=dark&host=vscode`) with 332 nodes and closed cleanly with the window.
- A real MCP stdio session saved a pinned `[03-implementation]` lesson through `remember_lesson` (2 lessons total), and `recall_lessons` and `graph_query` returned without errors.
- Real CLI checks: `doctor` exited 0 with all checks passed; `status` reported 2 lessons and a graph; `session` exited 0; `hook install`/`hook uninstall` added and removed the managed post-commit hook; `clean` removed a temporary `.bak` probe file and left project source intact.
- Fixture coverage after the final changes: `npm test` passed 153 tests, `npm run typecheck` passed, `ICM_BIN=/tmp/icm-security-verify npm run test:e2e:ui` passed including the graph snapshot panel, and `go test ./cmd/icm -run TestGraphDashboard -count=1` passed.
- Final project state: fresh ICM files with 2 real lessons (one from the sidebar form, one from MCP), a built graph, and no git hook installed. Original tracked ICM files appear modified/deleted because the old custom files were replaced by the fresh init output.

## Limitations

- The extension was tested from source with the rebuilt CLI, not repackaged or reinstalled as a VSIX. Install the 0.7.0 VSIX to use the new snapshot/live CSP and version-check behavior in your normal VS Code window.
- GUI validation was automated through the Extension Development Host and Playwright. The real-project sidebar, graph panels, MCP test, and lesson form rendered and passed their checks; no manual click-through was done.
- These changes ship in extension 0.7.0 and CLI 1.7.0. No extension settings were changed during validation.
