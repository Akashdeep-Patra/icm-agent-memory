# Local Workspace UI

`icm ui` serves a small workspace in your browser from the `icm` binary. It shows memory, conflicts, handoffs, stage files, topics, the code graph, skills, sessions, AI summaries, and health. It starts no daemon, needs no account, and uses the same Markdown files as the CLI and MCP server.

## Start it

```bash
icm ui                       # http://127.0.0.1:8765
icm ui --port 0              # pick a free port
icm ui --no-open             # do not open the browser
icm ui --read-only           # reads only; every write returns 403
icm ui --root ~/code/my-repo # serve another workspace
```

The first output line is JSON with the URL, port, token, and root. The UI opens at `http://127.0.0.1:<port>` and stops with `Ctrl+C`. On macOS you can also use `http://icm.localhost:<port>`, which the browser resolves to this machine. No hosts file edit and no certificate are needed.

`icm graph serve` keeps working as before. The workspace Graph view replaces the old hand-built dashboard as the main visual surface; `graph.html` export stays for sharing and offline use.

## Views

| View | What it does |
|------|--------------|
| Home | Open conflicts, active handoffs, recent memory, graph state, and quick actions |
| Memory | Search and filter by scope, kind, status, and topic; read, edit, pin, archive, restore, and review history |
| Conflicts | Run the local check, compare two records side by side, keep one, merge, or dismiss |
| Handoffs | List by status and scope, claim, update sections, copy the prompt for the next agent, close or reopen |
| Stages | Read and edit the five `CONTEXT.md` files (project scope only) |
| Knowledge | Topic pages built from records; each line shows the record id that cites it |
| Graph | Build or rebuild the graph, filter nodes, inspect one node, run query, explain, and affected |
| Skills | Read-only inventory of installed skills with source and hash; open one to read its `SKILL.md` |
| Sessions | Session summaries written by `icm summarize` or `session_save`, newest first; open one to read it |
| AI | Summary mode, provider, key presence, calls today, settings, Test connection, and pending proposals with Approve and Reject. Keys stay in environment variables; the command provider is set from the CLI |
| Health | The `icm doctor --json` report |

`Cmd/Ctrl+K` is not a shortcut yet. Use the search box at the top of Memory or Graph.

## API

All endpoints live under `/api/v1/` and speak JSON.

| Method and path | Action |
|-----------------|--------|
| `GET /status` | Root, version, counts, graph state, read-only flag |
| `GET/POST /memory` | List with filters, or save a record |
| `GET /memory/<id>` | Record, links, and history |
| `POST /memory/<id>/edit`, `/pin`, `/archive`, `/restore`, `/restore-version` | Change one record; every change writes `HISTORY.md` |
| `GET /conflicts`, `POST /conflicts/check`, `POST /conflicts/review` | Read, scan, and resolve |
| `GET/POST /handoffs`, `GET /handoffs/<id>`, `POST /handoffs/<id>/<claim\|update\|close\|reopen>` | Handoffs |
| `GET /stages`, `GET/PUT /stages/<stage>` | Stage files |
| `GET /skills`, `GET /skills/<name>` | Skill inventory and one skill |
| `GET /graph`, `POST /graph/update`, `/graph/query`, `/graph/explain`, `/graph/path`, `/graph/affected` | Graph |
| `GET /knowledge`, `GET /doctor` | Topics and health |
| `GET /ai/status`, `GET/POST /ai/settings`, `POST /ai/test`, `GET /ai/proposals`, `POST /ai/proposals/<id>/approve`, `POST /ai/proposals/<id>/reject`, `POST /ai/undo/<batch>`, `GET /ai/audit` | AI summaries. Settings accept mode, provider, model, and daily limit only; no keys and no command program |
| `GET /sessions`, `GET /sessions/<id>` | Session summary list and one summary |
| `GET /events` | Server-sent events: a ready event and keep-alive comments |

## Safety

- The server binds `127.0.0.1` only.
- `Host` must be loopback, `localhost`, or `*.localhost`; other names get `403` (DNS rebinding guard).
- Non-GET calls need the per-run `X-ICM-Token` header. The token is generated at startup, printed in the startup line, and injected into the served page.
- A non-GET call with an `Origin` header must come from the loopback page or a VS Code webview origin.
- `--read-only` rejects all writes, even with the token.
- The page is served with a strict Content-Security-Policy. It allows only same-origin scripts, styles, and API calls, and may be framed only by itself or a VS Code webview.
- No CORS headers are sent. Other web pages cannot read responses.

Plain HTTP on loopback is for local use. Do not expose the port to a network.

## In the VS Code extension

Run **ICM: Open Workspace (Memory, Graph, Handoffs)**. The extension starts `icm ui --port 0 --no-open --root <workspace>`, reads the startup JSON line, and opens a panel that frames the local page. The panel stops the server when it closes or the editor window closes.

The framed page gets no VS Code API access. If the CLI is too old or the server does not start, the panel shows the error and the CLI needs a build with `icm ui`.

## Build the UI

The React source is in `ui/`. The build uses the esbuild and React packages already present in `editors/vscode/node_modules` and writes embedded assets to `cmd/icm/uidist/`:

```bash
make ui-build
go build ./cmd/icm
```

Run `make ui-build` after every change under `ui/`. Commit the rebuilt files so `go install` and release builds get the same UI.
