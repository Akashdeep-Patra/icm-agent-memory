package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func parseGraphFlags(args []string, values map[string]*string, bools map[string]*bool, multis map[string]*[]string) ([]string, error) {
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "--") || arg == "--" {
			pos = append(pos, arg)
			continue
		}
		name := strings.TrimPrefix(arg, "--")
		val := ""
		hasVal := false
		if idx := strings.IndexByte(name, '='); idx >= 0 {
			val = name[idx+1:]
			name = name[:idx]
			hasVal = true
		}
		if p, ok := bools[name]; ok {
			if hasVal {
				b, err := strconv.ParseBool(val)
				if err != nil {
					return nil, fmt.Errorf("invalid value for --%s: %s", name, val)
				}
				*p = b
			} else {
				*p = true
			}
			continue
		}
		if p, ok := values[name]; ok {
			if !hasVal {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("missing value for --%s", name)
				}
				i++
				val = args[i]
			}
			*p = val
			continue
		}
		if p, ok := multis[name]; ok {
			if !hasVal {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("missing value for --%s", name)
				}
				i++
				val = args[i]
			}
			*p = append(*p, val)
			continue
		}
		return nil, fmt.Errorf("unknown flag: --%s", name)
	}
	return pos, nil
}

func (a *app) graphUsage() {
	fmt.Fprint(a.stdout, `icm graph - built-in Go knowledge graph and visualization

Usage: icm graph <command> [args]

Build and explore:
  update [path] [--no-cluster] [--no-viz] [--out DIR]
                              Scan code, docs, notes, and lessons; write graph.json, GRAPH_REPORT.md, graph.html
  extract [path] [--code-only] [--deep] [--out DIR]
                              Extract a graph locally (alias of update with code-only/deep options)
  watch [path] [--interval 2s] [--once]
                              Rebuild the graph when files change
  serve [path] [--port 8765] [--interval 2s] [--watch=false]
                              Start a live local dashboard and rebuild on file changes
  cluster-only [path] [--no-label] [--no-viz] [--graph PATH]
                              Recompute communities and outputs from an existing graph
  label [path] [--graph PATH] Label communities locally

Query:
  query "<question>" [--budget N] [--dfs] [--seed X] [--context C] [--graph PATH]
  explain <symbol> [--graph PATH]
  path <from> <to> [--undirected] [--graph PATH]
  affected <symbol> [--depth N] [--relation R] [--graph PATH]
  god-nodes [--limit N] [--graph PATH]
  tree [--graph PATH]
  benchmark [--iterations N] [--json] [--graph PATH]
                              Measure load, query, traversal, clustering, and export speed

Work memory and exports:
  export <format> [--graph PATH] [--out PATH]
                              Formats: html, callflow-html, wiki, obsidian, svg, graphml, neo4j, falkordb, json
  save-result "<text>"        Save a work result to graphify-out/memory/RESULTS.md
  reflect "<text>"            Save a reflection to graphify-out/memory/REFLECTIONS.md

Many repositories and utilities:
  merge-graphs <graph.json>... [--out PATH]
  global [path] [--out PATH]  Build or merge a global graph
  status [--graph PATH]       Show graph file and counts
  provider                    Show the local extraction provider
  check-update [--json]       Check GitHub Releases for a newer stable CLI release
  clone <url> [dest] [--no-graph]
                              Clone a repository with git, then build its graph
  hook install|uninstall      Manage the optional post-commit cleanup hook
`)
}

func (a *app) cmdGraph(root string, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.graphUsage()
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "update", "extract":
		return a.cmdGraphUpdate(root, sub, rest)
	case "watch":
		return a.cmdGraphWatch(root, rest)
	case "serve":
		return a.cmdGraphServe(root, rest)
	case "cluster-only":
		return a.cmdGraphClusterOnly(root, rest)
	case "label":
		return a.cmdGraphLabel(root, rest)
	case "query":
		return a.cmdGraphQuery(root, rest)
	case "explain":
		return a.cmdGraphExplain(root, rest)
	case "path":
		return a.cmdGraphPath(root, rest)
	case "affected":
		return a.cmdGraphAffected(root, rest)
	case "god-nodes":
		return a.cmdGraphGodNodes(root, rest)
	case "tree":
		return a.cmdGraphTree(root, rest)
	case "benchmark":
		return a.cmdGraphBenchmark(root, rest)
	case "export":
		return a.cmdGraphExport(root, rest)
	case "save-result":
		return a.cmdGraphWorkMemory(root, "save-result", rest)
	case "reflect":
		return a.cmdGraphWorkMemory(root, "reflect", rest)
	case "merge-graphs":
		return a.cmdGraphMerge(root, rest)
	case "global":
		return a.cmdGraphGlobal(root, rest)
	case "status":
		return a.cmdGraphStatus(root, rest)
	case "provider":
		fmt.Fprintln(a.stdout, "local (built-in Go extractor; no network or API key)")
		return 0
	case "check-update":
		return a.cmdCheckUpdate(rest)
	case "clone":
		return a.cmdGraphClone(root, rest)
	case "hook":
		return a.cmdHook(root, rest)
	default:
		fmt.Fprintf(a.stderr, "error: unknown graph command: %s\n", sub)
		a.graphUsage()
		return 2
	}
}

