# FAQ

### Do I need an external runtime or graph tool?

No. The `icm` binary is self-contained and includes the Go graph engine. It has no runtime dependencies.

### Does it work offline?

Yes. Core commands and all graph commands run locally with no network requests. `icm graph clone` uses `git` only when you run it explicitly.

### Where is my memory stored?

Inside the repository:

- Lessons: `graphify-out/memory/LESSONS.md`
- Work results and reflections: `graphify-out/memory/RESULTS.md`, `REFLECTIONS.md`
- Stage context: `icm/01-problem/CONTEXT.md` through `icm/05-reflection/CONTEXT.md`
- Graph: `graphify-out/graph.json`, `GRAPH_REPORT.md`, `graph.html`

### Is memory shared across repositories?

No. Each repository has its own files. Commit or copy them to share across machines or teammates. Run `icm init` in each repo, or combine graphs locally with `icm graph merge-graphs` or `icm graph global`.

### How do I see the graph?

Run `icm graph update .` and open `graphify-out/graph.html` in a browser. For a live dashboard, run `icm graph serve .` and open `http://127.0.0.1:8765`. You can also use `icm graph query`, `explain`, `path`, `affected`, `god-nodes`, and `tree`.

### What can I export?

`icm graph export` supports `html`, `callflow-html`, `svg`, `graphml`, `neo4j`, `falkordb`, `wiki`, `obsidian`, and `json`.

### Why does `icm graph query` exit with code 4?

Exit code `4` means the command ran correctly but found no match. Try a shorter term, check `icm graph status`, or rebuild with `icm graph update .`.

### How many lessons are kept?

The file is capped at 100 lines: two header lines plus the latest 98 entries. Older entries drop as new ones are added.

### Can I edit `LESSONS.md` by hand?

Yes. It is plain Markdown. Delete, edit, or reorder lines; keep the header lines for the standard format.

### What happens if I save the same lesson twice?

An exact duplicate line with the same timestamp is skipped. A lesson saved at a different second gets a new timestamp and is added. Automatic mode skips duplicates even with different timestamps.

### Can two agents save lessons at the same time?

The file is plain text without locking. Two simultaneous writes could race and lose one update. Saves are rare and quick; save at the end of a task or merge afterward if you need strict control.

### Does `icm init` overwrite my files?

No. It only creates missing files. Existing rule files, stage files, `auto.json`, and lessons stay untouched.

### What does `icm clean` delete?

Only `__pycache__/`, `*.pyc`, `*.pyo`, `*.bak`, `.DS_Store`, and empty directories inside the repo. It skips `.git` and refuses `/`, the Windows root, and your home directory.

### Why did my empty folder disappear?

`clean` removes empty directories. Add a `.gitkeep` or any file to keep a folder.

### Does it work on Windows?

Yes. Download `icm-windows-amd64.exe` or `icm-windows-arm64.exe`, rename it to `icm.exe`, and add it to PATH. Memory, cleanup, and graph commands all work natively.

### Does it require an MCP server?

No. Agents read rule files and run CLI commands. This works even when MCP is unavailable.

### Which agents are supported?

Claude Code, Cursor, Codex, Gemini CLI, and any agent that reads `AGENTS.md` or runs shell commands. See [Agent Overview](agents/README.md).

### How does agent detection work?

It checks known environment variables, then parent process names, and falls back to `unknown`. It is a best-effort hint and never blocks work.

### Can I use my own agent instructions?

Yes. `AGENTS.md` is the portable rule file. Add it to your agent's instructions or paste its content.

### How do I disable automatic graph refresh?

```bash
export ICM_SKIP_GRAPH=1
```

This skips the refresh after `icm remember`. Explicit `icm graph` commands still work.

### Is there a hosted or cloud memory?

No. The project is local-first and per-repository. There is no server, account, or telemetry.

### Is it production ready?

It is a small, tested CLI with unit, integration, fuzz, and cross-platform CI checks. Review the guardrails and test it in your workflow before rolling it out broadly.

### What license is used?

MIT. See [LICENSE](../LICENSE).
