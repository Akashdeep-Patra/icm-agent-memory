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

`memory.max_lines` in `icm/auto.json` sets the total line cap, including the two header lines. The default is 100 lines. Values `1` and `2` become `3`; values above `100` and values `0` or less become `100`. Both `icm remember` and `icm auto run` use this cap. When trimmed, the file keeps the first two lines and selects `max_lines - 2` lesson lines. A deterministic local rule score picks them: `[pinned]` adds 1000, and important phrases such as `must`, `never`, `security`, `migration`, and `rollback` add 10 each. Equal scores keep newer lessons. Use `icm remember --pin` to mark an important lesson. Selected lessons stay in their original order. Other lines, including the `icm init` placeholder, drop on the first trim.

### Can I edit `LESSONS.md` by hand?

Yes. It is plain Markdown. Delete, edit, or reorder lines; keep the header lines for the standard format.

### What happens if I save the same lesson twice?

Manual `icm remember` skips only an identical formatted line (same timestamp, stage, and text). The same lesson saved at a different second gets a new timestamp and is added. Automatic mode compares lesson text only and skips existing text even with a different timestamp or stage; duplicate text within one commit message is ignored silently.

### Can two agents save lessons at the same time?

Automatic runs take `graphify-out/auto.lock`, so two automatic runs cannot overlap. Every lesson writer (`icm remember`, `icm guide`, and `icm auto run`) also takes `graphify-out/memory/LESSONS.lock` around the read, trim, and write. Manual saves wait briefly for that lock, so concurrent saves serialize instead of overwriting each other. `icm init` also takes the lock when it creates the placeholder file. A lock whose owner is dead or older than 10 minutes is reclaimed automatically.

### Does `icm init` overwrite my files?

No. It only creates missing files. Existing rule files, stage files, `auto.json`, lessons, and an existing Claude skill file stay untouched. If the current folder or a parent already has ICM stage files or `ICM_RULES.md`, `init` exits without creating files, so run it from the existing repo root. Use `--force` only to add missing files to an initialized repo.

### What does `icm clean` delete?

It deletes only what `cleanup.patterns` in `icm/auto.json` selects inside the repo, plus empty directories when `remove_empty_dirs` is true. If config is missing, or `patterns` is absent or empty (`[]`), the defaults are `__pycache__`, `*.pyc`, `*.pyo`, `*.bak`, and `.DS_Store`. When `cleanup.enabled` is false, `icm clean` prints `cleanup: disabled (cleanup.enabled=false)` and removes nothing. It skips `.git`, protects memory/audit/lock paths, skips tracked files when `git` works (a failure inside a repo exits `1`), and refuses `/`, the Windows root, and your home directory.

### Why did my empty folder disappear?

`clean` removes empty directories when `cleanup.remove_empty_dirs` is true (the default). Add a `.gitkeep` or any file to keep a folder, or set `remove_empty_dirs` to `false`.

### Does it work on Windows?

Yes. Download `icm-windows-amd64.exe` or `icm-windows-arm64.exe`, rename it to `icm.exe`, and add it to PATH. Memory, cleanup, and graph commands all work natively.

### Does it require an MCP server?

No. Agents read rule files and run CLI commands. This works even when MCP is unavailable. If you want MCP, `icm mcp` is an optional local stdio server with `recall_lessons`, `remember_lesson`, and `graph_query` tools. It makes no network calls.

### Which agents are supported?

Claude Code, Cursor, Codex, Gemini CLI, VS Code, and any agent that reads `AGENTS.md` or runs shell commands. See [Agent Overview](agents/README.md).

### How does agent detection work?

It checks known environment variables, then parent process names, and falls back to `unknown`. It is a best-effort hint and never blocks work.

### Can I use my own agent instructions?

Yes. `AGENTS.md` is the portable rule file. Add it to your agent's instructions or paste its content.

### How do I disable automatic graph refresh?

```bash
export ICM_SKIP_GRAPH=1
```

This skips the automatic `graph.json` refresh in `icm remember`, `icm guide`, and `icm auto run`. Explicit `icm graph` commands still work.

### Is there a hosted or cloud memory?

No. The project is local-first and per-repository. There is no server, account, or telemetry.

### Is it production ready?

It is a small, tested CLI with unit, integration, fuzz, and cross-platform CI checks. Review the guardrails and test it in your workflow before rolling it out broadly.

### What license is used?

MIT. See [LICENSE](../LICENSE).
