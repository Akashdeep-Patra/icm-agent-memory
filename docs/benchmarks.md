# Benchmarks

This page records how `icm` compares with the open-source [Graphify](https://github.com/Graphify-Labs/graphify) CLI on the same generated corpus, and what changed in the engine after profiling.

The reproducible comparison is in [`tools/graphbench/main.go`](../tools/graphbench/main.go) and runs with `make bench-compare`.

## Result summary

Run on 2026-12-17 on an Apple M1 (8 logical CPUs), macOS 14.5, `darwin/arm64`.

- `icm`: this repository's engine built by `make bench-compare` (`bin/icm`)
- Graphify: `graphify 0.9.130` from its official repository
- Corpus: 64 generated Go packages, 321 files, 3,772 lines
- `icm` graph: 1,278 nodes, 1,404 edges, 320 files
- Graphify graph: 1,088 nodes, 2,296 links, 321 files
- Warm-up: 3 runs per query workload and 1 cold ingest run
- Timed runs: 15 per query workload and 5 per ingest
- Primary metric: median wall-clock time for the complete CLI command, including process start and graph load

The same corpus is generated twice from the same deterministic generator, once for each tool, so their `graphify-out/` files do not collide. Graph counts differ because the tools use different extraction models; both parse the same Go source files.

| Workload | Category | What it measures | Graphify median (ms) | icm median (ms) | Speedup (Graphify / icm) |
|---|---|---|---:|---:|---:|
| `ingest` | ingest/index | cold code-only build after removing graphify-out | 741.402 | 25.958 | 28.56x |
| `query-keyword` | keyword search | BFS query for the exact symbol RetryBilling000Queue | 132.377 | 12.238 | 10.82x |
| `query-natural` | semantic-style search | BFS query for the multi-word question "billing retry queue pipeline" | 138.687 | 11.965 | 11.59x |
| `query-dfs` | traversal | DFS query for RetryBilling000Queue | 132.756 | 12.242 | 10.84x |
| `explain` | context assembly | node context and neighbors for RetryBilling000Queue | 129.318 | 11.029 | 11.72x |
| `path` | traversal | undirected shortest path from StartBilling000Service to RetryBilling000Queue | 132.535 | 11.421 | 11.60x |
| `affected` | reverse traversal | reverse impact traversal for RetryBilling000Queue at depth 3 | 128.305 | 10.973 | 11.69x |
| `god-nodes` | ranking | top 10 most connected nodes | 140.198 | 11.310 | 12.40x |

A speedup above `1.00x` means `icm` was faster. `icm` was faster on all eight workloads, by 10.82x to 28.56x in this run. The raw numbers are saved in [`benchmark-results.json`](benchmark-results.json).

![icm vs Graphify benchmark comparison](assets/benchmarks.jpg)

Timing runs vary with hardware and system load. Rerun `make bench-compare` on your machine to reproduce the table.

## Methodology

The runner generates a deterministic corpus with 64 packages. Each package has five Go files with types, functions, calls, imports, comments, and a call chain across packages. It then:

1. Copies the generated corpus into two work directories.
2. Measures cold ingest by removing `graphify-out/` before every run, then timing `icm graph extract . --code-only` and `graphify extract . --code-only`. The run fails if either command exits non-zero or does not write `graphify-out/graph.json`.
3. Uses each tool's own generated graph for its query workloads. Each command receives its graph through `--graph` with an absolute path.
4. Validates every workload once before timing. The run fails if a command exits non-zero or prints nothing.
5. Runs warm-up iterations, then timed iterations with output discarded, and reports the median wall-clock time.

The runner returns a non-zero exit code when either CLI is missing, a command fails, or an expected graph file is missing. It never fills in estimated numbers.

### Scope and fairness notes

- Both tools run in code-only mode. This is the deterministic mode that needs no model provider or API key. Graphify's full extraction of docs, papers, and images needs a model backend, so it is outside this comparison.
- The `query-keyword` and `query-natural` workloads both exercise token matching over node labels and related fields. Neither CLI runs an embedding or vector search in code-only mode. `query-natural` uses a multi-word natural-language question to exercise semantic-style matching; do not read it as an embedding benchmark.
- Graphify's query defaults to depth 2 and a 2,000-token budget; it receives `--budget 2000` explicitly. `icm` receives `--budget 2000` and uses its default traversal, which has no depth cap. Both operate on the same source corpus, but their extracted node and edge counts differ as stated above.
- Graphify `explain` lists at most 20 connections by default; `icm graph explain` lists all outgoing and incoming edges. The comparison includes that difference.
- Graphify writes its own manifest and analysis files during ingest; `icm` writes `graph.json`, `GRAPH_REPORT.md`, and `graph.html` during ingest. Both are timed as complete commands.

### Reproduce

Install the Graphify CLI from [Graphify-Labs/graphify](https://github.com/Graphify-Labs/graphify) and put `graphify` on `PATH`, or pass its full path with `GRAPHIFY`:

```bash
make bench-compare
GRAPHIFY=/path/to/graphify make bench-compare
```

Optional settings:

```bash
make bench-compare BENCH_PACKAGES=64 BENCH_WARMUP=3 BENCH_ITERATIONS=15 BENCH_INGEST_ITERATIONS=5
```

The target builds `bin/icm` and runs the Go harness. You can also run the harness directly:

```bash
go run ./tools/graphbench -icm ./bin/icm -graphify graphify -json results.json -markdown table.md
```

## Internal engine benchmarks and optimization

The comparison above measures complete CLI commands. Since graph load and process start dominate those numbers, the query, context, traversal, and clustering hot paths were also profiled with Go benchmarks on a 1,278-node generated graph.

`icm graph benchmark --iterations 30` on that graph before and after the changes:

| Operation | Before (ms) | After (ms) | Speedup |
|---|---:|---:|---:|
| `load` | 6.819 | 6.673 | 1.02x |
| `query-bfs` | 8.456 | 8.049 | 1.05x |
| `query-dfs` | 8.510 | 8.081 | 1.05x |
| `explain` | 7.340 | 7.277 | 1.01x |
| `path` | 8.448 | 8.164 | 1.03x |
| `affected` | 7.526 | 7.423 | 1.01x |
| `cluster` | 2.093 | 1.567 | 1.34x |

All of these operations include loading the graph file. The improvements come from these changes in the engine:

- **Node search**: removed the per-node joined lowercase haystack allocation. Tokens are checked against label, ID, file, and kind directly with the same scoring rules.
- **Query traversal**: removed sorting of every node's adjacency list, which did not change result order; neighbors are still sorted before traversal and duplicates are compacted. Maps are pre-sized.
- **Explain**: collects outgoing and incoming edges in one pass over the edge list instead of scanning the full edge list twice.
- **Path and affected**: pre-size maps and use an index-based queue.
- **Clustering**: precomputes adjacency slices once, reuses a count map across rounds, and removes neighbor and candidate-key sorting. Tie-breaking uses the same `(count, candidate ID)` rule, and the resulting communities are identical.
- **Edge keys**: builds the deduplication key with string concatenation and `strconv.Itoa` instead of `strings.Join` and `fmt.Sprint`.

Go benchmarks (`go test -bench BenchmarkGraph -benchmem ./cmd/icm`) confirm fewer allocations on the 200-node benchmark graph: query BFS dropped from 7,702 to 6,720 allocations/op, query DFS from 7,503 to 6,521, and clustering dropped from about 253 µs to 202 µs on that graph.

The optimized engine produced byte-identical output to the previous binary for `query`, natural-language `query`, `query --dfs`, `explain`, `path`, `affected`, `god-nodes`, and `cluster-only` on the generated graph. `go test -race ./...` and `make docs-check` pass.
