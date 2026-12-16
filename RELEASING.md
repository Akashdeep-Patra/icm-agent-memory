# Releasing icm-agent-memory

This repo uses two GitHub Actions workflows: CI on `main` and the release pipeline on release cut branches.

## CI on main

`.github/workflows/ci.yml` runs on every push to `main`, every pull request to `main`, and manual dispatch.

It runs:
- On Ubuntu, macOS, and Windows: `gofmt` check, `go vet ./...`, and `go test -coverprofile=coverage.out ./...` (the Ubuntu run uploads the coverage file)
- A separate Ubuntu job runs `go test -race ./...`
- Cross-compiles all 6 binaries (`darwin`/`linux`/`windows` on `amd64` and `arm64`)
- Uploads the binaries as build artifacts (no release is published)

See [TESTING.md](TESTING.md) for the test layers and how to run tests locally.

## Cut a release branch

1. Start from an up-to-date `main`:
   ```bash
   git checkout main
   git pull
   ```
2. Create a release cut branch with the next semantic version:
   ```bash
   git checkout -b release/v1.2.3
   git push -u origin release/v1.2.3
   ```
3. The release workflow (`.github/workflows/release.yml`) starts on the branch push. It:
   - Validates the version in the branch name (`release/v1.2.3` -> `v1.2.3`)
   - Runs `go vet` and the full `go test ./...` suite (unit, integration, and fuzz seeds)
   - Builds all 6 binaries with the version stamped into `icm version`
   - Creates the `v1.2.3` git tag if it does not exist
   - Creates the GitHub Release `v1.2.3` with all binaries and `SHA256SUMS`

4. When the release is green, merge any changes back into `main` (if you made fixes on the branch), then delete the branch:
   ```bash
   git checkout main
   git merge --no-ff release/v1.2.3
   git push origin main
   git push origin --delete release/v1.2.3
   ```

## Other release triggers

- **Tag push**: pushing an existing tag that matches `v*` (for example `v1.2.4`) runs the release pipeline for that tag.
- **Manual dispatch**: run the `release` workflow from the Actions tab and enter a version like `v1.2.4`.

If you re-run a release for a tag that already has a release, the binaries and checksums are uploaded with `--clobber`.

## Versioning

- The branch name or tag sets the version: `release/v1.2.3` gives tag `v1.2.3` and `icm version` prints `icm 1.2.3`.
- Local builds stamp a version with `make build` or `make release`:
  ```bash
  make release VERSION=1.2.3
  ```
- A direct `go build ./cmd/icm` without ldflags prints `icm 0.0.0-dev`.

## Release artifacts

Each release publishes:
- `icm-darwin-amd64`
- `icm-darwin-arm64`
- `icm-linux-amd64`
- `icm-linux-arm64`
- `icm-windows-amd64.exe`
- `icm-windows-arm64.exe`
- `SHA256SUMS`

Beta and release candidate versions are supported, for example `release/v1.3.0-rc.1` gives tag `v1.3.0-rc.1`.

## Rollback

Delete the GitHub Release and the tag, fix the problem on `main`, and cut a new patch release branch (for example `release/v1.2.4`).
