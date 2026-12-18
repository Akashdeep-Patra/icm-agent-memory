# FAQ

### Do I need an external runtime or graph tool?

No. The `icm` binary is self-contained and includes the built-in Go graph engine. It has no runtime dependencies.

### Does it work offline?

Yes. Core commands and all graph extraction, clustering, visualization, and export commands run locally with no network requests. `icm graph clone` uses git only when you run it explicitly.

### Where is my memory stored?

Inside the repository:

- Lessons: `graphify-out/memory/LESSONS.md`
- Work results and reflections: `graphify-out/memory/RESULTS.md`, `REFLECTIONS.md`
- Stage context: `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`
- Graph: `graphify-out/graph.json`, `GRAPH_REPORT.md`, `graph.html`

### Is memory shared across repositories?

No. Each repository has its own files. To share across machines or teammates, commit the files to git or copy them. To use multiple repos, run `icm init` in each one. To combine graphs locally, use `icm graph merge-graphs` or `icm graph global`.

### How do I see the graph?

Run `icm graph update .` and open `graphify-out/graph.html` in a browser. The page is self-contained and needs no server. For a live dashboard that rebuilds on file changes, run `icm graph serve .` and open `http://127.0.0.1:8765`. You can also use `icm graph query`, `explain`, `path`, `affected`, `god-nodes`, and `tree`.

### What can I export?

`icm graph export` supports `html`, `callflow-html`, `svg`, `graphml`, `neo4j`, `falkordb`, `wiki`, `obsidian`, and `json`.

### Why does `icm graph query` exit with code 4?

Exit code `4` means no node matched. Try a shorter term, check `icm graph status`, or rebuild with `icm graph update .`.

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

Only `__pycache__/`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, and empty directories inside the repo. It skips `.git` and refuses `/` and your home directory.

### Why did my empty folder disappear?

`clean` removes empty directories. Add a `.gitkeep` or any file to keep a folder.

### Does it work on Windows?

Yes. Download `icm-windows-amd64.exe` or `icm-windows-arm64.exe`, rename to `icm.exe`, and add it to PATH. The memory, cleanup, and graph commands all work natively.

### Does it require an MCP server?

No. Agents read rule files and run CLI commands. This works even when MCP is unavailable.

### Which agents are supported?

Claude Code, Cursor, Codex, Gemini CLI, and any agent that reads `AGENTS.md` or can run shell commands. See [Agent Overview](agents/README.md).

### How does harness detection work?

It checks known environment variables, then parent process names, and falls back to `unknown`. It is a best-effort hint and never blocks work.

### Can I use my own harness rule file?

Yes. `AGENTS.md` is the portable rule file. Add `AGENTS.md` to your agent's instructions or paste its content.

### How do I disable automatic graph refresh?

Set `ICM_SKIP_GRAPH=1` before running commands:

```bash
export ICM_SKIP_GRAPH=1
```

This only skips the refresh after `icm remember`. Explicit `icm graph` commands still work.

### How do I upgrade?

Use `brew upgrade icm`, `scoop update icm`, `go install ...@latest`, or download the new release binary. See [Installation](installation.md).

### How do I uninstall?

Remove the binary, the files created in your repos, the optional git hook, and the optional Claude skill file. See [Installation](installation.md).

### Is there a hosted or global cloud memory?

No. The project is local-first and per-repository. There is no server, account, or telemetry.

### What license is used?

MIT. See [LICENSE](../LICENSE).

### Is it production ready?

It is a small, tested CLI with unit, integration, and fuzz tests, used locally and in CI. Review the guardrails and test it in your workflow before rolling it out broadly.
