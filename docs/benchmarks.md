# Benchmarks

How `icm` compares with the open-source [Graphify](https://github.com/Graphify-Labs/graphify) CLI on the same generated corpus, and what changed in the engine after profiling.

The comparison lives in [`tools/graphbench/main.go`](../tools/graphbench/main.go) and runs with `make bench-compare`.

## Result summary

Run on 2026-12-17, Apple M1 (8 logical CPUs), macOS 14.5, `darwin/arm64`.

- `icm`: this repository's engine built by `make bench-compare` (`bin/icm`)
- Graphify: `graphify 0.9.130`
- Corpus: 64 generated Go packages, 321 files, 3,772 lines
- `icm` graph: 1,278 nodes, 1,404 edges, 320 files
- Graphify graph: 1,088 nodes, 2,296 links, 321 files
- Runs: 3 warm-ups and 15 timed runs per query workload; 1 cold ingest warm-up and 5 timed ingest runs
- Metric: median wall-clock time for the complete CLI command, including process start and graph load

The corpus is generated twice from the same deterministic generator, once per tool, so `graphify-out/` files do not collide. Graph counts differ because the tools use different extraction models; both parse the same Go files.

![icm vs Graphify benchmark comparison](assets/benchmarks.jpg)

| Workload | Category | What it measures | Graphify median (ms) | icm median (ms) | Speedup |
|---|---|---|---:|---:|---:|
| `ingest` | ingest/index | cold code-only build after removing graphify-out | 741.402 | 25.958 | 28.56x |
| `query-keyword` | keyword search | BFS query for symbol RetryBilling000Queue | 132.377 | 12.238 | 10.82x |
| `query-natural` | semantic-style search | BFS query for "billing retry queue pipeline" | 138.687 | 11.965 | 11.59x |
| `query-dfs` | traversal | DFS query for RetryBilling000Queue | 132.756 | 12.242 | 10.84x |
| `explain` | context assembly | node context and neighbors for RetryBilling000Queue | 129.318 | 11.029 | 11.72x |
| `path` | traversal | undirected shortest path from StartBilling000Service to RetryBilling000Queue | 132.535 | 11.421 | 11.60x |
| `affected` | reverse traversal | reverse impact traversal for RetryBilling000Queue at depth 3 | 128.305 | 10.973 | 11.69x |
| `god-nodes` | ranking | top 10 most connected nodes | 140.198 | 11.310 | 12.40x |

A speedup above `1.00x` means `icm` was faster. `icm` was faster on all eight workloads, by 10.82x to 28.56x. Raw numbers are in [`benchmark-results.json`](benchmark-results.json). Timing varies with hardware and load; rerun `make bench-compare` to reproduce.

## Methodology

The runner generates 64 packages, each with five Go files containing types, functions, calls, imports, comments, and a cross-package call chain. Then it:

1. Copies the corpus into two work directories.
2. Measures cold ingest by removing `graphify-out/` before every run, then timing `icm graph extract . --code-only` and `graphify extract . --code-only`. The run fails if a command exits non-zero or does not write `graphify-out/graph.json`.
3. Uses each tool's own graph for its query workloads, passed with `--graph` as an absolute path.
4. Validates every workload once before timing; fails on a non-zero exit or empty output.
5. Runs warm-up and timed iterations with output discarded, then reports the median.

The runner exits non-zero when a CLI is missing, a command fails, or a graph file is missing. It never estimates numbers.

### Scope and fairness

- Both tools run in code-only mode, the deterministic mode that needs no model provider or API key. Graphify's full extraction of docs, papers, and images needs a model backend and is outside this comparison.
- `query-keyword` and `query-natural` both exercise token matching over node labels and related fields. Neither tool runs embedding search in code-only mode. `query-natural` uses a multi-word question to exercise semantic-style matching; do not read it as an embedding benchmark.
- Graphify's query defaults to depth 2 and a 2,000-token budget; it receives `--budget 2000` explicitly. `icm` receives `--budget 2000` and uses its default traversal, which has no depth cap.
- Graphify `explain` lists at most 20 connections by default; `icm graph explain` lists all outgoing and incoming edges.
- Graphify writes its own manifest and analysis files during ingest; `icm` writes `graph.json`, `GRAPH_REPORT.md`, and `graph.html`. Both are timed as complete commands.

### Reproduce

Install the Graphify CLI from [Graphify-Labs/graphify](https://github.com/Graphify-Labs/graphify) and put `graphify` on PATH, or pass its path with `GRAPHIFY`:

```bash
make bench-compare
GRAPHIFY=/path/to/graphify make bench-compare
make bench-compare BENCH_PACKAGES=64 BENCH_WARMUP=3 BENCH_ITERATIONS=15 BENCH_INGEST_ITERATIONS=5
go run ./tools/graphbench -icm ./bin/icm -graphify graphify -json results.json -markdown table.md
```

## Engine optimization

The comparison measures complete CLI commands, where process start and graph load dominate. Query, context, traversal, and clustering hot paths were also profiled with Go benchmarks on a 1,278-node generated graph.

`icm graph benchmark --iterations 30`, before and after:

| Operation | Before (ms) | After (ms) | Speedup |
|---|---:|---:|---:|
| `load` | 6.819 | 6.673 | 1.02x |
| `query-bfs` | 8.456 | 8.049 | 1.05x |
| `query-dfs` | 8.510 | 8.081 | 1.05x |
| `explain` | 7.340 | 7.277 | 1.01x |
| `path` | 8.448 | 8.164 | 1.03x |
| `affected` | 7.526 | 7.423 | 1.01x |
| `cluster` | 2.093 | 1.567 | 1.34x |

All operations include loading the graph file. Improvements came from:

- **Node search**: no per-node lowercase haystack allocation; tokens are checked against label, ID, file, and kind directly.
- **Query traversal**: no per-node adjacency sorting; neighbors are still sorted before traversal and duplicates compacted, with pre-sized maps.
- **Explain**: collects outgoing and incoming edges in one pass over the edge list.
- **Path and affected**: pre-sized maps and an index-based queue.
- **Clustering**: precomputed adjacency slices, a reused count map, and no neighbor or candidate-key sorting. Tie-breaking uses the same `(count, candidate ID)` rule, so communities are identical.
- **Edge keys**: string concatenation with `strconv.Itoa` instead of `strings.Join` and `fmt.Sprint`.

Go benchmarks (`go test -bench BenchmarkGraph -benchmem ./cmd/icm`) confirm fewer allocations on the 200-node benchmark graph: query BFS dropped from 7,702 to 6,720 allocations/op, query DFS from 7,503 to 6,521, and clustering from about 253 µs to 202 µs.

The optimized engine produced byte-identical output to the previous binary for `query`, `query --dfs`, `explain`, `path`, `affected`, `god-nodes`, and `cluster-only` on the generated graph. `go test -race ./...` and `make docs-check` pass.
