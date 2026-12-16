# Installation

You can install `icm` as a static binary, with `go install`, from source, or use the legacy clone + scripts workflow.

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
TAG=v1.0.0   # replace with the release you want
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

Requires Go 1.22 or newer.

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

`go install` places the binary in `$(go env GOPATH)/bin` (usually `~/go/bin`). Make sure that folder is on your PATH.

The binary reports the module version from `go install`:

```bash
icm version
```

## Build from source

Requires Go 1.22 or newer.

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
| `make test` | Unit and integration tests with race detector |
| `make test-short` | Unit tests only |
| `make test-cover` | Coverage profile and summary |
| `make vet` | `go vet ./...` |
| `make release VERSION=x.y.z` | Six binaries in `dist/` |

The production binary uses only the Go standard library. Test dependencies (`afero`, `testify`) are not compiled into the binary.

## Legacy clone + scripts

The shell + Python workflow is still in the repo for users who want it.

Requirements:

- bash
- Python 3
- Optional: `graphifyy` (Python 3.11.5 or newer) and the `graphify` CLI

```bash
git clone https://github.com/Akashdeep-Patra/icm-agent-memory.git
cd icm-agent-memory
./install.sh
./icm-memory.sh doctor
```

`install.sh` creates ICM folders and `LESSONS.md`, checks for Graphify, copies the Claude skill when `~/.claude` exists, and starts the background loop if the scripts are present. The wrapper `./icm-memory.sh` runs the same commands as the binary, except `init` and `version`, and needs Python 3.

The legacy scripts always operate on the repo they live in. To add memory to another project, copy the repo there or use the binary with `icm init`.

## Upgrade

- **Release binary**: download the new asset and replace the old binary. Run `icm doctor` after upgrading.
- **Go install**: `go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest`.
- **Clone**: `git pull` and run `./install.sh` again if you use the scripts.

Existing repo files are not overwritten by `icm init`, so your lessons and edited rule files stay in place.

## Uninstall

1. Remove the `icm` binary from your PATH.
2. In each initialized repo, remove the files you added:
   - `icm/`
   - `graphify-out/memory/LESSONS.md`
   - `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `SKILL.md`, `HARNESSES.md`
   - `.cursor/rules/icm-agent-memory.mdc`
3. If you installed the git hook: `icm hook uninstall` (or `./icm-memory.sh hook uninstall`).
4. If you connected Claude Code and want the skill removed: delete `~/.claude/skills/icm-guide/SKILL.md`.
5. Review and delete other generated files such as `graphify-out/` if you do not need them.

The tool does not create global config, shell profile edits, system services, or registry keys.
