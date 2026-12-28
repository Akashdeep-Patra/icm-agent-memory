# Releasing icm-agent-memory

Releases are automatic through GitHub Actions. You do not need to create a branch, tag, or release by hand.

## Two release streams

The repository ships two products with separate versions and tags:

| Product | Tag | Workflow | Artifacts | Install docs |
|---------|-----|----------|-----------|--------------|
| `icm` CLI | `vX.Y.Z` | `release.yml` | 6 binaries + `SHA256SUMS` | [Installation](docs/installation.md) |
| VS Code extension | `extension-vX.Y.Z` | `extension-publish.yml` | 7 VSIX files | [Extension README](editors/vscode/README.md#install) |

Current versions: CLI `v1.8.0`, extension `0.8.2` (tested with CLI `v1.8.0`; any CLI `1.3.3` or newer is supported). Extension and CLI release independently. A CLI release does not need an extension release: the extension can update a bundled, `PATH`, or common CLI into its managed folder, and that copy takes priority over the bundled fallback. MCP control in the extension needs CLI `1.3.3` or newer. Connection Test and Repair with a pinned workspace need CLI `v1.6.0` or newer. Update the compatibility table in [Project Management](docs/project-management.md#compatibility) when either product changes.

**Important:** GitHub `/releases/latest` points to the newest release by date. Because extension releases use the same repository, `/releases/latest` can point to an extension release that has no CLI binaries. Never use `releases/latest` for CLI downloads, install scripts, or the CLI badge. Use a `vX.Y.Z` tag, the filtered shields badge (`filter=v*`), or let `install.sh` and the extension resolve the newest stable CLI tag from the releases list.

See [Project Management](docs/project-management.md) for labels, PR flow, and release checklists.

## One-click release (recommended)

1. Make sure [CI on `main`](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/ci.yml) is green.
2. Open the [release workflow](https://github.com/Akashdeep-Patra/icm-agent-memory/actions/workflows/release.yml).
3. Click **Run workflow**.
4. Keep the branch set to `main`.
5. Choose a **bump**:
   - `patch`: `v1.2.3` becomes `v1.2.4`
   - `minor`: `v1.2.3` becomes `v1.3.0`
   - `major`: `v1.2.3` becomes `v2.0.0`
6. Leave **version** empty to use the bump, or enter an exact version such as `v1.2.3` or `v1.3.0-rc.1`.
7. Leave **dry_run** off to publish, or turn it on to test the full build and packaging without creating a tag or release.
8. Click **Run workflow**.

The workflow then:
- Resolves the next version from the latest stable `vX.Y.Z` tag, or uses the version you entered.
- Rejects an existing tag that points to a different commit.
- Runs `go vet ./...` and the full `go test ./...` suite.
- Builds all 6 binaries with the version stamped into `icm version`.
- Creates `SHA256SUMS` and verifies every checksum.
- Generates Homebrew, Scoop, and winget manifests with `tools/packagegen`.
- Creates the `vX.Y.Z` git tag if it does not exist.
- Creates or updates the GitHub Release with all 6 binaries and `SHA256SUMS`, and generates release notes.
- If the `PACKAGE_REPO_TOKEN` secret is set, pushes the Homebrew formula to `Akashdeep-Patra/homebrew-tap` and the Scoop manifest to `Akashdeep-Patra/scoop-bucket`.

## Package managers

- Homebrew: `brew install Akashdeep-Patra/tap/icm` (macOS and Linux). The formula lives in `Akashdeep-Patra/homebrew-tap` as `icm.rb`.
- Scoop: `scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket` then `scoop install icm` (Windows). The manifest lives in `bucket/icm.json`.
- winget: manifests are generated in the release artifacts under the `package-manifests` artifact and can be submitted to `microsoft/winget-pkgs`.
- Go: `go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest`.

To enable automatic tap and bucket updates, add a repository secret named `PACKAGE_REPO_TOKEN`. It needs write access to `Akashdeep-Patra/homebrew-tap` and `Akashdeep-Patra/scoop-bucket`. Without it, the release still works and the manifest artifact is available for manual updates.

To update the tap or bucket by hand, generate the files and copy them:

```bash
go run ./tools/packagegen -version 1.2.0 -sums SHA256SUMS -out dist/packages
```

If no version tag exists yet, the bump starts from `v0.0.0`. Use `major` for `v1.0.0`, or enter `v1.0.0` in the version field.

## Other release trigger: tag push

You can still release from Git:

```bash
git tag -a v1.2.3 -m "v1.2.3"
git push origin v1.2.3
```

Pushing a `v*` tag runs the same test, build, checksum, and release steps. The tag must match `vMAJOR.MINOR.PATCH` with an optional prerelease or build suffix.

## Re-running and updating a release

- Re-running a failed workflow uses the same commit and tag.
- Running the workflow again for an existing tag at the same commit updates the release assets with `--clobber`.
- A tag that points to a different commit is rejected. Delete the wrong tag and release first, or use a new version.

## VS Code extension releases

The extension lives in `editors/vscode/`. It publishes to the Visual Studio Marketplace and Open VSX. Open VSX also feeds Cursor, Windsurf (Devin Desktop), VSCodium, Kiro, Trae, Positron, Gitpod, and Theia. Those editors need no separate publish.

### Independent versioning

The CLI and the extension have separate versions and separate tags:

- CLI releases use `vX.Y.Z` tags and the `release` workflow.
- Extension releases use `extension-vX.Y.Z` tags, the `version` in `editors/vscode/package.json`, and the `extension-publish` workflow.
- The version numbers do not need to match. For example, CLI `v1.5.0` ships with extension `0.4.0`.
- A `v*` tag does not start the extension workflow. An `extension-v*` tag does not start the CLI workflow.
- An extension tag push creates a GitHub Release named `extension-vX.Y.Z` with the seven VSIX files attached. The CLI release keeps its own `vX.Y.Z` GitHub Release.

### One-time setup

1. Visual Studio Marketplace: the publisher ID `AkashdeepPatra` exists (`https://marketplace.visualstudio.com/publishers/AkashdeepPatra`). It must match `publisher` in `editors/vscode/package.json` exactly.
2. Open VSX: create an eclipse.org account with your GitHub username, sign in at https://open-vsx.org, accept the Publisher Agreement, generate a token at https://open-vsx.org/user-settings/tokens, then claim the namespace:

   ```bash
   cd editors/vscode
   npx ovsx create-namespace AkashdeepPatra
   ```

   Set `OVSX_PAT` in the shell first.
3. CI auth: add repository secrets `VSCE_PAT` and `OVSX_PAT`, or configure trusted publishing:
   - Marketplace: publisher page, **Trusted Publishing**, policy for repository `Akashdeep-Patra/icm-agent-memory` and workflow `extension-publish.yml`.
   - Open VSX: **Settings**, **Trusted Publishers**, for namespace `AkashdeepPatra`. The first release of an extension still needs `OVSX_PAT`.

### Publish with GitHub Actions

1. Update the compatibility table in [Project Management](docs/project-management.md#compatibility) and any docs for the new version.
2. Bump `version` in `editors/vscode/package.json` and `editors/vscode/package-lock.json` to a plain `x.y.z` value, update `editors/vscode/CHANGELOG.md`, and merge it to `main`.
3. Run the extension checks locally: `npm run typecheck`, `npm test`, `npm run test:vscode`, `npm run test:e2e:ui`, and `npm run test:perf` in `editors/vscode/`.
4. Push a tag from that commit: `git tag extension-v0.4.0 && git push origin extension-v0.4.0`. The tag push publishes to both registries and creates the GitHub Release with the VSIX files. The workflow fails when the tag does not match the version in `editors/vscode/package.json`.
5. Verify the GitHub Release assets (7 VSIX files), the Marketplace listing, and the Open VSX listing for all seven variants.
6. You can also use **Run workflow** on **extension-publish** with `registry=all`. That path publishes but does not create a tag or a GitHub Release. Set `dry_run` to `true` first to check the commands.

The workflow runs typecheck and tests, builds the six CLI binaries, packages the general VSIX and six platform VSIX files, then publishes the general package first and the platform packages after it.

### Publish locally

```bash
cd editors/vscode
npm run package:all
VSCE_PAT=<token> npm run publish:marketplace
OVSX_PAT=<token> npm run publish:openvsx
```

`npm run publish:dry` prints the exact commands without uploading. `npm run publish:all` publishes to both registries.

### Extension publish rules

- Update the compatibility table in [Project Management](docs/project-management.md#compatibility) with the new extension version and CLI version.
- A published version cannot be reused. Bump the version for every publish.
- The Marketplace rejects semver pre-release suffixes. Use `x.y.z`, or `x.y.z` with the `--pre-release` flag for preview builds.
- Send the general VSIX before the platform VSIX files for the same version. `scripts/publish.mjs` enforces this order.
- Listing metadata lives in `editors/vscode/package.json` and `editors/vscode/README.md`. The icon is `editors/vscode/media/icon.png`. Screenshots live in `docs/assets/extension-*.png` and are linked with absolute raw GitHub URLs in the extension README so both registries show them.
- CLI release checklists and the extension release checklist are in [Project Management](docs/project-management.md#release-checklists).

## Why not GitHub Pages?

GitHub Pages only serves static files. It cannot run tests, build binaries, create git tags, or upload GitHub Release assets. GitHub Actions gives you the **Run workflow** button and runs the full release pipeline. No Node.js setup is needed in this repo; the workflow uses GitHub's hosted actions, which now run on Node.js 24.

## Dry run

Use **dry_run** in the release workflow to verify:
- version resolution and checks
- tests and vet
- all 6 cross-compiled binaries
- checksum creation and verification
- upload of the packaged `release-assets` artifact

A dry run does not create a tag or GitHub Release. The `publish release` job is skipped.

## Versioning

- The tag sets the version: `v1.2.3` gives `icm version` output `icm 1.2.3`.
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

## CI on main

`.github/workflows/ci.yml` runs on every push to `main`, every pull request to `main`, and manual dispatch.

It runs:
- On Ubuntu, macOS, and Windows: `gofmt` check, `go vet ./...`, and `go test -coverprofile=coverage.out ./...` (the Ubuntu run uploads the coverage file)
- A separate Ubuntu job runs `go test -race ./...`
- Cross-compiles all 6 binaries (`darwin`/`linux`/`windows` on `amd64` and `arm64`)
- Uploads the binaries as build artifacts (no release is published)

See [TESTING.md](TESTING.md) for the test layers and how to run tests locally.

## Rollback

Delete the GitHub Release and the tag, fix the problem on `main`, and run the release workflow with a new patch version. For example, if `v1.2.3` is bad, delete it and release `v1.2.4`.
