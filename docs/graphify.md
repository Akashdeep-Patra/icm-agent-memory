# Built-in Graph Engine

`icm` includes a Go-native knowledge graph engine. It extracts code symbols, documentation, notes, and lessons locally, builds a graph, clusters it, queries it, and exports visualizations and data files. It uses only the Go standard library: no external graph tool, runtime, network connection, or API key.

The engine keeps the `graphify-out/` output path so existing repos, `.gitignore` rules, and scripts keep working.

![icm built-in graph engine compared with the Graphify CLI](assets/comparison.jpg)

## Quick start

```bash
cd your-project
icm graph update .
icm status
icm graph query "how does authentication work"
```

`icm graph update .` writes:

| File | Purpose |
|------|---------|
| `graphify-out/graph.json` | Full graph with nodes, edges, communities, stats, and locations |
| `graphify-out/GRAPH_REPORT.md` | God nodes, communities, relation counts, and notes |
| `graphify-out/graph.html` | Self-contained interactive visualization |

Open `graphify-out/graph.html` in any browser. It needs no external assets or server.

For a live view that updates as you edit, run `icm graph serve .` and open `http://127.0.0.1:8765`:

![Local graph dashboard showing communities, filters, and inspector](assets/graphdashboard.jpg)

The dashboard has search, community and kind filters, a node inspector, zoom and fit controls, and light and dark themes. It follows the system light or dark preference by default, reacts when the system changes, and follows the VS Code theme when opened in the editor. The server rebuilds the graph when files change and the page refreshes. Use `--port` for the port, `--interval` for the file check interval, and `--watch=false` for a fixed snapshot.

## Build and refresh

```bash
icm graph update [path] [--no-cluster] [--no-viz] [--out DIR]
icm graph extract [path] [--code-only] [--deep] [--out DIR]
icm graph watch [path] [--interval 2s] [--once]
icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false]
icm graph cluster-only [path] [--no-label] [--no-viz] [--graph PATH]
icm graph label [path] [--graph PATH]
```

- `update` scans, extracts, clusters, and writes all default outputs. `--no-cluster` skips communities, `--no-viz` skips `graph.html`, and `--out DIR` changes the output folder. Every update scans and writes outputs; unknown flags exit `2`.
- `extract` focuses on extraction. `--code-only` skips all non-code files, including documentation and notes stored outside code. `--deep` raises the file size limit from 2 MiB to 16 MiB and the generic call limit from 250 to 1000 per file.
- `watch` rebuilds on file changes; `--once` runs one update for CI or scripts.
- `serve` starts the live dashboard and rebuilds on changes. It binds to localhost only.
- `cluster-only` recomputes communities from an existing `graph.json`; `label` assigns readable community labels.

`icm remember` refreshes only `graphify-out/graph.json` after saving a lesson. This is best-effort and never blocks saving. `icm auto run` also refreshes only `graph.json`, once after new lessons are saved when `refresh_graph` is true; it records a refresh failure as an error and exits `1`. Set `ICM_SKIP_GRAPH=1` to disable automatic refreshes. Run `icm graph update .` for clustering, the report, and HTML.

## What gets extracted

- **Go source**: packages, functions, methods, types, structs, interfaces, constants, imports, calls, and containment through the Go parser and AST.
- **Other languages**: symbols and relations from JavaScript, TypeScript, JSX/TSX, Java, C/C++, C#, Rust, Ruby, PHP, Swift, Kotlin, Scala, shell, SQL, and similar files through deterministic line and pattern extraction.
- **Notes**: comments in Go code, lines in other source files, and non-fenced Markdown lines become `note` nodes only when they match `NOTE:` or `WHY:` (case-insensitive, optional spaces before `:`), or `ADR` / `RFC` followed by a number with an optional space or hyphen (`ADR-12`, `RFC 123`, `RFC45`). `HACK:` and `TODO:` do not match. Notes are not scored or ranked by importance. Each note node ID is `note:<file>:<line>`, duplicate IDs are dropped, and a `rationale` edge links it to the enclosing or nearest preceding extracted symbol/heading, or to the file node. `GRAPH_REPORT.md` lists up to 50 note nodes; `graph.json` keeps all of them.
- **Markdown and docs**: headings, relative document links, and section structure. Existing linked files become `references` edges.
- **Lessons**: saved lessons in `graphify-out/memory/LESSONS.md` become memory nodes with `contains` edges and, when the stage matches an existing `icm/<stage>/CONTEXT.md`, a `references` edge.
- **Structure**: directory and file containment, imports, references, calls, and documentation links.

Extraction skips paths matched by root and nested `.gitignore` files and common build folders such as `dist`, `build`, `out`, and `node_modules`. Graph nodes whose files are ignored or generated are flagged by `icm doctor` as health warnings so old builds can be rebuilt.

Extraction is deterministic and local. It does not call a model or upload code.

## Query the graph

![icm graph explain, affected, and god-nodes terminal output](assets/graphqueries.jpg)

