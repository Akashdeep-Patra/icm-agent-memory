# Built-in Graph Engine

`icm` includes a Go-native knowledge graph engine. It extracts code symbols, documentation, notes, and lessons locally, builds a graph, clusters it, queries it, and exports visualizations and data files. It uses only the Go standard library and needs no external graph tool, runtime, network connection, or API key.

The engine keeps the `graphify-out/` output path so existing repos, `.gitignore` rules, and scripts continue to work. All commands are part of the installable `icm` binary.

![Local graph dashboard showing communities, filters, and inspector](assets/graphdashboard.jpg)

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
| `graphify-out/graph.json` | Full graph with nodes, edges, communities, stats, and source locations |
| `graphify-out/GRAPH_REPORT.md` | Human-readable summary: god nodes, communities, relation counts, notes |
| `graphify-out/graph.html` | Self-contained interactive visualization opened in any browser |

Open `graphify-out/graph.html` directly in a browser. It has no external assets or server requirement.

For a live view that updates as you edit, run:

```bash
icm graph serve .
```

The dashboard opens at `http://127.0.0.1:8765`. It shows the graph on a canvas with search, community and kind filters, a node inspector, zoom and fit controls, and light and dark themes. The server rebuilds the graph when files change and the page refreshes automatically. Use `--port` to change the port, `--interval` to change the file check interval, and `--watch=false` to serve a fixed snapshot.

## Building and refreshing

```bash
icm graph update [path] [--no-cluster] [--no-viz] [--force] [--out DIR]
icm graph extract [path] [--code-only] [--deep] [--out DIR]
icm graph watch [path] [--interval 2s] [--once]
icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false]
icm graph cluster-only [path] [--no-label] [--no-viz] [--graph PATH]
icm graph label [path] [--graph PATH]
```

- `update` scans the repository, extracts the graph, clusters it, and writes all default outputs. `--no-cluster` skips community detection, `--no-viz` skips `graph.html`, `--force` bypasses the change check, and `--out DIR` changes the output directory.
- `extract` is the extraction-focused entry point. `--code-only` skips documentation and notes; `--deep` includes larger files and more relation detail.
- `watch` rebuilds when files change. Use `--once` for CI or scripts.
- `serve` starts the live local dashboard and rebuilds the graph when files change.
- `cluster-only` recomputes communities from an existing `graph.json` without rescanning source files.
- `label` assigns readable labels to communities in the existing graph.

`icm remember` refreshes `graphify-out/graph.json` after saving a lesson. This refresh is best-effort and never blocks lesson saving. Set `ICM_SKIP_GRAPH=1` to disable automatic refresh.

## What gets extracted

- **Go source**: packages, functions, methods, types, structs, interfaces, constants, imports, calls, and containment using the Go parser and AST.
- **Other languages**: symbols and relations from JavaScript, TypeScript, JSX/TSX, Java, C/C++, C#, Rust, Ruby, PHP, Swift, Kotlin, Scala, shell, SQL, and similar source files through deterministic line and pattern extraction.
- **Markdown and docs**: headings, document links, rationale notes (`WHY:`, `NOTE:`, `HACK:`, `TODO:`), and section structure. `docs/` links become doc-to-doc and doc-to-file edges.
- **Lessons**: saved lessons in `graphify-out/memory/LESSONS.md` become memory nodes.
- **Structure**: directory/file containment, imports and references, call edges, and documentation links.

Extraction is deterministic and local. It does not call a model or upload source code.

## Querying the graph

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

- `query` searches nodes and traverses the graph within a token budget. Use `--dfs` for depth-first traversal, `--seed` to start from specific terms, and `--context` to filter by relation type.
- `explain` prints one symbol's incoming and outgoing relations with file, line, and confidence details.
- `path` finds the shortest path between two symbols. `--undirected` ignores edge direction.
- `affected` finds dependents of a symbol up to a depth. Structural edges (`contains`, `rationale`, `references`) are ignored by default so impact results stay useful.
- `god-nodes` lists the most connected symbols.
- `tree` prints a compact hierarchy. `benchmark` measures load, query (BFS and DFS), explain, path, affected, clustering, report, HTML, JSON, and save speed. Use `--iterations N` for the sample count and `--json` for machine-readable output.
- For the reproducible comparison against Graphify, its methodology, and the measured results, see [Benchmarks](benchmarks.md) and run `make bench-compare`.

Commands exit with code `4` when a query, path, explanation, or affected lookup finds no match.

## Clustering

Communities are computed locally with deterministic label propagation. Each community gets an ID, a readable label based on member names, and member counts. Community data is stored in `graph.json` and used by `GRAPH_REPORT.md`, the visualization, and exports.

```bash
icm graph cluster-only --no-viz
icm graph label
```

## Visualization and exports

```bash
icm graph export <format> [--graph PATH] [--out PATH]
```

| Format | Output | Use |
|--------|--------|-----|
| `html` | `graphify-out/graph.html` | Default interactive graph view |
| `callflow-html` | `graphify-out/callflow.html` | Focused call-flow visualization |
| `svg` | `graphify-out/graph.svg` | Static vector image |
| `graphml` | `graphify-out/graph.graphml` | yEd, Gephi, and other GraphML tools |
| `neo4j` | `graphify-out/graph.cypher` | Neo4j Cypher import script |
| `falkordb` | `graphify-out/graph-falkordb.cypher` | FalkorDB Cypher import script |
| `wiki` | `graphify-out/wiki/` | Markdown wiki with one page per community |
| `obsidian` | `graphify-out/obsidian/` | Markdown vault with wiki-links |
| `json` | `graphify-out/graph.export.json` | Normalized graph data for other tools |

The HTML outputs are self-contained: CSS and JavaScript are embedded, and no CDN or network connection is used.

## Work memory and multi-repository graphs

```bash
icm graph save-result "Implemented the graph query command"
icm graph reflect "Clustering is stable with the current tie-break rules"
icm graph merge-graphs graphify-out/graph.json --out graphify-out/merged.json
icm graph global --out graphify-out/global.json
```

- `save-result` appends work results to `graphify-out/memory/RESULTS.md`.
- `reflect` appends reflections to `graphify-out/memory/REFLECTIONS.md`.
- `merge-graphs` combines one or more graph files into one graph.
- `global` builds or merges a graph covering multiple repositories.

## Utilities

```bash
icm graph provider        # prints: local (built-in Go extractor; no network or API key)
icm graph check-update    # prints current version and update channel
icm graph clone <url> [dest] [--no-graph]
icm graph hook install|uninstall
```

`clone` uses `git` only when you run it explicitly, then optionally builds the cloned repository's graph. `hook` is the same optional post-commit cleanup hook as `icm hook`.

## Generated files

| Path | Meaning |
|------|---------|
| `graphify-out/memory/LESSONS.md` | Plain-file lesson memory |
| `graphify-out/memory/RESULTS.md` | Work results saved by `graph save-result` |
| `graphify-out/memory/REFLECTIONS.md` | Reflections saved by `graph reflect` |
| `graphify-out/graph.json` | Graph data |
| `graphify-out/GRAPH_REPORT.md` | Graph report |
| `graphify-out/graph.html` | Interactive visualization |
| `graphify-out/` exports | Optional SVG, GraphML, Cypher, wiki, Obsidian, callflow, JSON |

Generated outputs can be regenerated at any time. Only `graph.json` and `LESSONS.md` are needed by the core memory workflow.
