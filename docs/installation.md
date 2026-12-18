# Installation

You can install `icm` with Homebrew, Scoop, winget, the curl installer, as a static binary, with `go install`, or from source. Every install includes the built-in graph engine.

## Install with Homebrew

Homebrew works on macOS and Linux:

```bash
brew install Akashdeep-Patra/tap/icm
```

Upgrade with `brew update && brew upgrade icm`. Remove with `brew uninstall icm`.

## Install with Scoop

Scoop works on Windows:

```powershell
scoop bucket add icm https://github.com/Akashdeep-Patra/scoop-bucket
scoop install icm
```

Upgrade with `scoop update icm`. Remove with `scoop uninstall icm`.

## Install with winget

winget works on Windows. The package waits for acceptance of the [winget-pkgs PR #510049](https://github.com/microsoft/winget-pkgs/pull/510049):

```powershell
winget install --id AkashdeepPatra.IcmAgentMemory
```

Upgrade with `winget upgrade AkashdeepPatra.IcmAgentMemory`. Remove with `winget uninstall AkashdeepPatra.IcmAgentMemory`.

## Install with curl

The installer detects macOS or Linux and `amd64` or `arm64`, downloads the matching binary and `SHA256SUMS` from GitHub Releases, verifies the SHA-256 checksum, and installs `icm` to `~/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | sh
```

Choose a specific release or install folder with environment variables:

```bash
curl -fsSL https://raw.githubusercontent.com/Akashdeep-Patra/icm-agent-memory/main/install.sh | ICM_VERSION=v1.2.0 ICM_INSTALL_DIR="$HOME/bin" sh
```

The installer supports macOS and Linux. On Windows, download the `.exe` asset below. The installer never edits your shell profile; add `~/.local/bin` to your PATH yourself if needed.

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
| `SHA256SUMS` | All | SHA-256 checksums for the binaries above |

Download the file for your system from the GitHub Releases page:

```text
https://github.com/Akashdeep-Patra/icm-agent-memory/releases
```

Example for Linux x86_64:

```bash
TAG=v1.2.0   # replace with the release you want
curl -fLO "https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/${TAG}/icm-linux-amd64"
curl -fLO "https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/${TAG}/SHA256SUMS"
chmod +x icm-linux-amd64
sudo mv icm-linux-amd64 /usr/local/bin/icm
```

Example for macOS Apple Silicon without `sudo`:

```bash
mkdir -p "$HOME/.local/bin"
curl -fL -o "$HOME/.local/bin/icm" \
  "https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/${TAG}/icm-darwin-arm64"
chmod +x "$HOME/.local/bin/icm"
icm version
```

If `~/.local/bin` is not on your PATH, add it in your shell profile. The tool never edits shell profiles for you. See [Operating Systems](operating-systems.md).

For Windows, download `icm-windows-amd64.exe` or `icm-windows-arm64.exe`, rename it to `icm.exe`, and put it in a folder on your PATH.

### Verify checksums

Download `SHA256SUMS` with the binary and compare the hash.

macOS:

```bash
shasum -a 256 icm-darwin-arm64
```

Linux:

```bash
sha256sum icm-linux-amd64
```

Windows PowerShell:

```powershell
Get-FileHash .\icm-windows-amd64.exe -Algorithm SHA256
```

The output must match the matching line in `SHA256SUMS`.

### About code signing

Release binaries are not code-signed. macOS Gatekeeper and Windows SmartScreen may show a warning on first run. If you trust the release, allow it in the OS dialog, or build from source with `make build`.

## Install with Go

Requires Go 1.26 or newer.

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

`go install` places the binary in `$(go env GOPATH)/bin` (usually `~/go/bin`). Make sure that folder is on your PATH.

The binary reports the module version from `go install`:

```bash
icm version
```

## Build from source

Requires Go 1.26 or newer.

```bash
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
make build                      # builds bin/icm for this OS
make build VERSION=1.2.3        # stamps a version
make release                    # cross-compiles all 6 binaries into dist/
```

Useful targets:

| Target | Result |
|--------|--------|
| `make build` | `bin/icm` for the current OS |
| `make graph` | Build the local repo graph with `icm graph update .` |
| `make test` | Unit and integration tests with race detector |
| `make test-short` | Unit tests only |
| `make test-cover` | Coverage profile and summary |
| `make docs-check` | Markdown links, anchors, and docs index |
| `make vet` | `go vet ./...` |
| `make release VERSION=x.y.z` | Six binaries in `dist/` |

The production binary uses only the Go standard library. Test dependencies (`afero`, `testify`) are not compiled into the binary.

## Upgrade

- **Homebrew**: `brew update && brew upgrade icm`.
- **Scoop**: `scoop update icm`.
- **winget**: `winget upgrade AkashdeepPatra.IcmAgentMemory`.
- **Release binary**: run the curl installer again, or download the new asset and replace the old binary. Run `icm doctor` after upgrading.
- **Go install**: `go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest`.
- **Source build**: `git pull`, then `make build`.

Existing repo files are not overwritten by `icm init`, so your lessons and edited rule files stay in place. Graph files are regenerated with `icm graph update .`.

## Uninstall

1. Remove the `icm` binary from your PATH.
2. In each initialized repo, remove the files you added:
   - `icm/`
   - `graphify-out/memory/LESSONS.md`
   - `graphify-out/memory/RESULTS.md` and `REFLECTIONS.md`
   - `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`
   - `.cursor/rules/icm-agent-memory.mdc`
3. If you installed the git hook: `icm hook uninstall`.
4. If you connected Claude Code and want the skill removed: delete `~/.claude/skills/icm-guide/SKILL.md`.
5. Review and delete other generated files under `graphify-out/` if you do not need them.

The tool does not create global config, shell profile edits, system services, or registry keys.
