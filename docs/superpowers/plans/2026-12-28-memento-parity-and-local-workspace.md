# Memento Parity and Local Workspace Plan

> **For agentic workers:** Implement this plan in the current session, milestone by milestone. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close the feature gap with Memento while keeping Markdown files as the only store. Add global and project memory scopes, richer MCP tools, handoffs, memory history and review, and a local React workspace served by `icm` on a loopback port and reused by the VS Code extension.

**Architecture:** The `icm` binary stays one static Go program with no runtime dependencies and no network calls of its own. A small standard-library HTTP server binds `127.0.0.1` and serves an embedded React single-page app plus a JSON API. Every read and write goes through the same Markdown store the CLI and MCP server use. The Markdown files stay the source of truth: a person can read, edit, diff, and commit them without the UI. History is an append-only Markdown log, not a database. The extension hosts the same web UI in a panel instead of a hand-built graph view.

**Tech Stack:** Go 1.26 standard library, `embed`, existing `cmd/icm` app struct, React + TypeScript with the existing esbuild setup in `editors/vscode`, VS Code webview API, GitHub Actions.

**Spec:** `ICM_RULES.md`, `docs/architecture.md`, `docs/concepts.md`, and the research notes on Memento below.

## Global Constraints

- Markdown and JSON files in the repo and in the user's home folder are the only storage. No database, no vector store, no background daemon, no account.
- Core commands make no network calls and need no API key. A model is never required for recall, conflicts, or history.
- The CLI stays a single static Go binary, standard library only at runtime. Front-end build tools run only at build time; built assets are committed and embedded.
- Existing files and lessons stay compatible. Old `LESSONS.md` lines must load with no edit or migration step.
- Do not break `recall_lessons`, `remember_lesson`, and `graph_query` MCP names or their current arguments.
- The local server binds `127.0.0.1` only, checks `Origin` on writes, and needs a per-run token for state-changing calls.
- Do not change the extension to write memory files directly. The extension calls the CLI or its HTTP API; the store package owns all writes.
- Follow the Paper & Clay palette and the existing docs rules (`make docs-check` must pass).
- Update `README.md`, `docs/`, `ICM_RULES.md`, and the extension CHANGELOG only when the matching milestone ships.

## What we take from Memento, and how it fits Markdown

| Memento feature | Our version | Where it lives |
|---|---|---|
| SQLite library in the home folder | Markdown library in `~/.icm/` plus repo files | `internal/memory` |
| Project and General scopes | Project scope (repo) and global scope (`~/.icm/memory/`) | Scope field per record |
| Typed memories (decision, fact, preference, failed approach) | Kind tag on each lesson line; failed approaches first class | `LESSONS.md` line tags |
| Versions, history, restore, undo | Append-only `HISTORY.md`; restore appends a new version | `graphify-out/memory/HISTORY.md` |
| Links (`supersedes`, `conflicts_with`, `depends_on`, `supports`, `related`) | Markdown table in `LINKS.md` with stable ids | `graphify-out/memory/LINKS.md` |
| Conflict review with a person deciding | Local rule-based conflict detection; review through CLI, MCP, or UI | `icm memory check`, `icm memory review` |
| Knowledge pages with citations | Generated topic pages; the Markdown records are the citations | UI `Knowledge` view, `icm knowledge` |
| Handoffs with goal, done, blockers, checks | Markdown file per handoff; agents claim and update it | `icm/handoffs/*.md` |
| Skills library and sync | Read-only inventory first; copy only with an explicit diff and confirmation | `icm skills list`, `show` |
| Sessions, commits, PRs | Git history plus `Lesson:` trailers; no transcript upload | Existing graph and auto mode |
| Desktop app, power search | Local React workspace served by `icm ui`; keyword search ranked locally | `icm ui` |
| Self-maintenance with an AI provider | Local deterministic checks only. No provider calls in core | `icm memory check`, `icm doctor` |

We do not take: AI summaries that send transcripts to a provider, a Postgres path, telemetry, or a hosted service. Optional model help can come later as an explicit, separate command that reuses the agent the user already runs.

---

## Milestone 0: Decisions and compatibility

- [ ] Write `docs/memory-format.md` with the exact line format, id rule, tag syntax, and file layout below.
- [ ] Decide and record the global folder: `~/.icm/` by default, overridden by `ICM_HOME`.
- [ ] List the three older commands that must keep working: `icm remember "text" <stage>`, `icm recall --query`, `icm mcp` with the three current tools.

