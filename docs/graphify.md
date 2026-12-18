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

The dashboard has search, community and kind filters, a node inspector, zoom and fit controls, and light and dark themes. The server rebuilds the graph when files change and the page refreshes. Use `--port` for the port, `--interval` for the file check interval, and `--watch=false` for a fixed snapshot.

## Build and refresh

```bash
icm graph update [path] [--no-cluster] [--no-viz] [--force] [--out DIR]
icm graph extract [path] [--code-only] [--deep] [--out DIR]
icm graph watch [path] [--interval 2s] [--once]
icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false]
icm graph cluster-only [path] [--no-label] [--no-viz] [--graph PATH]
icm graph label [path] [--graph PATH]
```

- `update` scans, extracts, clusters, and writes all default outputs. `--no-cluster` skips communities, `--no-viz` skips `graph.html`, `--force` bypasses the change check, and `--out DIR` changes the output folder.
- `extract` focuses on extraction. `--code-only` skips docs and notes; `--deep` includes larger files and more relation detail.
- `watch` rebuilds on file changes; `--once` runs one update for CI or scripts.
- `serve` starts the live dashboard and rebuilds on changes. It binds to localhost only.
- `cluster-only` recomputes communities from an existing `graph.json`; `label` assigns readable community labels.

`icm remember` refreshes `graphify-out/graph.json` after saving a lesson. This is best-effort and never blocks saving. Set `ICM_SKIP_GRAPH=1` to disable it.

## What gets extracted

- **Go source**: packages, functions, methods, types, structs, interfaces, constants, imports, calls, and containment through the Go parser and AST.
- **Other languages**: symbols and relations from JavaScript, TypeScript, JSX/TSX, Java, C/C++, C#, Rust, Ruby, PHP, Swift, Kotlin, Scala, shell, SQL, and similar files through deterministic line and pattern extraction.
- **Markdown and docs**: headings, document links, rationale notes (`WHY:`, `NOTE:`, `HACK:`, `TODO:`), and section structure. `docs/` links become doc-to-doc and doc-to-file edges.
- **Lessons**: saved lessons in `graphify-out/memory/LESSONS.md` become memory nodes.
- **Structure**: directory and file containment, imports, references, calls, and documentation links.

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
| `query` | Searches nodes and traverses within a token budget. `--dfs` uses depth-first order, `--seed` picks start terms, `--context` filters by relation type. |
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

- `save-result` appends work results to `graphify-out/memory/RESULTS.md`.
- `reflect` appends reflections to `graphify-out/memory/REFLECTIONS.md`.
- `merge-graphs` combines graph files; `global` builds or merges a graph across repositories.

## Utilities

```bash
icm graph provider        # prints: local (built-in Go extractor; no network or API key)
icm graph check-update    # prints current version and update channel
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
| `graphify-out/` exports | Optional SVG, GraphML, Cypher, wiki, Obsidian, callflow, JSON |

All outputs can be regenerated. Only `graph.json` and `LESSONS.md` are needed by the core memory workflow.
