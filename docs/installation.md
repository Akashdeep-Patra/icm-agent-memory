# Installation

Install `icm` with a package manager, the curl installer, a release binary, `go install`, or a source build. Every install includes the built-in graph engine.

If you install the **ICM Agent Memory** VS Code extension on a machine without `icm`, open a trusted project folder. The extension asks once per workspace to install the CLI and set up the repository. It downloads the CLI from GitHub Releases, verifies `SHA256SUMS`, and installs it in the extension storage folder. Choose **Install CLI Only** to skip repository setup. The general VSIX does this; platform VSIX files already include the CLI.

## Package managers

| Method | Platform | Install | Upgrade | Remove |
|--------|----------|---------|---------|--------|
| Homebrew | macOS, Linux | `brew install Akashdeep-Patra/tap/icm` | `brew update && brew upgrade icm` | `brew uninstall icm` |
| Scoop | Windows | `scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket && scoop install icm` | `scoop update icm` | `scoop uninstall icm` |
| winget | Windows | `winget install --id AkashdeepPatra.IcmAgentMemory` | `winget upgrade AkashdeepPatra.IcmAgentMemory` | `winget uninstall AkashdeepPatra.IcmAgentMemory` |

The winget package waits for acceptance of [winget-pkgs PR #510049](https://github.com/microsoft/winget-pkgs/pull/510049). The command works after the PR is merged. The package uses winget manifest schema `1.28.0` and lists the [privacy policy](../PRIVACY.md).

## Curl installer

The installer detects macOS or Linux and `amd64` or `arm64`, finds the newest stable CLI release (`vX.Y.Z` tag), downloads the matching binary and `SHA256SUMS`, verifies the checksum, and installs `icm` to `~/.local/bin`. Extension releases use `extension-vX.Y.Z` tags, so the installer reads the release list and skips them:

```bash
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh
```

Set a specific release or folder with environment variables:

```bash
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | ICM_VERSION=v1.2.1 ICM_INSTALL_DIR="$HOME/bin" sh
```

The installer supports macOS and Linux only. It never edits your shell profile; add `~/.local/bin` to your PATH yourself if needed. See [Operating Systems](operating-systems.md).

## Release binaries

Each GitHub Release publishes six static binaries and a checksum file:

| Asset | OS | Architecture |
|-------|----|--------------|
| `icm-darwin-amd64` | macOS | Intel (x86_64) |
| `icm-darwin-arm64` | macOS | Apple Silicon |
| `icm-linux-amd64` | Linux | x86_64 |
| `icm-linux-arm64` | Linux | aarch64 / arm64 |
| `icm-windows-amd64.exe` | Windows | x86_64 |
| `icm-windows-arm64.exe` | Windows | arm64 |
| `SHA256SUMS` | All | Checksums for the binaries above |

The repository publishes both CLI releases (`vX.Y.Z` tags, with the six binaries) and VS Code extension releases (`extension-vX.Y.Z` tags, with VSIX files). The GitHub `latest` release can be an extension release, so always download CLI binaries from a `vX.Y.Z` tag. Download from the [Releases page](https://github.com/Akashdeep-Patra/icm-agent-memory/releases) and pick the newest `vX.Y.Z` tag, or use it directly:

```bash
# macOS Apple Silicon, per-user install. Replace v1.4.0 with the newest CLI tag.
CLI_TAG=v1.4.0
mkdir -p "$HOME/.local/bin"
curl -fL -o "$HOME/.local/bin/icm" \
  "https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/${CLI_TAG}/icm-darwin-arm64"
curl -fLO "https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/${CLI_TAG}/SHA256SUMS"
chmod +x "$HOME/.local/bin/icm"
shasum -a 256 "$HOME/.local/bin/icm"   # compare with the matching line in SHA256SUMS
```

The curl installer above resolves the newest `vX.Y.Z` tag for you. On Windows, download `icm-windows-amd64.exe` or `icm-windows-arm64.exe` from the same `vX.Y.Z` tag, rename it to `icm.exe`, and put it in a folder on your PATH.

Verify the download on each platform:

```bash
# macOS
shasum -a 256 icm-darwin-arm64

# Linux
sha256sum icm-linux-amd64
```

```powershell
# Windows PowerShell
Get-FileHash .\icm-windows-amd64.exe -Algorithm SHA256
```

The output must match the matching line in `SHA256SUMS`.

Release binaries are not code-signed. macOS Gatekeeper or Windows SmartScreen may show a warning on first run. If you trust the release, allow it in the OS dialog, or build from source.

## Go install

Requires Go 1.26 or newer.

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
icm version
```

`go install` writes the binary to `$(go env GOPATH)/bin` (usually `~/go/bin`). Keep that folder on your PATH.

## Build from source

```bash
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
make build                      # bin/icm for this OS
make build VERSION=1.2.3        # stamp a version
make release                    # cross-compile all six binaries into dist/
```

| Target | Result |
|--------|--------|
| `make build` | `bin/icm` for the current OS |
| `make graph` | Build the local repo graph |
| `make test` | Unit and integration tests with race detector |
| `make test-short` | Unit tests only |
| `make test-cover` | Coverage profile and summary |
| `make docs-check` | Markdown links, anchors, and docs index |
| `make vet` | `go vet ./...` |
| `make release VERSION=x.y.z` | Six binaries in `dist/` |

The production binary uses only the Go standard library. Test-only dependencies (`afero`, `testify`) are not compiled into the binary.

## Upgrade

- **Homebrew**: `brew update && brew upgrade icm`
- **Scoop**: `scoop update icm`
- **winget**: `winget upgrade AkashdeepPatra.IcmAgentMemory`
- **Curl installer**: run the installer again
- **Release binary**: download the new asset and replace the old binary
- **Go**: run `go install ...@latest` again
- **Source**: `git pull`, then `make build`

To check for a newer stable CLI release first, run `icm check-update` (add `--json` for machine-readable output). Run `icm doctor` after upgrading. `icm init` never overwrites existing repo files, so lessons and edited rule files stay in place. Regenerate graph files with `icm graph update .`.

## Uninstall

1. Remove the `icm` binary from your PATH.
2. In each initialized repo, remove the files you added:
   - `icm/`
   - `graphify-out/memory/LESSONS.md`, `RESULTS.md`, `REFLECTIONS.md`
   - `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`
   - `.cursor/rules/icm-agent-memory.mdc`
3. Remove the git hook: `icm hook uninstall`.
4. Remove the Claude skill if installed: delete `~/.claude/skills/icm-guide/SKILL.md`.
5. Delete other generated files under `graphify-out/` if you do not need them.

The tool creates no global config, shell profile edits, system services, or registry keys.
