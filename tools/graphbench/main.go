// Command graphbench runs the icm graph engine and the Graphify CLI on the
// same generated Go corpus and records median wall-clock times side by side.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	defaultPackages         = 64
	defaultWarmup           = 3
	defaultIterations       = 15
	defaultIngestIterations = 5
	commandTimeout          = 2 * time.Minute
)

type options struct {
	graphify         string
	icm              string
	packages         int
	warmup           int
	iterations       int
	ingestIterations int
	jsonOut          string
	markdownOut      string
	keep             bool
}

type timing struct {
	MedianMS float64 `json:"median_ms"`
	MeanMS   float64 `json:"mean_ms"`
	MinMS    float64 `json:"min_ms"`
	MaxMS    float64 `json:"max_ms"`
	Runs     int     `json:"runs"`
}

type workload struct {
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	Graphify    []string `json:"-"`
	Icm         []string `json:"-"`
}

type result struct {
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Graphify    timing  `json:"graphify"`
	Icm         timing  `json:"icm"`
	Speedup     float64 `json:"speedup"`
}

type graphStats struct {
	Nodes int `json:"nodes"`
	Edges int `json:"edges"`
	Files int `json:"files"`
}

type report struct {
	GeneratedAt       string     `json:"generated_at"`
	Platform          string     `json:"platform"`
	CPUs              int        `json:"cpus"`
	IcmVersion        string     `json:"icm_version"`
	GraphifyVersion   string     `json:"graphify_version"`
	Packages          int        `json:"packages"`
	Files             int        `json:"files"`
	Lines             int        `json:"lines"`
	Warmup            int        `json:"warmup"`
	IngestWarmup      int        `json:"ingest_warmup"`
	Iterations        int        `json:"iterations"`
	IngestIterations  int        `json:"ingest_iterations"`
	IcmGraph          graphStats `json:"icm_graph"`
	GraphifyGraph     graphStats `json:"graphify_graph"`
	GraphifyGraphPath string     `json:"-"`
	IcmGraphPath      string     `json:"-"`
	Results           []result   `json:"results"`
}