```bash
icm graph query "<question>" [--budget N] [--dfs] [--seed X] [--context C] [--graph PATH]
icm graph explain <symbol> [--graph PATH]
icm graph path <from> <to> [--undirected] [--graph PATH]
icm graph affected <symbol> [--depth N] [--relation R] [--graph PATH]
icm graph god-nodes [--limit N] [--graph PATH]
icm graph tree [--graph PATH]
icm graph benchmark [--iterations N] [--json] [--graph PATH]
icm graph status [--graph PATH]
```

| Command | Result |
|---------|--------|
| `query` | Searches nodes and traverses within a token budget. Production code ranks above tests, docs, modules, and generated paths. `--budget` counts the complete output. `--json` prints nodes, edges, approximate tokens, and truncation. `--dfs` uses depth-first order, `--seed` picks start terms, `--context` filters by relation type. |
| `explain` | Prints one symbol's incoming and outgoing relations with file, line, and confidence. |
| `path` | Finds the shortest path between two symbols. `--undirected` ignores edge direction. |
| `affected` | Finds dependents up to a depth. Structural edges (`contains`, `rationale`, `references`) are ignored by default. |
| `god-nodes` | Lists the most connected symbols. |
| `tree` | Prints a compact hierarchy. |
| `benchmark` | Measures load, query (BFS and DFS), explain, path, affected, clustering, report, HTML, JSON, and save speed. Use `--iterations N` and `--json`. |
| `status` | Prints graph location and counts. |

Commands exit with code `4` when a query, path, explanation, or affected lookup finds no match. For the Graphify comparison and method, see [Benchmarks](benchmarks.md).

## Clustering

Communities use deterministic label propagation. Each community gets an ID, a readable label based on member names, and a member count. Community data lives in `graph.json` and feeds `GRAPH_REPORT.md`, the visualization, and exports.

## Visualization and exports

```bash
icm graph export <format> [--graph PATH] [--out PATH]
```

| Format | Output | Use |
|--------|--------|-----|
| `html` | `graphify-out/graph.html` | Default interactive graph |
| `callflow-html` | `graphify-out/callflow.html` | Focused call-flow view |
| `svg` | `graphify-out/graph.svg` | Static vector image |
| `graphml` | `graphify-out/graph.graphml` | yEd, Gephi, other GraphML tools |
| `neo4j` | `graphify-out/graph.cypher` | Neo4j Cypher import |
| `falkordb` | `graphify-out/graph-falkordb.cypher` | FalkorDB Cypher import |
| `wiki` | `graphify-out/wiki/` | Markdown wiki, one page per community |
| `obsidian` | `graphify-out/obsidian/` | Markdown vault with wiki-links |
| `json` | `graphify-out/graph.export.json` | Normalized data for other tools |

HTML outputs embed their CSS and JavaScript and use no CDN or network connection.

## Work memory and multi-repo graphs

```bash
icm graph save-result "Implemented the graph query command"
icm graph reflect "Clustering is stable with the current tie-break rules"
icm graph merge-graphs graphify-out/graph.json --out graphify-out/merged.json
icm graph global --out graphify-out/global.json
```

- `save-result` appends timestamped lines to `graphify-out/memory/RESULTS.md`.
- `reflect` appends timestamped lines to `graphify-out/memory/REFLECTIONS.md`.
- These two files have no duplicate check, line cap, or importance score. They are not loaded into `graph.json`; edit them by hand to prune or change entries.
- `merge-graphs` combines graph files; `global` builds or merges a graph across repositories.

## Utilities

```bash
icm graph provider        # prints: local (built-in Go extractor; no network or API key)
icm check-update           # compares your CLI with the newest stable GitHub release
icm graph clone <url> [dest] [--no-graph]
icm graph hook install|uninstall
```

`clone` uses `git` only when run explicitly, then optionally builds the cloned repo's graph. `hook` is the same optional post-commit hook as `icm hook`.

## Generated files

| Path | Meaning |
|------|---------|
| `graphify-out/memory/LESSONS.md` | Plain-file lessons |
| `graphify-out/memory/RESULTS.md` | Work results from `graph save-result` |
| `graphify-out/memory/REFLECTIONS.md` | Reflections from `graph reflect` |
| `graphify-out/graph.json` | Graph data |
| `graphify-out/GRAPH_REPORT.md` | Graph report |
| `graphify-out/graph.html` | Interactive visualization |
| `graphify-out/metrics.json` | Local aggregate usage and value counts (no code, paths, query text, or lesson text) |
| `graphify-out/` exports | Optional SVG, GraphML, Cypher, wiki, Obsidian, callflow, JSON |

Graph outputs (`graph.json`, `GRAPH_REPORT.md`, `graph.html`, and exports) can be regenerated. `RESULTS.md` and `REFLECTIONS.md` are append-only note files and are not rebuilt by graph commands. Only `graph.json` and `LESSONS.md` are needed by the core memory workflow.
