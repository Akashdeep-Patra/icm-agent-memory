## Summary

<!-- What changed and why. Link related issues. -->

## Product

- [ ] CLI (`cmd/icm`, installer, release workflow)
- [ ] VS Code extension (`editors/vscode`)
- [ ] Shared (rules, docs, CI, release workflows)

## Checks

CLI changes:

- [ ] `gofmt -l cmd embed.go` prints nothing
- [ ] `go vet ./...`
- [ ] `go test -race ./...`
- [ ] `make release VERSION=1.4.0` when the graph engine or CLI changed

Extension changes (`cd editors/vscode`):

- [ ] `npm run typecheck`
- [ ] `npm test`
- [ ] `npm run test:vscode`
- [ ] `npm run test:e2e:ui`
- [ ] `npm run test:perf`

Docs and shared:

- [ ] `make docs-check`
- [ ] Root README and the matching changelog are updated for user-facing changes
- [ ] Compatibility table updated when a release changes how the CLI and extension work together

## Notes

<!-- Breaking changes, release impact, follow-up work, or reviewer context. -->

Pull requests to `main` are squash-merged after the required CI checks pass.