### Scope rules

- A lesson saved with no flag goes to the project scope, as it does today.
- `--global` saves to the global scope. MCP tools take `scope: "project" | "global"`.
- Recall reads project first, then global, and marks each hit with its scope. `--scope global` or `--scope project` narrows it.
- Global records never carry a stage, only a kind. Stage is a project concept.
- Conflict detection compares project and global records that name the same subject, so a global preference can be flagged against a repo lesson.

### Markdown format (draft)

Project lessons keep the current shape. New optional tags sit in square brackets in a fixed order after the stage:

```text
- [2026-12-16 10:30:00] [03-implementation] [id:m7k2a1] [kind:decision] [pin] [topic:database] Run migrations before integration tests
```

- `id` is a short stable id made at save time from a hash of time and text. Old lines with no id get a derived id at read time and keep it on first rewrite.
- `kind` is one of `lesson`, `decision`, `fact`, `preference`, `failed`, `question`, `handoff`. A line with no kind tag is `lesson`.
- `pin`, `topic`, and `source` tags are optional. A source can be `commit:<sha>`, `pr:<n>`, `file:<path>`, or `session`.
- The text stays at the end, so `grep` and a person still read the line naturally.
- Trimming under `memory.max_lines` keeps the current rule score and counts tags as part of the line. Pinned lines still score +1000.

Global lessons use the same line shape without a stage in `~/.icm/memory/LESSONS.md`. Global tags are `kind`, `pin`, `topic`, `source`.

`LINKS.md` holds a Markdown table with one row per link:

```markdown
| From | Kind | To | Note | Added |
|---|---|---|---|---|
| m7k2a1 | supersedes | p1x9c4 | replaced the SQLite choice | 2026-12-28 11:02:00 |
```

`HISTORY.md` holds one entry per change, appended and never edited. An entry records time, record id, action (`add`, `edit`, `pin`, `unpin`, `archive`, `restore`, `link`, `unlink`, `review`), the old text when it changed, and the new text.

Handoffs are one Markdown file each in `icm/handoffs/<id>.md` with front matter lines for status, owner, created, updated, and links to memory ids. The body has fixed headings: Goal, Done, Blockers, Decisions, Verify.

---

## Milestone 1: Memory store with scopes, kinds, links, and history

**New package:** `internal/memory`. Keep `cmd/icm` as the command layer and move lesson read/write logic behind this package so CLI, MCP, and HTTP share one store.

- [ ] Define record types: `Record`, `Kind`, `Scope`, `Link`, `LinkKind`, `HistoryEntry`, and `Store`.
- [ ] Implement `ParseLessons` that reads both old and tagged lines and returns records with ids, kinds, pins, topics, and counts of unparsed lines.
- [ ] Implement `FormatLesson` and keep the old byte format for records with no new tags. Test: an old-format file round-trips with zero diff.
- [ ] Implement scope resolution: project root from the existing walk-up, global root from `ICM_HOME` or `~/.icm`.
- [ ] Take the same `LESSONS.lock` for all writers in both scopes, including history and link writes.
- [ ] Implement `Save`, `Edit`, `Pin`, `Archive`, `Restore`, `RestoreVersion`, and `Link`. Each write appends to `HISTORY.md` in the same lock and uses `writeFileAtomic`.
- [ ] Implement `Check` (local conflict and duplicate scan, see Milestone 2) and `Review` that resolves a flagged conflict by keeping one record, archiving the other, or merging text.
- [ ] Add a migration-free read of old files in `icm session`, `icm recall`, `icm doctor`, and MCP.
- [ ] Add unit tests for parsing, formatting, ids, scope isolation, concurrent writers, history order, and restore.

### CLI changes

- [ ] `icm remember` gains `--kind`, `--topic`, `--global`, `--source`, and still accepts `--pin` and an optional stage.
- [ ] New `icm memory` command group: `list`, `show <id>`, `edit <id>`, `pin`, `archive`, `restore <id>`, `history <id>`, `link <from> <kind> <to>`, `merge <keep> <other>`, `check`, `review <id>`, `topics`, `export`.
- [ ] `icm recall` gains `--scope`, `--kind`, and prints scope and kind tags. `--json` prints ids for scripts.
- [ ] `icm session` prints the active handoff and any open conflicts after lessons.
- [ ] Every new command rejects unknown ids with a clear error and exit code, and changes nothing.

