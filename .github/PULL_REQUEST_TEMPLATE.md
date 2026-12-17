## Summary

<!-- What changed and why. Link related issues. -->

## Checks

- [ ] `gofmt -l cmd embed.go` prints nothing
- [ ] `go vet ./...`
- [ ] `go test -race ./...`
- [ ] `make docs-check` when docs changed
- [ ] `make release VERSION=1.2.3` when the graph engine or CLI changed

## Notes

<!-- Breaking changes, follow-up work, or reviewer context. -->

Pull requests to `main` are squash-merged after the required CI checks pass.
