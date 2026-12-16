# Operating Systems

The `icm` binary is static and cross-compiled for macOS, Linux, and Windows on `amd64` and `arm64`. Commands are the same on every OS. Only shell syntax and PATH setup differ.

## Support matrix

| OS | Architectures | Binary works without extra runtimes? | Built-in graph engine |
|----|---------------|---------------------------------------|-----------------------|
| macOS | Intel (`amd64`), Apple Silicon (`arm64`) | Yes | Yes |
| Linux | x86_64 (`amd64`), arm64 (`arm64`) | Yes | Yes |
| Windows | x86_64 (`amd64`), arm64 (`arm64`) | Yes | Yes |
| WSL | Linux binary | Yes | Yes |
| Containers | Linux binary inside the image | Yes | Yes |
| CI runners | OS-specific binary or `go install` | Yes | Yes |

## macOS

- Apple Silicon: use `icm-darwin-arm64`.
- Intel: use `icm-darwin-amd64`.
- Install to `/usr/local/bin` (system-wide) or `~/.local/bin` (per user).
- Unsigned binaries may trigger Gatekeeper. Allow the binary in System Settings, or build from source.
- `clean` resolves symlinks before comparing paths. A symlink to `/` or your home folder is still refused.

If you use zsh (default on modern macOS) or bash, add your install folder once if needed:

```bash
# Add this to ~/.zshrc or ~/.bashrc yourself; icm never edits shell profiles.
export PATH="$HOME/.local/bin:$PATH"
```

## Linux

- x86_64: use `icm-linux-amd64`.
- arm64 (for example Raspberry Pi 4/5 64-bit or ARM servers): use `icm-linux-arm64`.
- The binary is static (`CGO_ENABLED=0`), so it works on glibc and musl distributions such as Alpine.
- Common install locations: `~/.local/bin`, `/usr/local/bin`.
- `chmod +x` the downloaded file before moving it.

Docker example:

```bash
docker run --rm -v "$PWD:/work" -w /work your-base-image-with-icm icm doctor
```

Copy the Linux binary into your image and add it to `PATH`. There are no runtime libraries to install.

## Windows

The binary works without WSL or extra runtimes.

1. Download `icm-windows-amd64.exe` (or `icm-windows-arm64.exe`).
2. Rename it to `icm.exe`.
3. Put it in a folder on your `PATH`, for example `C:\Tools\icm` or `%USERPROFILE%\.local\bin`.
4. Open a new terminal and run:

```powershell
icm version
cd C:\path\to\your-project
icm init --harness auto
icm graph update .
icm doctor
icm session
icm remember "Pin dependencies before release" 05-reflection
icm clean
```

PATH setup (PowerShell, user-level):

```powershell
[Environment]::SetEnvironmentVariable(
  "Path",
  [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:USERPROFILE\.local\bin",
  "User"
)
```

Close and reopen the terminal after changing PATH.

Notes:

- `icm` finds the project root by walking up from the current folder to the folder that holds `icm\`.
- The home directory comes from `USERPROFILE` on Windows. `clean` refuses the Windows volume root and your home directory.
- `hook install` works in Git repositories. Git for Windows runs `post-commit` hooks with its bundled shell; make sure `icm` is on PATH for that shell.
- `.DS_Store` cleanup runs on every OS, but is harmless on Windows.
- The graph engine uses only the Go standard library, so `icm graph` commands work from PowerShell, Command Prompt, and CI.

## WSL

Use the Linux binary inside WSL.

```bash
uname -m        # x86_64 -> icm-linux-amd64; aarch64 -> icm-linux-arm64
```

If you edit repos under `/mnt/c/...`, expect slower file operations from the Windows drive mount. Repos inside the WSL filesystem (`~/...`) are faster.

## Containers and remote machines

The binary is a single file with no shared-library dependencies. Copy it into the image or mount it read-only:

```bash
-v /host/bin/icm:/usr/local/bin/icm:ro
```

Initialize the repository inside the container if the project is container-only:

```bash
icm init --harness agents
icm session
icm graph update . --no-viz
```

## CI runners

Headless agents and CI jobs can use the same commands:

```bash
icm init --harness agents
icm session
icm graph update . --no-viz
icm remember "Build passed on Linux" 04-testing
```

Download the release binary in your CI step, or install with Go:

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

`PATH` may be small in CI. That is fine: `icm` needs nothing else, including for graph commands.

## Line endings

The binary writes files with `\n` line endings. Git on Windows may convert text files if `core.autocrlf=true`; lesson and rule parsing still works because the tool reads lines, not fixed byte offsets. If you share lessons across OSes, a `.gitattributes` entry is optional.

## File locations

| Item | Location |
|------|----------|
| Stage context | `<repo>/icm/01-problem` ... `<repo>/icm/05-reflection` |
| Lessons | `<repo>/graphify-out/memory/LESSONS.md` |
| Work results and reflections | `<repo>/graphify-out/memory/RESULTS.md`, `REFLECTIONS.md` |
| Graph outputs | `<repo>/graphify-out/graph.json`, `GRAPH_REPORT.md`, `graph.html` |
| Rule files | `<repo>/AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.cursor/rules/icm-agent-memory.mdc` |
| Claude skill (optional) | `~/.claude/skills/icm-guide/SKILL.md` |
| Git cleanup hook (optional) | `<repo>/.git/hooks/post-commit` |

No system service, registry key, or global agent configuration is created.