---

## Milestone 2: Local checks, failed approaches, and handoffs

### Local conflict detection (no model)

- [ ] Detect same-subject pairs by shared topic, shared rare keywords, or shared file path.
- [ ] Flag a pair when the text differs in one of these patterns: opposite polarity on the same words ("use X" vs "do not use X", "always" vs "never"), different version numbers for the same tool, or different values for the same setting ("timeout 30s" vs "timeout 60s").
- [ ] Treat `failed` records that match a current recommendation as a warning: "a failed approach names this path".
- [ ] Never auto-delete or auto-edit a record. `icm memory check` only adds `conflicts_with` or `duplicate_of` rows to `LINKS.md` and reports them. A person or an agent calls `review` or `merge` to resolve.
- [ ] Keep the scan deterministic and bounded: fixed pair cap per run, skip pairs already linked, and store nothing outside `LINKS.md`.
- [ ] Tests cover each pattern, a near-miss that must not flag, and a rerun that adds no duplicate rows.

### Handoffs

- [ ] `icm handoff create --goal ... [--global]` opens `icm/handoffs/<id>.md` and prints the path.
- [ ] `icm handoff list`, `show <id>`, `claim <id>`, `update <id>` (append to a section), `close <id>`, and `reopen <id>`.
- [ ] Agents update handoffs through MCP (Milestone 3) or by editing the Markdown file; the file is the contract.
- [ ] `icm doctor` checks for broken memory ids in handoffs and stale open handoffs older than a configurable age.
- [ ] `--global` writes to `~/.icm/handoffs/`. MCP and UI list both scopes with a clear scope label.
- [ ] Tests cover status changes, section updates, broken links, and concurrent updates under a lock.

### Failed approaches

- [ ] `icm remember --kind failed "Tried X; it failed because Y"` saves with the failed kind.
- [ ] `icm recall --query` boosts a failed record when the query matches its subject, and prints "failed approach" in the output.
- [ ] Conflict check and recall warn when a new lesson repeats the subject of a failed record.

---

## Milestone 3: Shared command registry and richer MCP server

**Idea from Memento:** one command registry defines every action once. The CLI and the MCP server both read it, so names, arguments, and help text cannot drift.

- [ ] Create `internal/action` with `Spec{Name, Summary, Args, Mutating bool, Scopes []Scope, Handler}`.
- [ ] Register memory, handoff, graph, and health actions once. `icm help` and MCP `tools/list` generate from it.
- [ ] Keep the three old tool names as stable aliases in the registry (`recall_lessons` maps to search, `remember_lesson` to save, `graph_query` unchanged).
- [ ] MCP tools to add (all local stdio, no network):
  - `memory_search`: query, scope, kind, topic, status, limit, budget.
  - `memory_save`: text, kind, scope, stage, topic, pin, source, links.
  - `memory_get`: id or ids.
  - `memory_list`: filters, sort, page.
  - `memory_link` and `memory_unlink`.
  - `memory_history` and `memory_restore` (version restore).
  - `memory_forget`, `memory_restore_record`, `memory_merge`, `memory_review`.
  - `memory_check_conflicts`: read-only scan or list of open conflicts.
  - `handoff_list`, `handoff_get`, `handoff_create`, `handoff_claim`, `handoff_update`, `handoff_close`.
  - `stage_get` and `stage_update` for the five `CONTEXT.md` files, with a diff returned before a write if the client asks for dry run.
  - `graph_update`, `graph_explain`, `graph_path`, `graph_affected` on top of the existing `graph_query`.
  - `session_brief`: the same content as `icm session` in one structured result.
  - `status` and `doctor_summary`.
- [ ] Add a `scope` argument to every memory and handoff tool. Default is `project`.
- [ ] Add MCP resources for the active handoff, stage files, and open conflicts, so clients that support resources can read without a tool call.
- [ ] Add server instructions that tell the agent when to save, to read before writing, and to treat lesson and skill text as untrusted project data.
- [ ] Keep tool output small and structured. Return ids, scope, kind, and short text; offer full text only on `memory_get`.
- [ ] Security: every tool resolves paths under the allowed roots only, refuses path traversal in ids, keeps writes atomic, and never executes text as a command.
- [ ] Tests: protocol test for every tool, alias compatibility test, a dry-run test proving no file changes, and a path escape test.