func main() {
	var opt options
	flag.StringVar(&opt.graphify, "graphify", envOr("GRAPHIFY", "graphify"), "path to the graphify CLI")
	flag.StringVar(&opt.icm, "icm", "./bin/icm", "path to the icm binary")
	flag.IntVar(&opt.packages, "packages", defaultPackages, "number of generated Go packages")
	flag.IntVar(&opt.warmup, "warmup", defaultWarmup, "warm-up runs for each query workload")
	flag.IntVar(&opt.iterations, "iterations", defaultIterations, "timed runs for each query workload")
	flag.IntVar(&opt.ingestIterations, "ingest-iterations", defaultIngestIterations, "timed cold ingest runs")
	flag.StringVar(&opt.jsonOut, "json", "", "optional path for JSON output")
	flag.StringVar(&opt.markdownOut, "markdown", "", "optional path for the Markdown table")
	flag.BoolVar(&opt.keep, "keep", false, "keep the temporary corpus and graphs")
	flag.Parse()

	if opt.packages < 1 || opt.warmup < 0 || opt.iterations < 1 || opt.ingestIterations < 1 {
		fatal(errors.New("packages and iterations must be positive; warmup must be non-negative"))
	}
	graphifyPath, err := resolveExecutable(opt.graphify)
	if err != nil {
		fatal(fmt.Errorf("graphify CLI not found (%q); install Graphify from https://github.com/Graphify-Labs/graphify or set GRAPHIFY: %w", opt.graphify, err))
	}
	icmPath, err := resolveExecutable(opt.icm)
	if err != nil {
		fatal(fmt.Errorf("icm binary not found (%q); run make build or pass -icm: %w", opt.icm, err))
	}

	tmp, err := os.MkdirTemp("", "icm-graphbench-*")
	if err != nil {
		fatal(err)
	}
	if opt.keep {
		fmt.Fprintf(os.Stderr, "kept corpus at %s\n", tmp)
	} else {
		defer os.RemoveAll(tmp)
	}
	// Do not name either work directory "icm": icm treats the parent of an
	// "icm" directory as the project root when resolving its own root.
	icmWork := filepath.Join(tmp, "work-icm")
	graphifyWork := filepath.Join(tmp, "work-graphify")
	files, lines, err := generateCorpus(icmWork, opt.packages)
	if err != nil {
		fatal(err)
	}
	if _, _, err := generateCorpus(graphifyWork, opt.packages); err != nil {
		fatal(err)
	}

	icmVersion, err := commandOutput(icmPath, "version")
	if err != nil {
		fatal(fmt.Errorf("cannot run icm version: %w", err))
	}
	graphifyVersion, err := commandOutput(graphifyPath, "--version")
	if err != nil {
		fatal(fmt.Errorf("cannot run graphify --version: %w", err))
	}

	fmt.Fprintln(os.Stderr, "running cold ingest for icm and Graphify...")
	ingestWarmup := 1
	if opt.warmup == 0 {
		ingestWarmup = 0
	}
	icmIngest, err := measureIngest(icmPath, []string{"graph", "extract", ".", "--code-only"}, icmWork, ingestWarmup, opt.ingestIterations)
	if err != nil {
		fatal(fmt.Errorf("icm ingest failed: %w", err))
	}
	graphifyIngest, err := measureIngest(graphifyPath, []string{"extract", ".", "--code-only"}, graphifyWork, ingestWarmup, opt.ingestIterations)
	if err != nil {
		fatal(fmt.Errorf("Graphify ingest failed: %w", err))
	}

	icmGraphPath := filepath.Join(icmWork, "graphify-out", "graph.json")
	graphifyGraphPath := filepath.Join(graphifyWork, "graphify-out", "graph.json")
	icmStats, err := readGraphStats(icmGraphPath, "edges")
	if err != nil {
		fatal(fmt.Errorf("read icm graph: %w", err))
	}
	graphifyStats, err := readGraphStats(graphifyGraphPath, "links")
	if err != nil {
		fatal(fmt.Errorf("read Graphify graph: %w", err))
	}

	anchor := "Billing000"
	workloads := []workload{
		{
			Name:        "query-keyword",
			Category:    "keyword search",
			Description: "BFS query for the exact symbol RetryBilling000Queue",
			Graphify:    []string{"query", "Retry" + anchor + "Queue", "--graph", graphifyGraphPath, "--budget", "2000"},
			Icm:         []string{"graph", "query", "Retry" + anchor + "Queue", "--budget", "2000", "--graph", icmGraphPath},
		},
		{
			Name:        "query-natural",
			Category:    "semantic-style search",
			Description: "BFS query for the multi-word question \"billing retry queue pipeline\"",
			Graphify:    []string{"query", "billing retry queue pipeline", "--graph", graphifyGraphPath, "--budget", "2000"},
			Icm:         []string{"graph", "query", "billing retry queue pipeline", "--budget", "2000", "--graph", icmGraphPath},
		},
		{
			Name:        "query-dfs",
			Category:    "traversal",
			Description: "DFS query for RetryBilling000Queue",
			Graphify:    []string{"query", "Retry" + anchor + "Queue", "--dfs", "--graph", graphifyGraphPath, "--budget", "2000"},
			Icm:         []string{"graph", "query", "Retry" + anchor + "Queue", "--dfs", "--budget", "2000", "--graph", icmGraphPath},
		},
		{
			Name:        "explain",
			Category:    "context assembly",
			Description: "node context and neighbors for RetryBilling000Queue",
			Graphify:    []string{"explain", "Retry" + anchor + "Queue", "--graph", graphifyGraphPath},
			Icm:         []string{"graph", "explain", "Retry" + anchor + "Queue", "--graph", icmGraphPath},
		},
		{
			Name:        "path",
			Category:    "traversal",
			Description: "undirected shortest path from StartBilling000Service to RetryBilling000Queue",
			Graphify:    []string{"path", "Start" + anchor + "Service", "Retry" + anchor + "Queue", "--undirected", "--graph", graphifyGraphPath},
			Icm:         []string{"graph", "path", "Start" + anchor + "Service", "Retry" + anchor + "Queue", "--undirected", "--graph", icmGraphPath},
		},
		{
			Name:        "affected",
			Category:    "reverse traversal",
			Description: "reverse impact traversal for RetryBilling000Queue at depth 3",
			Graphify:    []string{"affected", "Retry" + anchor + "Queue", "--depth", "3", "--graph", graphifyGraphPath},
			Icm:         []string{"graph", "affected", "Retry" + anchor + "Queue", "--depth", "3", "--graph", icmGraphPath},
		},
		{
			Name:        "god-nodes",
			Category:    "ranking",
			Description: "top 10 most connected nodes",
			Graphify:    []string{"god-nodes", "--top", "10", "--graph", graphifyGraphPath},
			Icm:         []string{"graph", "god-nodes", "--limit", "10", "--graph", icmGraphPath},
		},
	}

	res := []result{{
		Name:        "ingest",
		Category:    "ingest/index",
		Description: "cold code-only build after removing graphify-out",
		Graphify:    graphifyIngest,
		Icm:         icmIngest,
		Speedup:     speedup(graphifyIngest, icmIngest),
	}}
	for _, w := range workloads {
		fmt.Fprintf(os.Stderr, "timing %s...\n", w.Name)
		if _, err := runChecked(icmPath, w.Icm, icmWork); err != nil {
			fatal(fmt.Errorf("%s icm validation failed: %w", w.Name, err))
		}
		if _, err := runChecked(graphifyPath, w.Graphify, graphifyWork); err != nil {
			fatal(fmt.Errorf("%s Graphify validation failed: %w", w.Name, err))
		}
		icmTiming, err := measure(icmPath, w.Icm, icmWork, opt.warmup, opt.iterations)
		if err != nil {
			fatal(fmt.Errorf("%s icm timing failed: %w", w.Name, err))
		}
		graphifyTiming, err := measure(graphifyPath, w.Graphify, graphifyWork, opt.warmup, opt.iterations)
		if err != nil {
			fatal(fmt.Errorf("%s Graphify timing failed: %w", w.Name, err))
		}
		res = append(res, result{
			Name:        w.Name,
			Category:    w.Category,
			Description: w.Description,
			Graphify:    graphifyTiming,
			Icm:         icmTiming,
			Speedup:     speedup(graphifyTiming, icmTiming),
		})
	}

	rep := report{
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
		Platform:          runtime.GOOS + "/" + runtime.GOARCH,
		CPUs:              runtime.NumCPU(),
		IcmVersion:        strings.TrimSpace(icmVersion),
		GraphifyVersion:   strings.TrimSpace(graphifyVersion),
		Packages:          opt.packages,
		Files:             files,
		Lines:             lines,
		Warmup:            opt.warmup,
		IngestWarmup:      ingestWarmup,
		Iterations:        opt.iterations,
		IngestIterations:  opt.ingestIterations,
		IcmGraph:          icmStats,
		GraphifyGraph:     graphifyStats,
		GraphifyGraphPath: graphifyGraphPath,
		IcmGraphPath:      icmGraphPath,
		Results:           res,
	}
	printReport(rep)
	if opt.markdownOut != "" {
		if err := os.WriteFile(opt.markdownOut, []byte(markdownTable(res)), 0o644); err != nil {
			fatal(err)
		}
	}
	if opt.jsonOut != "" {
		data, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fatal(err)
		}
		data = append(data, '\n')
		if err := os.WriteFile(opt.jsonOut, data, 0o644); err != nil {
			fatal(err)
		}
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func resolveExecutable(name string) (string, error) {
	if strings.ContainsRune(name, filepath.Separator) {
		abs, err := filepath.Abs(name)
		if err != nil {
			return "", err
		}
		if info, err := os.Stat(abs); err != nil || info.IsDir() {
			return "", fmt.Errorf("not an executable file")
		}
		return abs, nil
	}
	return exec.LookPath(name)
}

func commandOutput(path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func generateCorpus(dir string, packages int) (files, lines int, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, 0, err
	}
	write := func(rel, content string) error {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		files++
		lines += strings.Count(content, "\n")
		return os.WriteFile(p, []byte(content), 0o644)
	}
	if err := write("go.mod", "module benchcorpus\n\ngo 1.24.0\n"); err != nil {
		return 0, 0, err
	}
	domains := []string{"Billing", "Auth", "Search", "Cache", "Notify", "Inventory", "Session", "Scheduler", "Payment", "Report", "Audit", "Webhook"}
	type pkgInfo struct {
		name, prefix, domain string
	}
	infos := make([]pkgInfo, packages)
	for i := 0; i < packages; i++ {
		infos[i] = pkgInfo{
			name:   fmt.Sprintf("pkg%03d", i),
			prefix: fmt.Sprintf("%s%03d", domains[i%len(domains)], i),
			domain: strings.ToLower(domains[i%len(domains)]),
		}
	}
	for i, p := range infos {
		dir := p.name
		types := fmt.Sprintf(`package %s

// NOTE: generated benchmark corpus types for %s.
type %sRequest struct {
	ID string
}

type %sResult struct {
	ID string
	OK bool
}
`, p.name, p.prefix, p.prefix, p.prefix)
		pipeline := fmt.Sprintf(`package %s

// NOTE: %s retry pipeline keeps failures isolated.
func Run%sPipeline(req %sRequest) %sResult {
	res := Validate%sRequest(req)
	res = Retry%sQueue(req)
	return res
}

func Validate%sRequest(req %sRequest) %sResult {
	return %sResult{ID: req.ID, OK: true}
}

func Retry%sQueue(req %sRequest) %sResult {
	return %sResult{ID: req.ID, OK: true}
}
`, p.name, p.domain, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix)
		handler := fmt.Sprintf(`package %s

func Handle%sRequest(req %sRequest) %sResult {
	res := Run%sPipeline(req)
	Emit%sEvent(res)
	return res
}

func Emit%sEvent(res %sResult) {}
`, p.name, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix)
		service := fmt.Sprintf(`package %s

`, p.name)
		if i > 0 {
			prev := infos[i-1]
			service += fmt.Sprintf("import prev %q\n\n", "benchcorpus/"+prev.name)
			service += fmt.Sprintf(`func Start%sService(req %sRequest) %sResult {
	_ = prev.Handle%sRequest(prev.%sRequest{})
	return Handle%sRequest(req)
}

func Stop%sService() {}

func Link%sTo%s() {
	Start%sService(%sRequest{})
}
`, p.prefix, p.prefix, p.prefix, prev.prefix, prev.prefix, p.prefix, p.prefix, p.prefix, prev.prefix, p.prefix, p.prefix)
		} else {
			service += fmt.Sprintf(`func Start%sService(req %sRequest) %sResult {
	return Handle%sRequest(req)
}

func Stop%sService() {}
`, p.prefix, p.prefix, p.prefix, p.prefix, p.prefix)
		}
		helpers := fmt.Sprintf(`package %s

func Format%sOutput(res %sResult) string {
	return res.ID
}

func Check%sHealth() bool {
	return true
}
`, p.name, p.prefix, p.prefix, p.prefix)
		for _, f := range []struct{ name, content string }{
			{"types.go", types},
			{"pipeline.go", pipeline},
			{"handler.go", handler},
			{"service.go", service},
			{"helpers.go", helpers},
		} {
			if err := write(dir+"/"+f.name, f.content); err != nil {
				return 0, 0, err
			}
		}
	}
	return files, lines, nil
}

func runChecked(path string, args []string, dir string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	start := time.Now()
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("timed out after %s: %s %s", commandTimeout, path, strings.Join(args, " "))
	}
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", path, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	if strings.TrimSpace(stdout.String()) == "" {
		return "", fmt.Errorf("%s %s exited 0 with empty output after %s", path, strings.Join(args, " "), time.Since(start).Round(time.Millisecond))
	}
	return stdout.String(), nil
}

