# FAQ

### Do I need Python or Graphify?

No. The `icm` binary is self-contained. Python and Graphify are only needed for the legacy clone + scripts workflow or the optional graph refresh.

### Does it work offline?

Yes. The binary makes no network requests. It only reads environment variables, local files, and local process names.

### Where is my memory stored?

Inside the repository:

- Lessons: `graphify-out/memory/LESSONS.md`
- Stage context: `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`

### Is memory shared across repositories?

No. Each repository has its own files. To share across machines or teammates, commit the files to git or copy them. To use multiple repos, run `icm init` in each one.

### How many lessons are kept?

The lesson file is capped at 100 lines: two header lines plus the latest 98 entries. Older entries are dropped when new ones are added.

### Can I edit `LESSONS.md` by hand?

Yes. It is a plain Markdown file. You can delete, edit, or reorder lines. Keep the header lines if you want the standard format.

### What happens if I save the same lesson twice?

An exact duplicate line with the same timestamp is skipped. A lesson saved at a different second gets a new timestamp and is added.

### Can two agents save lessons at the same time?

The file is plain text without locking. Two simultaneous writes could race and lose one update. In practice, saves are rare and quick. If you need strict concurrency control, save lessons at the end of a task or use a merge step.

### Does `icm init` overwrite my files?

No. It only creates missing files. Existing rule files, stage files, and lessons are left untouched.

### What does `icm clean` delete?

Only `__pycache__/`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, `.graphify_learning.json.bak`, and empty directories inside the repo. It skips `.git` and refuses `/` and your home directory.

### Why did my empty folder disappear?

`clean` removes empty directories. Add a `.gitkeep` or any file to keep a folder.

### Does it work on Windows?

Yes, with the binary. Download `icm-windows-amd64.exe` or `icm-windows-arm64.exe`, rename to `icm.exe`, and add it to PATH. The legacy bash scripts need WSL or Git Bash.

### Does it require an MCP server?

No. Agents read rule files and run CLI commands. This works even when MCP is unavailable.

### Which agents are supported?

Claude Code, Cursor, Codex, Gemini CLI, and any agent that reads `AGENTS.md` or can run shell commands. See [Agent Overview](agents/README.md).

### How does harness detection work?

It checks known environment variables, then parent process names, and falls back to `unknown`. It is a best-effort hint and never blocks work.

### Can I use my own harness rule file?

Yes. `AGENTS.md` is the portable rule file. Add `AGENTS.md` to your agent's instructions or paste its content.

### How do I disable Graphify?

Set `ICM_SKIP_GRAPHIFY=1` before running commands:

```bash
export ICM_SKIP_GRAPHIFY=1
```

### How do I upgrade?

Download the new release binary and replace the old one, run `go install ...@latest`, or `git pull` for the clone workflow. See [Installation](installation.md).

### How do I uninstall?

Remove the binary, the files created in your repos, the optional git hook, and the optional Claude skill file. See [Installation](installation.md).

### Is there a hosted or global cloud memory?

No. The project is local-first and per-repository. There is no server, account, or telemetry.

### What license is used?

MIT. See [LICENSE](../LICENSE).

### Is it production ready?

It is a small, tested CLI with unit, integration, and fuzz tests, used locally and in CI. Review the guardrails and test it in your workflow before rolling it out broadly.