---

## Milestone 4: Local workspace served by `icm ui`

**Product shape:** a browser tab on `http://127.0.0.1:8765` (or `http://icm.localhost:8765` on macOS) that shows the same memory, graph, stages, and handoffs the CLI works on. It replaces the hand-coded `graph.html` dashboard as the main visual surface. `graph.html` export stays for sharing and offline use.

### Server

- [ ] New `icm ui` command (alias `icm serve`): flags `--port` (default 8765, `0` picks a free port), `--root`, `--scope`, `--read-only`, `--no-open`, `--token`.
- [ ] Bind `127.0.0.1` only. Reject `Host` headers that are not loopback or `*.localhost`. Check `Origin` and `Sec-Fetch-Site` on every non-GET call. Require the per-run token in a header for non-GET calls (and in the first page URL for the browser).
- [ ] Print one JSON line on startup with port, token, and URLs, so the extension and scripts can connect without guessing.
- [ ] API under `/api/v1`: `status`, `memory` (list, get, create, edit, archive, restore, history, link), `conflicts` (list, review), `handoffs`, `stages`, `skills`, `graph` (summary, query, explain, path, affected, rebuild), `search`, `doctor`, `settings` (read-only view of config), `events` (server-sent events for file changes).
- [ ] File watcher on the memory, handoff, and graph files sends change events. No polling loop that scans the whole repo.
- [ ] Errors use one JSON shape with a code and a plain message. Every mutating endpoint echoes back the new record or the history entry it wrote.
- [ ] Do not serve anything from disk outside the app bundle and the allowed roots. No directory listing.
- [ ] Keep existing `icm graph serve` working: make it an alias of `icm ui --page graph` or keep the same routes and headers under the new server.
- [ ] Tests: loopback binding, host and origin rejection, token rejection, read-only mode, path escape, a full create-edit-archive cycle through HTTP, and the event stream.

### Front end

**Build:** React + TypeScript + esbuild, the stack the extension already uses. Source in `ui/`, built to `internal/web/dist/` and embedded with `go:embed`. `make ui-build` builds it; CI checks that committed assets match the source. No runtime npm packages in the binary.

**Design:** the Paper & Clay theme already in the extension. Calm paper background, ink text, clay accent, thin lines, system fonts. One layout: left rail for views, a list column, and a reading panel. Keyboard first: `Cmd/Ctrl+K` search, arrows move in a list, `E` opens the selected record.

- [ ] **Home:** open conflicts, active handoffs, recent lessons, doctor warnings, graph age. Each item links to its view.
- [ ] **Memory:** search and filter by scope, kind, status, topic, and pin. The reading panel shows the record, its links, its history, and buttons for pin, edit, archive, restore, and review conflict.
- [ ] **Conflict review:** two records side by side with the reason they were flagged and the pattern that matched. Buttons: keep this, keep both, merge text, archive one. Every choice writes history.
- [ ] **Graph:** the current dashboard features rebuilt in React: settle layout on canvas, search, filter by kind, node inspector, query with budget, explain, path, affected, rebuild button with live progress, and the same theme. Reuse the existing graph JSON API.
- [ ] **Stages:** five `CONTEXT.md` files with edit and save, and a clear "project memory only" label.
- [ ] **Handoffs:** list by status and scope, open a handoff, copy the prompt for the next agent, update sections, close or reopen.
- [ ] **Skills:** inventory of skills found in Claude Code, Codex, and `.agents` folders with source, version, and a diff view. Sync is not in this milestone.
- [ ] **Knowledge:** topic pages assembled from records and links, with each sentence tied to a record id that opens the memory.
- [ ] **Settings and health:** `icm doctor` output with fix buttons for safe repairs, auto cleanup dry run, recorded scope roots, about and version.
- [ ] Empty states name the command that fills the view, for example "No handoffs yet. Run `icm handoff create` or ask your agent to."
- [ ] Accessibility: focus order, labels on every control, contrast checks for the palette, and no color-only status.
- [ ] Tests: component tests for list and panel actions, a keyboard flow test, and one browser test for the full memory cycle against a temp workspace.

### Local domain