func measure(path string, args []string, dir string, warmup, iterations int) (timing, error) {
	for i := 0; i < warmup; i++ {
		if _, err := runChecked(path, args, dir); err != nil {
			return timing{}, err
		}
	}
	durations := make([]time.Duration, 0, iterations)
	for i := 0; i < iterations; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "LC_ALL=C")
		var stderr bytes.Buffer
		cmd.Stdout = io.Discard
		cmd.Stderr = &stderr
		start := time.Now()
		err := cmd.Run()
		elapsed := time.Since(start)
		cancel()
		if err != nil {
			return timing{}, fmt.Errorf("%s %s: %w: %s", path, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
		}
		durations = append(durations, elapsed)
	}
	return summarize(durations), nil
}

func measureIngest(path string, args []string, dir string, warmup, iterations int) (timing, error) {
	outDir := filepath.Join(dir, "graphify-out")
	run := func() (time.Duration, error) {
		if err := os.RemoveAll(outDir); err != nil {
			return 0, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "NO_COLOR=1", "TERM=dumb", "LC_ALL=C")
		var stderr bytes.Buffer
		cmd.Stdout = io.Discard
		cmd.Stderr = &stderr
		start := time.Now()
		err := cmd.Run()
		elapsed := time.Since(start)
		cancel()
		if err != nil {
			return 0, fmt.Errorf("%s %s: %w: %s", path, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
		}
		if _, err := os.Stat(filepath.Join(outDir, "graph.json")); err != nil {
			return 0, fmt.Errorf("%s %s did not write graphify-out/graph.json", path, strings.Join(args, " "))
		}
		return elapsed, nil
	}
	for i := 0; i < warmup; i++ {
		if _, err := run(); err != nil {
			return timing{}, err
		}
	}
	durations := make([]time.Duration, 0, iterations)
	for i := 0; i < iterations; i++ {
		elapsed, err := run()
		if err != nil {
			return timing{}, err
		}
		durations = append(durations, elapsed)
	}
	return summarize(durations), nil
}

func summarize(durations []time.Duration) timing {
	if len(durations) == 0 {
		return timing{}
	}
	sorted := append([]time.Duration(nil), durations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var total time.Duration
	for _, d := range sorted {
		total += d
	}
	mid := len(sorted) / 2
	median := sorted[mid]
	if len(sorted)%2 == 0 {
		median = (sorted[mid-1] + sorted[mid]) / 2
	}
	return timing{
		MedianMS: float64(median) / float64(time.Millisecond),
		MeanMS:   float64(total) / float64(len(sorted)) / float64(time.Millisecond),
		MinMS:    float64(sorted[0]) / float64(time.Millisecond),
		MaxMS:    float64(sorted[len(sorted)-1]) / float64(time.Millisecond),
		Runs:     len(sorted),
	}
}

func speedup(graphify, icm timing) float64 {
	if icm.MedianMS == 0 {
		return 0
	}
	return graphify.MedianMS / icm.MedianMS
}

func readGraphStats(path, edgeKey string) (graphStats, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return graphStats{}, err
	}
	var raw struct {
		Nodes []json.RawMessage `json:"nodes"`
		Edges []json.RawMessage `json:"edges"`
		Links []json.RawMessage `json:"links"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return graphStats{}, err
	}
	edges := raw.Edges
	if edgeKey == "links" {
		edges = raw.Links
	}
	// Count distinct source files for both formats.
	var nodes []struct {
		File       string `json:"file"`
		SourceFile string `json:"source_file"`
	}
	if err := json.Unmarshal(data, &struct {
		Nodes *[]struct {
			File       string `json:"file"`
			SourceFile string `json:"source_file"`
		} `json:"nodes"`
	}{Nodes: &nodes}); err != nil {
		return graphStats{}, err
	}
	files := map[string]bool{}
	for _, n := range nodes {
		f := n.File
		if f == "" {
			f = n.SourceFile
		}
		if f != "" {
			files[f] = true
		}
	}
	return graphStats{Nodes: len(raw.Nodes), Edges: len(edges), Files: len(files)}, nil
}

func printReport(rep report) {
	fmt.Println("Graph benchmark comparison")
	fmt.Printf("  generated: %s\n", rep.GeneratedAt)
	fmt.Printf("  platform: %s, %d CPUs\n", rep.Platform, rep.CPUs)
	fmt.Printf("  icm: %s\n", rep.IcmVersion)
	fmt.Printf("  Graphify: %s\n", rep.GraphifyVersion)
	fmt.Printf("  corpus: %d Go packages, %d files, %d lines\n", rep.Packages, rep.Files, rep.Lines)
	fmt.Printf("  icm graph: %d nodes, %d edges, %d files\n", rep.IcmGraph.Nodes, rep.IcmGraph.Edges, rep.IcmGraph.Files)
	fmt.Printf("  Graphify graph: %d nodes, %d links, %d files\n", rep.GraphifyGraph.Nodes, rep.GraphifyGraph.Edges, rep.GraphifyGraph.Files)
	fmt.Printf("  warm-up: %d runs per query workload, %d cold ingest run\n", rep.Warmup, rep.IngestWarmup)
	fmt.Printf("  timed runs: %d per query workload, %d per ingest\n\n", rep.Iterations, rep.IngestIterations)
	fmt.Println(markdownTable(rep.Results))
}

func markdownTable(results []result) string {
	var b strings.Builder
	b.WriteString("| Workload | Category | What it measures | Graphify median (ms) | icm median (ms) | Speedup (Graphify / icm) |\n")
	b.WriteString("|---|---|---|---:|---:|---:|\n")
	for _, r := range results {
		fmt.Fprintf(&b, "| `%s` | %s | %s | %.3f | %.3f | %.2fx |\n", r.Name, r.Category, r.Description, r.Graphify.MedianMS, r.Icm.MedianMS, r.Speedup)
	}
	return b.String()
}
