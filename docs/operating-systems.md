# Operating Systems

The `icm` binary is static and cross-compiled for macOS, Linux, and Windows on `amd64` and `arm64`. Commands are the same everywhere; only shell syntax and PATH setup differ.

| OS | Architectures | Extra runtime needed | Graph engine |
|----|---------------|----------------------|--------------|
| macOS | Intel (`amd64`), Apple Silicon (`arm64`) | No | Yes |
| Linux | x86_64 (`amd64`), arm64 (`arm64`) | No | Yes |
| Windows | x86_64 (`amd64`), arm64 (`arm64`) | No | Yes |
| WSL | Linux binary | No | Yes |
| Containers | Linux binary | No | Yes |
| CI runners | OS binary or `go install` | No | Yes |

## macOS

- Apple Silicon: `icm-darwin-arm64`. Intel: `icm-darwin-amd64`.
- Install to `/usr/local/bin` (system-wide) or `~/.local/bin` (per user).
- Unsigned binaries may trigger Gatekeeper. Allow the binary in System Settings, or build from source.
- To add `~/.local/bin` to PATH, edit `~/.zshrc` or `~/.bashrc` yourself; `icm` never edits shell profiles:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

## Linux

- x86_64: `icm-linux-amd64`. arm64: `icm-linux-arm64`.
- The binary is static (`CGO_ENABLED=0`), so it works on glibc and musl systems such as Alpine.
- Common folders: `~/.local/bin`, `/usr/local/bin`. Run `chmod +x` on the downloaded file first.

For containers, copy the Linux binary into your image and put it on PATH. There are no runtime libraries to install:

```bash
docker run --rm -v "$PWD:/work" -w /work your-base-image-with-icm icm doctor
```

## Windows

The binary runs natively without WSL or extra runtimes.

1. Download `icm-windows-amd64.exe` or `icm-windows-arm64.exe`.
2. Rename it to `icm.exe`.
3. Put it in a folder on PATH, for example `%USERPROFILE%\.local\bin`.
4. Open a new terminal and check:

```powershell
icm version
cd C:\path\to\your-project
icm init --harness auto
icm graph update .
icm doctor
```

Add the folder to your user PATH in PowerShell:

```powershell
[Environment]::SetEnvironmentVariable(
  "Path",
  [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:USERPROFILE\.local\bin",
  "User"
)
```

Close and reopen the terminal after the change.

Notes:

- `icm` finds the project root by walking up to the folder that holds `icm\`.
- The home directory comes from `USERPROFILE`. `clean` refuses the Windows volume root and your home directory.
- `hook install` works in Git repositories. Git for Windows runs hooks with its bundled shell; make sure `icm` is on PATH for that shell.
- `.DS_Store` is in the default cleanup patterns on every OS and is harmless on Windows. Configure `cleanup.patterns` to change the selected artifacts.
- The graph engine uses only the Go standard library and works from PowerShell, Command Prompt, and CI.

## WSL

Use the Linux binary inside WSL.

```bash
uname -m        # x86_64 -> icm-linux-amd64; aarch64 -> icm-linux-arm64
```

Repos under `/mnt/c/...` are slower from the Windows drive mount. Keep repos in the WSL filesystem (`~/...`) for better speed.

## Containers and CI

Mount or copy the single binary; nothing else is required:

```bash
-v /host/bin/icm:/usr/local/bin/icm:ro
```

Initialize inside the container or CI job:

```bash
icm init --harness agents
icm session
icm graph update . --no-viz
icm remember "Build passed on Linux" 04-testing
```

To install in CI:

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
```

`icm` needs no other tools, including for graph commands.

## Line endings

The binary writes `\n` line endings. Git on Windows may convert text files when `core.autocrlf=true`; lesson and rule parsing still works because the tool reads lines, not fixed byte offsets.

## File locations

| Item | Location |
|------|----------|
| Stage context | `<repo>/icm/01-problem` ... `<repo>/icm/05-reflection` |
| Lessons | `<repo>/graphify-out/memory/LESSONS.md` |
| Work memory | `<repo>/graphify-out/memory/RESULTS.md`, `REFLECTIONS.md` |
| Graph outputs | `<repo>/graphify-out/graph.json`, `GRAPH_REPORT.md`, `graph.html` |
| Rule files | `<repo>/AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.cursor/rules/icm-agent-memory.mdc` |
| Claude skill (optional) | `~/.claude/skills/icm-guide/SKILL.md` |
| Git hook (optional) | `<repo>/.git/hooks/post-commit` |

No system service, registry key, or global agent configuration is created.
