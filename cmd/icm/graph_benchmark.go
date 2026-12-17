package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

type graphBenchOp struct {
	Name  string        `json:"name"`
	Iters int           `json:"iterations"`
	Avg   time.Duration `json:"-"`
	Min   time.Duration `json:"-"`
	Max   time.Duration `json:"-"`
	AvgNS int64         `json:"avg_ns"`
	MinNS int64         `json:"min_ns"`
	MaxNS int64         `json:"max_ns"`
	Error string        `json:"error,omitempty"`
}

type graphBenchResult struct {
	Path       string         `json:"path"`
	Iterations int            `json:"iterations"`
	Stats      GraphStats     `json:"stats"`
	Operations []graphBenchOp `json:"operations"`
}

func (a *app) cmdGraphBenchmark(root string, args []string) int {
	graphPath := ""
	iterStr := ""
	asJSON := false
	pos, err := parseGraphFlags(args,
		map[string]*string{"graph": &graphPath, "iterations": &iterStr},
		map[string]*bool{"json": &asJSON},
		nil,
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	_ = pos
	iterations := 20
	if iterStr != "" {
		iterations, err = strconv.Atoi(iterStr)
		if err != nil || iterations <= 0 {
			fmt.Fprintln(a.stderr, "error: --iterations must be a positive integer")
			return 2
		}
	}
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}

	bench := *a
	bench.stdout = io.Discard
	bench.stderr = io.Discard

	seed := ""
	if len(g.Nodes) > 0 {
		seed = g.Nodes[0].ID
	}
	pathFrom, pathTo := "", ""
	if len(g.Edges) > 0 {
		pathFrom, pathTo = g.Edges[0].Source, g.Edges[0].Target
	} else if len(g.Nodes) > 1 {
		pathFrom, pathTo = g.Nodes[0].ID, g.Nodes[1].ID
	}
	affectedSeed := pathTo
	if affectedSeed == "" {
		affectedSeed = seed
	}

	ops := []struct {
		name string
		fn   func() error
	}{
		{"load", func() error {
			_, err := a.loadGraphFile(path)
			return err
		}},
		{"query-bfs", func() error {
			if seed == "" {
				return nil
			}
			if code := bench.cmdGraphQuery(root, []string{seed, "--graph", path}); code != 0 {
				return fmt.Errorf("exit %d", code)
			}
			return nil
		}},
		{"query-dfs", func() error {
			if seed == "" {
				return nil
			}
			if code := bench.cmdGraphQuery(root, []string{seed, "--dfs", "--graph", path}); code != 0 {
				return fmt.Errorf("exit %d", code)
			}
			return nil
		}},
		{"explain", func() error {
			if seed == "" {
				return nil
			}
			if code := bench.cmdGraphExplain(root, []string{seed, "--graph", path}); code != 0 {
				return fmt.Errorf("exit %d", code)
			}
			return nil
		}},
		{"path", func() error {
			if pathFrom == "" || pathTo == "" {
				return nil
			}
			if code := bench.cmdGraphPath(root, []string{pathFrom, pathTo, "--undirected", "--graph", path}); code != 0 {
				return fmt.Errorf("exit %d", code)
			}
			return nil
		}},
		{"affected", func() error {
			if affectedSeed == "" {
				return nil
			}
			if code := bench.cmdGraphAffected(root, []string{affectedSeed, "--depth", "3", "--graph", path}); code != 0 {
				return fmt.Errorf("exit %d", code)
			}
			return nil
		}},
		{"cluster", func() error {
			cp := &Graph{
				Version:     g.Version,
				GeneratedAt: g.GeneratedAt,
				Root:        g.Root,
				Nodes:       append([]GraphNode(nil), g.Nodes...),
				Edges:       append([]GraphEdge(nil), g.Edges...),
			}
			clusterGraph(cp, false)
			return nil
		}},
		{"report", func() error {
			_ = renderGraphReport(g)
			return nil
		}},
		{"html", func() error {
			_ = renderGraphHTML(g)
			return nil
		}},
		{"json-marshal", func() error {
			_, err := json.Marshal(g)
			return err
		}},
		{"save", func() error {
			tmp := filepath.Join(graphOutDir(root), ".benchmark.tmp.json")
			if err := a.saveGraphFile(tmp, g); err != nil {
				return err
			}
			_ = a.fs.Remove(tmp)
			return nil
		}},
	}

	res := graphBenchResult{Path: path, Iterations: iterations, Stats: g.Stats}
	for _, op := range ops {
		bo := graphBenchOp{Name: op.name, Iters: iterations}
		var total time.Duration
		for i := 0; i < iterations; i++ {
			start := time.Now()
			err := op.fn()
			elapsed := time.Since(start)
			if err != nil {
				bo.Error = err.Error()
				break
			}
			if i == 0 || elapsed < bo.Min {
				bo.Min = elapsed
			}
			if elapsed > bo.Max {
				bo.Max = elapsed
			}
			total += elapsed
		}
		if bo.Error == "" {
			bo.Avg = total / time.Duration(iterations)
		}
		bo.AvgNS = bo.Avg.Nanoseconds()
		bo.MinNS = bo.Min.Nanoseconds()
		bo.MaxNS = bo.Max.Nanoseconds()
		res.Operations = append(res.Operations, bo)
	}

	if asJSON {
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, string(data))
		return 0
	}
	fmt.Fprintf(a.stdout, "Graph benchmark: %s\n", path)
	fmt.Fprintf(a.stdout, "  files: %d\n  nodes: %d\n  edges: %d\n  communities: %d\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges, g.Stats.Communities)
	fmt.Fprintf(a.stdout, "  iterations: %d\n", iterations)
	langs := make([]string, 0, len(g.Stats.Languages))
	for l := range g.Stats.Languages {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, l := range langs {
		fmt.Fprintf(a.stdout, "  language %s: %d nodes\n", l, g.Stats.Languages[l])
	}
	rels := make([]string, 0, len(g.Stats.Relations))
	for r := range g.Stats.Relations {
		rels = append(rels, r)
	}
	sort.Strings(rels)
	for _, r := range rels {
		fmt.Fprintf(a.stdout, "  relation %s: %d edges\n", r, g.Stats.Relations[r])
	}
	fmt.Fprintln(a.stdout, "\nOperations (avg / min / max):")
	for _, op := range res.Operations {
		if op.Error != "" {
			fmt.Fprintf(a.stdout, "  %-14s error: %s\n", op.Name, op.Error)
			continue
		}
		fmt.Fprintf(a.stdout, "  %-14s %-12s %-12s %-12s\n", op.Name, op.Avg.Round(time.Nanosecond), op.Min.Round(time.Nanosecond), op.Max.Round(time.Nanosecond))
	}
	return 0
}