func (a *app) cmdGraphUpdate(root, sub string, args []string) int {
	return a.withRepoMutationLock(root, func() int { return a.cmdGraphUpdateLocked(root, sub, args) })
}

func (a *app) cmdGraphUpdateLocked(root, sub string, args []string) int {
	noCluster := false
	noViz := false
	codeOnly := sub == "extract"
	deep := false
	outDir := ""
	pos, err := parseGraphFlags(args,
		map[string]*string{"out": &outDir},
		map[string]*bool{"no-cluster": &noCluster, "no-viz": &noViz, "code-only": &codeOnly, "deep": &deep},
		nil,
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	target := ""
	if len(pos) > 1 {
		fmt.Fprintf(a.stderr, "usage: icm graph %s [path] [--no-cluster] [--no-viz] [--code-only] [--deep] [--out DIR]\n", sub)
		return 2
	}
	if len(pos) == 1 {
		target = pos[0]
	}
	opt := graphOptions{NoCluster: noCluster, NoViz: noViz, CodeOnly: codeOnly, Deep: deep, OutDir: outDir}
	g, paths, err := a.runGraphUpdate(root, target, opt)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Graph updated: %d files, %d nodes, %d edges, %d communities\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges, g.Stats.Communities)
	for _, p := range paths {
		fmt.Fprintf(a.stdout, "  wrote %s\n", p)
	}
	a.recordGraphUpdateMetric(root, g.Stats.Files, g.Stats.Nodes, g.Stats.Edges)
	return 0
}

func (a *app) cmdGraphClusterOnly(root string, args []string) int {
	noLabel := false
	noViz := false
	graphPath := ""
	pos, err := parseGraphFlags(args,
		map[string]*string{"graph": &graphPath},
		map[string]*bool{"no-label": &noLabel, "no-viz": &noViz},
		nil,
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	_ = pos
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}
	finalizeGraph(g, graphOptions{NoLabel: noLabel, NoViz: noViz})
	if err := a.saveGraphFile(path, g); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	reportDir := filepath.Dir(path)
	_ = a.writeFileAtomic(filepath.Join(reportDir, "GRAPH_REPORT.md"), []byte(renderGraphReport(g)), 0o644)
	if !noViz {
		_ = a.writeFileAtomic(filepath.Join(reportDir, "graph.html"), []byte(renderGraphHTML(g)), 0o644)
	}
	fmt.Fprintf(a.stdout, "Clustered %d nodes into %d communities: %s\n", len(g.Nodes), len(g.Communities), path)
	return 0
}

func (a *app) cmdGraphLabel(root string, args []string) int {
	graphPath := ""
	pos, err := parseGraphFlags(args, map[string]*string{"graph": &graphPath}, nil, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	_ = pos
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}
	finalizeGraph(g, graphOptions{})
	if err := a.saveGraphFile(path, g); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	for _, c := range g.Communities {
		fmt.Fprintf(a.stdout, "%s: %s (%d nodes)\n", c.ID, c.Label, c.Size)
	}
	return 0
}

