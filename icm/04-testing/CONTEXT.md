# Testing

## Test strategy
- Verify behavior, not implementation details
- Include tests for changed logic, guardrails, and failure paths
- Run the relevant check and report real results

## Commands
- `make docs-check`: links, anchors, docs index, version strings, assets
- `make test`: unit and integration tests; `make test-short`: unit only
- `go test -count=1 -run TestE2E ./cmd/icm`: compiled-binary flows
- Extension: `cd editors/vscode && npm run typecheck && npm test`
- See `TESTING.md` for UI E2E, controls, install, and perf checks

## Notes
- `cmd/icm/testdata/fakeprovider` replaces shell scripts so tests run on all OSes with no network
- E2E tests run the real binary with temp `HOME`, empty `PATH`, and `ICM_NOW`
- Windows path checks must use `filepath.IsAbs`, not a leading `/` test
