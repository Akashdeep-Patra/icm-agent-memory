# Security and Real-Project Validation Plan

> **For agentic workers:** Implement this plan in the current session, task by task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the security review findings, record each one, and verify the CLI and VS Code extension against the actual `mcp-sources` project without changing that project's existing files.

**Architecture:** Keep the CLI local-first and the extension's workspace writes explicit. Add guards at the command, file, network, and workflow boundaries; test each guard in the owning Go or TypeScript package. Use a read-only MCP session and existing actual-project graph and memory files for live validation; use temp workspaces for any write tests.

**Tech Stack:** Go, TypeScript/Node.js, VS Code extension APIs, GitHub Actions, existing Go and Node test runners.

**Spec:** `docs/security-privacy.md`, `SECURITY.md`, and the prior security-review findings captured below.

## Global Constraints

- Do not read, print, or send secrets from `.env`, credentials, or MCP config values.
- Do not modify, clean, commit, or regenerate files in `/Users/akashdeep/Desktop/code/mcp-sources`; it already has user changes in `graphify-out/` and `.github/copilot-instructions.md`.
- Core commands remain local and make no network calls, except documented opt-in commands.
- Do not run an MCP tool that writes data against the actual project; use a temporary workspace for write-path tests.
- Preserve existing uncommitted changes in the current workspace.
- Do not publish, push, merge, or change live extension settings.

## Review Focus

- A workspace MCP config names a shell or unrelated executable: Test must not run it.
- A repo-level `icm.path` names an executable: activation must not run it without user trust/confirmation.
- Workspace HTML contains scripts or frames: snapshot/live graph panels must not grant those scripts extension message access or allow framing.
- Repo `icm/auto.json` selects broad cleanup or hooks: setup and automatic runs must not silently act on unsafe repo-controlled choices.
- Download redirects omit size headers or leave GitHub hosts: downloads must stop at the byte cap and reject unexpected hosts.

---

## Security review register

Create `docs/security-review.md` with every finding from the earlier review, its severity, the planned control, its focused test, and final status. Track these items:

1. **Medium — MCP test executes the command in a workspace config.** Validate the command and MCP args against the located CLI before spawn; never execute a differing command as part of Test.
2. **Medium — repo `icm.path` can run during activation.** Ignore folder/workspace values; use only user or machine values, and test that workspace settings cannot select an executable.
3. **Low — graph snapshot allows inline scripts in a webview.** Put repo HTML in a sandboxed iframe without extension API access, or render a safe snapshot; test the CSP/sandbox contract.
4. **Low — `icm/auto.json` controls cleanup and init installs hooks.** Remove implicit hook installation from init. Add a preview/warning for non-default cleanup patterns and test wildcard behavior and hook opt-in.
5. **Low — workflows use mutable action tags and broad permissions.** Pin third-party actions to reviewed full SHAs, minimize job permissions, disable persisted checkout credentials where not needed, and avoid credentials in clone URLs. Test workflow text and record action versions.
6. **Low — downloads verify a checksum from the same release and buffer before enforcing size.** Stream with a hard cap, constrain redirects to approved GitHub release hosts, and document that SHA256SUMS is integrity checking, not an independent signature.
7. **Info — graph dashboard CSP lacks `frame-ancestors`.** Add `frame-ancestors 'none'` and test the header.
8. **Info — lessons/graph/audit text is not redacted.** Keep the existing disclosure and make it clear in the security register; do not add secret collection or network transmission.
9. **Info — terminal watcher may capture a command containing a token.** Redact common credential patterns before showing or proposing to save failed command text; test redaction.
10. **Info — agent memory can be poisoned by saved lesson text.** Document that agents must treat lessons as untrusted project data; do not claim memory is authenticated.
11. **Info — absolute managed CLI paths in committed MCP config can expose home paths.** Prefer a portable command where valid, and warn before creating a config containing an absolute home path; test the generated plan.
12. **Actual-project defect — `icm doctor` reports failure for the real project despite its supported custom Cursor rule and Copilot instructions.** Reproduce against the actual repo, fix the doctor rule-file check to match registry/source-of-truth semantics, and test custom rule filenames.
13. **Actual-project mismatch — screenshots show extension 0.5.x CLI pseudo-versions while 0.6.0 / CLI 1.6.0 are installed.** Determine the selected extension/CLI paths and make state show the selected version clearly; do not remove old installs or change the user's editor.

---

### Task 1: Baseline and register

**Files:** create `docs/security-review.md`; test or temporary harness files only in the current workspace.

- [ ] Record the 13 items above, test intent, and status in a review register.
- [ ] Run the current CLI's read-only `status`, `doctor`, `session`, graph read commands, `check-update`, and `auto status` against `/Users/akashdeep/Desktop/code/mcp-sources` using its installed 1.6.0 bundled CLI. Do not call write tools or run cleanup there.
- [ ] Test MCP `initialize`, `tools/list`, `recall_lessons`, and `graph_query` over stdio against the actual repo, using read-only calls only.
- [ ] Record installed extension versions and selected CLI path from files and logs; do not access VS Code UI without enabled computer permission.