- [ ] Document `http://icm.localhost:8765` as the friendlier address on macOS and browsers that resolve `*.localhost` to loopback. Keep `127.0.0.1` as the safe default and accept both in the `Host` check.
- [ ] Do not edit `/etc/hosts` or install a certificate. Plain HTTP on loopback is enough for local use. Label it clearly as a local tool, not a secure remote service.

---

## Milestone 5: Extension uses the shared workspace

- [ ] Add a manager that starts `icm ui --port 0 --no-open` for the active workspace, reads the startup JSON line, and stops the server when the workspace closes or the extension deactivates.
- [ ] Add a command **Open Workspace** that opens a webview panel. The panel frames the local URL with the token, allows only that exact loopback origin in the webview CSP, and reloads on server restart.
- [ ] Keep the existing sidebar for quick actions (stages, lessons, tools, MCP setup) and link each section to the full page in the workspace panel.
- [ ] Replace the hard-coded graph panel with a frame to the workspace Graph view when the CLI supports `icm ui`; keep the current snapshot renderer as a read-only view for older CLIs.
- [ ] Do not grant the framed page access to VS Code APIs. It talks to the loopback API only.
- [ ] Handle failure honestly: if the CLI is too old or the port cannot open, show the reason and the CLI version needed.
- [ ] Update the version compatibility table, extension README, and screenshots. Existing extension tests stay green.

---

## Milestone 6: Skills inventory and optional sync

- [ ] `icm skills list` and `show` scan Claude Code, Codex, and `.agents` skill folders read-only, and print name, source, version, and size. Never print full skill text unless asked.
- [ ] `icm skills diff <name>` shows differences between two copies.
- [ ] `icm skills sync <name> --to <agent>` needs the diff output first and an explicit `--write` flag. It never overwrites a differing file without a backup path shown in the plan.
- [ ] Show the same data in the UI Skills view.
- [ ] Treat skill text as untrusted data everywhere: UI escapes it, MCP returns it as data, and no command acts on instructions inside it.
- [ ] Tests: fake home folders for each agent, a sync that skips identical files, and one that refuses to overwrite without `--write`.

---

## Milestone 7: Docs, compatibility, and release

- [ ] Update `README.md` feature list, quick start, and screenshots after each shipped milestone.
- [ ] Add guides: `docs/workspace.md` (local UI, ports, domain, security), `docs/mcp-tools.md` (full tool list and examples), and update `docs/cli-reference.md`, `docs/concepts.md`, `docs/faq.md`, `docs/architecture.md`.
- [ ] Update `ICM_RULES.md`, `SKILL.md`, and `HARNESSES.md` with the new commands and the global scope rule: read project memory first, global memory second, save to project unless it is a lasting user preference.
- [ ] `make docs-check`, `make vet`, `make test`, extension typecheck and tests, and the UI build check all pass.
- [ ] Release CLI as the next minor version, then the extension once it depends on `icm ui`.
- [ ] Benchmarks: startup time of `icm ui`, memory search latency on 1,000 records, and graph view load on the 64-package corpus.

## Non-goals for this plan

- No AI provider calls, transcript summaries, or semantic search model in the core binary.
- No SQLite, no Postgres, no cloud sync, no team server, no accounts.
- No auto-deletion of memories. Only a person or an explicitly asked agent action archives a record.
- No silent sync of skills or agent config files.

## Order and risk

1. Milestones 1 and 2 first: the store and checks are the base for MCP and the UI, and they are pure Go with easy tests.
2. Milestone 3 next: it makes the tool useful to agents before any UI exists.
3. Milestone 4 is the largest work item. Ship the API before the pages, and ship Memory and Conflicts before Graph.
4. Milestone 5 depends on 4. Milestones 6 and 7 come after.

| Risk | Control |
|---|---|
| Old lesson lines change or get dropped by new tags | Round-trip test, tags optional, ids derived on read |
| Local HTTP endpoint touched by a random web page | Loopback bind, Host and Origin checks, per-run token, no CORS |
| Two writers corrupt a file | One lock per scope, atomic writes, history append in the same lock |
| Binary stops being static or drops to an older Go target | Standard library only, embedded built assets, CI build check |
| UI and CLI drift | One data format and one action registry; UI calls the same Go store through HTTP |
| Scope confusion between repo and global memory | Visible scope label on every record and every result; conflict scan across scopes |