func (a *app) cmdGraphExport(root string, args []string) int {
	graphPath := ""
	outPath := ""
	pos, err := parseGraphFlags(args,
		map[string]*string{"graph": &graphPath, "out": &outPath},
		nil, nil,
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintln(a.stderr, "usage: icm graph export <html|callflow-html|wiki|obsidian|svg|graphml|neo4j|falkordb|json> [--graph PATH] [--out PATH]")
		return 2
	}
	format := strings.ToLower(pos[0])
	g, _, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintln(a.stderr, "error: graph not found (run 'icm graph update' first)")
		return 1
	}
	base := graphOutDir(root)
	if outPath == "" {
		switch format {
		case "html":
			outPath = filepath.Join(base, "graph.html")
		case "callflow-html":
			outPath = filepath.Join(base, "callflow.html")
		case "svg":
			outPath = filepath.Join(base, "graph.svg")
		case "graphml":
			outPath = filepath.Join(base, "graph.graphml")
		case "neo4j":
			outPath = filepath.Join(base, "neo4j.cypher")
		case "falkordb":
			outPath = filepath.Join(base, "falkordb.cypher")
		case "wiki":
			outPath = filepath.Join(base, "wiki")
		case "obsidian":
			outPath = filepath.Join(base, "obsidian")
		case "json":
			outPath = filepath.Join(base, "graph.json")
		}
	} else {
		outPath = graphAbs(root, outPath)
	}

	switch format {
	case "html":
		if err := graphWriteFile(a.fs, outPath, []byte(renderGraphHTML(g))); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	case "callflow-html":
		if err := graphWriteFile(a.fs, outPath, []byte(renderCallflowHTML(g))); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	case "svg":
		if err := graphWriteFile(a.fs, outPath, []byte(renderSVG(g))); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	case "graphml":
		if err := graphWriteFile(a.fs, outPath, []byte(renderGraphML(g))); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	case "neo4j":
		if err := graphWriteFile(a.fs, outPath, []byte(renderCypher(g, "neo4j"))); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	case "falkordb":
		if err := graphWriteFile(a.fs, outPath, []byte(renderCypher(g, "falkordb"))); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	case "json":
		if err := a.saveGraphFile(outPath, g); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	case "wiki":
		for _, f := range renderWiki(g) {
			if err := graphWriteFile(a.fs, filepath.Join(outPath, f.Path), []byte(f.Data)); err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 1
			}
		}
	case "obsidian":
		for _, f := range renderObsidian(g) {
			if err := graphWriteFile(a.fs, filepath.Join(outPath, f.Path), []byte(f.Data)); err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 1
			}
		}
	default:
		fmt.Fprintf(a.stderr, "error: unknown export format: %s\n", pos[0])
		return 2
	}
	fmt.Fprintf(a.stdout, "Exported %s to %s\n", format, outPath)
	return 0
}

func (a *app) cmdGraphWatch(root string, args []string) int {
	intervalStr := ""
	once := false
	noCluster := false
	noViz := false
	codeOnly := false
	pos, err := parseGraphFlags(args,
		map[string]*string{"interval": &intervalStr},
		map[string]*bool{"once": &once, "no-cluster": &noCluster, "no-viz": &noViz, "code-only": &codeOnly},
		nil,
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) > 1 {
		fmt.Fprintln(a.stderr, "usage: icm graph watch [path] [--interval 2s] [--once]")
		return 2
	}
	target := root
	if len(pos) == 1 {
		target = graphAbs(root, pos[0])
	}
	interval := 2 * time.Second
	if intervalStr != "" {
		interval, err = time.ParseDuration(intervalStr)
		if err != nil || interval <= 0 {
			fmt.Fprintln(a.stderr, "error: --interval must be a positive duration such as 2s")
			return 2
		}
	}
	opt := graphOptions{NoCluster: noCluster, NoViz: noViz, CodeOnly: codeOnly}
	last := a.graphSnapshot(target)
	for {
		g, _, err := a.runGraphUpdate(root, target, opt)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Graph updated: %d files, %d nodes, %d edges\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges)
		if once {
			return 0
		}
		for {
			time.Sleep(interval)
			cur := a.graphSnapshot(target)
			if !graphSnapshotsEqual(last, cur) {
				last = cur
				break
			}
		}
	}
}

func (a *app) graphSnapshot(root string) map[string]string {
	snap := map[string]string{}
	_ = a.fs.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && shouldSkipGraphDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		snap[filepath.ToSlash(rel)] = fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
		return nil
	})
	return snap
}

func graphSnapshotsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (a *app) cmdGraphClone(root string, args []string) int {
	noGraph := false
	pos, err := parseGraphFlags(args, nil, map[string]*bool{"no-graph": &noGraph}, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) < 1 || len(pos) > 2 {
		fmt.Fprintln(a.stderr, "usage: icm graph clone <url> [dest] [--no-graph]")
		return 2
	}
	url := pos[0]
	dest := ""
	if len(pos) == 2 {
		dest = pos[1]
	} else {
		base := strings.TrimSuffix(filepath.Base(strings.TrimSuffix(url, "/")), ".git")
		if base == "" || base == "." {
			fmt.Fprintln(a.stderr, "error: cannot derive destination; pass one explicitly")
			return 2
		}
		dest = base
	}
	// "--" stops git from reading a URL or destination that starts with a dash
	// as an option.
	if err := a.runCmd("git", "clone", "--", url, dest); err != nil {
		fmt.Fprintf(a.stderr, "error: git clone failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Cloned %s to %s\n", url, dest)
	if !noGraph {
		g, paths, err := a.runGraphUpdate(root, dest, graphOptions{})
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Graph updated: %d files, %d nodes, %d edges\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges)
		for _, p := range paths {
			fmt.Fprintf(a.stdout, "  wrote %s\n", p)
		}
	}
	return 0
}