### Task 2: MCP command and CLI-path trust

**Files:** `editors/vscode/src/vscode/controller.ts`, `editors/vscode/src/core/connectionState.ts`, `editors/vscode/src/core/locator.ts` as needed, `editors/vscode/test/mcp.test.ts`, `editors/vscode/test/locator.test.ts`.

- [ ] Add tests proving an MCP entry for `sh`, `node`, or any non-ICM command is rejected without spawning it.
- [ ] Add a test for an ICM entry with missing `mcp` or mismatched `--root`; keep the state as needs-attention and do not spawn it.
- [ ] Add tests that a folder-level `icm.path` does not override the bundled, managed, or user-approved CLI.
- [ ] Implement those checks. Keep a valid configured machine/user CLI usable.
- [ ] Run the focused tests and `npm run typecheck`.

### Task 3: Webview and local dashboard protections

**Files:** `editors/vscode/src/vscode/graphPanel.ts`, `cmd/icm/graph_dashboard.go`, `editors/vscode/test/vscode/extension.test.ts`, `cmd/icm/graph_dashboard_test.go`.

- [ ] Test that snapshot workspace HTML cannot call `acquireVsCodeApi` or post messages to the extension.
- [ ] Sandbox snapshot HTML without `allow-same-origin`; keep live panel frame origins constrained.
- [ ] Test that `/` dashboard responses include `frame-ancestors 'none'` while keeping allowed scripts/styles working.
- [ ] Run focused tests, extension typecheck, and Go dashboard tests.

### Task 4: Cleanup, hooks, terminal text, and path disclosure

**Files:** `cmd/icm/harness.go`, `cmd/icm/hooks.go`, `cmd/icm/cleanup.go`, `cmd/icm/cleanup_test.go`, `cmd/icm/hooks_test.go`, `editors/vscode/src/vscode/terminalWatcher.ts`, `editors/vscode/src/core/connectPlan.ts`, extension tests, `docs/security-privacy.md`.

- [ ] Test `icm init` does not write `.git/hooks/*`; require the existing explicit `icm hook install` action.
- [ ] Add a CLI dry-run/warning for non-default cleanup patterns, including `*`, and preserve explicit `icm clean` behavior after user review.
- [ ] Test credential-like text redaction before terminal failure messages are displayed or saved.
- [ ] Test plans that would commit an absolute managed CLI path and warn in the preview; do not change unrelated configs.
- [ ] Add the untrusted-data guidance for lessons and graph data.
- [ ] Run focused Go and extension tests.

### Task 5: Bounded, host-checked downloads

**Files:** `editors/vscode/src/core/install.ts`, `editors/vscode/src/core/releases.ts`, `editors/vscode/test/releases.test.ts`, `install.sh`, `docs/security-privacy.md`.

- [ ] Test streamed responses that exceed 64 MiB without a `Content-Length` header and redirects to unapproved hosts.
- [ ] Enforce the byte cap while reading and accept only GitHub release/API and release asset hosts.
- [ ] Add `curl` protocol and size limits to the shell installer.
- [ ] Keep checksum mismatch tests; clearly state that SHA256SUMS comes from the same release and is not a signature.
- [ ] Run focused tests and shell syntax validation.

### Task 6: GitHub Actions supply-chain controls

**Files:** `.github/workflows/ci.yml`, `.github/workflows/extension.yml`, `.github/workflows/release.yml`, `.github/workflows/extension-publish.yml`, `.github/dependabot.yml`, workflow checks if present.

- [ ] Pin each external action to its reviewed full commit SHA and keep the readable version comment.
- [ ] Move write/OIDC permissions to the publish job only; keep test jobs read-only.
- [ ] Set `persist-credentials: false` for checkouts that do not need git push/tag operations.
- [ ] Use a temporary Git credential header or scoped auth config for package-repo pushes; do not put tokens in clone URLs.
- [ ] Run a workflow policy check that rejects `uses: owner/action@vN` and job-level permissions broader than needed.

### Task 7: Real-project end-to-end validation and report

**Files:** `docs/security-review.md`; test artifacts stay in OS temp.

- [ ] Re-run read-only CLI and MCP checks against the actual project after fixes.
- [ ] Test the extension's MCP probe, tool list, lesson recall, graph query, setup state, shared-rule status, and live graph server using actual project files; do not save a lesson or edit configs there.
- [ ] Run extension unit/type/build checks and the existing VS Code E2E suite on its fixtures.
- [ ] Mark every register item fixed, mitigated, or deferred with evidence; list limitations, including unavailable GUI interaction and any live integrations not run.

### Task 8: Final review

- [ ] Run Go tests and vet; extension typecheck, focused tests, build, and E2E UI; workflow policy check.
- [ ] Review `git diff` and verify `/Users/akashdeep/Desktop/code/mcp-sources` still has exactly its original uncommitted changes.
- [ ] Report every tested result and any item not fully verified. Do not claim GUI behavior without viewing it.
