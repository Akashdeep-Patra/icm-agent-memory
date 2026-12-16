package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func graphTokenize(s string) []string {
	var out []string
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

func graphFindNodes(g *Graph, query string) []*GraphNode {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	qTokens := graphTokenize(q)
	type scored struct {
		node  *GraphNode
		score int
	}
	var matches []scored
	for i := range g.Nodes {
		n := &g.Nodes[i]
		label := strings.ToLower(n.Label)
		id := strings.ToLower(n.ID)
		file := strings.ToLower(n.File)
		score := 0
		switch {
		case label == q || id == q:
			score = 100
		case strings.Contains(label, q) || strings.Contains(id, q):
			score = 70
		case file != "" && strings.Contains(file, q):
			score = 50
		default:
			hay := label + " " + id + " " + file + " " + strings.ToLower(n.Kind)
			overlap := 0
			for _, tok := range qTokens {
				if len(tok) >= 2 && strings.Contains(hay, tok) {
					overlap++
				}
			}
			if overlap > 0 {
				score = overlap * 15
			}
		}
		if score > 0 {
			matches = append(matches, scored{node: n, score: score})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if matches[i].node.Label != matches[j].node.Label {
			return matches[i].node.Label < matches[j].node.Label
		}
		return matches[i].node.ID < matches[j].node.ID
	})
	out := make([]*GraphNode, 0, len(matches))
	for _, m := range matches {
		out = append(out, m.node)
	}
	return out
}

func graphResolveNode(g *Graph, query string) *GraphNode {
	matches := graphFindNodes(g, query)
	if len(matches) == 0 {
		return nil
	}
	return matches[0]
}

func graphEdgeAllowed(e GraphEdge, contexts []string) bool {
	if len(contexts) == 0 {
		return true
	}
	for _, c := range contexts {
		if strings.EqualFold(e.Context, c) || strings.EqualFold(e.Relation, c) {
			return true
		}
	}
	return false
}

func (a *app) graphLoadForCommand(root, graphPath string) (*Graph, string, error) {
	path := graphPath
	if path == "" {
		path = graphJSONPath(root)
	} else {
		path = graphAbs(root, path)
	}
	g, err := a.loadGraphFile(path)
	return g, path, err
}

func (a *app) cmdGraphQuery(root string, args []string) int {
	budgetStr := ""
	graphPath := ""
	dfs := false
	var seeds, contexts []string
	pos, err := parseGraphFlags(args,
		map[string]*string{"budget": &budgetStr, "graph": &graphPath},
		map[string]*bool{"dfs": &dfs},
		map[string]*[]string{"seed": &seeds, "context": &contexts},
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	question := strings.Join(pos, " ")
	if strings.TrimSpace(question) == "" && len(seeds) == 0 {
		fmt.Fprintln(a.stderr, "usage: icm graph query \"<question>\" [--budget N] [--dfs] [--seed X] [--context C] [--graph PATH]")
		return 2
	}
	budget := 2000
	if budgetStr != "" {
		budget, err = strconv.Atoi(budgetStr)
		if err != nil || budget <= 0 {
			fmt.Fprintln(a.stderr, "error: --budget must be a positive integer")
			return 2
		}
	}
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}
	var seedNodes []*GraphNode
	if len(seeds) > 0 {
		for _, s := range seeds {
			if n := graphResolveNode(g, s); n != nil {
				seedNodes = append(seedNodes, n)
			}
		}
	} else {
		seedNodes = graphFindNodes(g, question)
	}
	if len(seedNodes) == 0 {
		fmt.Fprintln(a.stderr, "no matching nodes for query")
		return 4
	}
	adj := map[string][]GraphEdge{}
	for _, e := range g.Edges {
		if !graphEdgeAllowed(e, contexts) {
			continue
		}
		adj[e.Source] = append(adj[e.Source], e)
		adj[e.Target] = append(adj[e.Target], e)
	}
	for id := range adj {
		sort.Slice(adj[id], func(i, j int) bool {
			if adj[id][i].Source != adj[id][j].Source {
				return adj[id][i].Source < adj[id][j].Source
			}
			return adj[id][i].Target < adj[id][j].Target
		})
	}
	nodeMap := graphNodeMap(g)
	visited := map[string]bool{}
	var order []string
	stack := make([]string, 0, len(seedNodes))
	for _, n := range seedNodes {
		stack = append(stack, n.ID)
	}
	tokens := 0
	truncated := false
	for len(stack) > 0 {
		var id string
		if dfs {
			id = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		} else {
			id = stack[0]
			stack = stack[1:]
		}
		if visited[id] {
			continue
		}
		visited[id] = true
		order = append(order, id)
		if n := nodeMap[id]; n != nil {
			tokens += len(strings.Fields(graphNodeDisplay(n))) + 4
		}
		if tokens >= budget {
			truncated = true
			break
		}
		var neighbors []string
		for _, e := range adj[id] {
			other := e.Target
			if other == id {
				other = e.Source
			}
			if !visited[other] {
				neighbors = append(neighbors, other)
			}
		}
		sort.Strings(neighbors)
		if dfs {
			stack = append(stack, neighbors...)
		} else {
			stack = append(stack, neighbors...)
		}
	}
	traversal := "BFS"
	if dfs {
		traversal = "DFS"
	}
	startLabels := make([]string, 0, len(seedNodes))
	for _, n := range seedNodes {
		startLabels = append(startLabels, graphNodeDisplay(n))
	}
	fmt.Fprintf(a.stdout, "Graph: %s (%d nodes) | Traversal: %s | Start: %v\n", path, len(g.Nodes), traversal, startLabels)
	for _, id := range order {
		n := nodeMap[id]
		if n == nil {
			continue
		}
		loc := ""
		if n.File != "" {
			loc = fmt.Sprintf(" loc=%s", graphNodeLocation(n))
		}
		comm := ""
		if n.Community != "" {
			comm = " community=" + n.Community
		}
		fmt.Fprintf(a.stdout, "NODE %s [kind=%s src=%s%s%s]\n", graphNodeDisplay(n), n.Kind, n.File, loc, comm)
	}
	seenEdges := map[string]bool{}
	for _, e := range g.Edges {
		if !visited[e.Source] || !visited[e.Target] || !graphEdgeAllowed(e, contexts) {
			continue
		}
		key := graphEdgeKey(e)
		if seenEdges[key] {
			continue
		}
		seenEdges[key] = true
		fmt.Fprintf(a.stdout, "EDGE %s --%s [%s]--> %s\n", graphNodeDisplay(nodeMap[e.Source]), e.Relation, e.Confidence, graphNodeDisplay(nodeMap[e.Target]))
	}
	if truncated {
		fmt.Fprintf(a.stdout, "[!] TRUNCATED: showing %d nodes (~%d-token budget). Use --budget to see more.\n", len(order), budget)
	}
	return 0
}

func (a *app) cmdGraphExplain(root string, args []string) int {
	graphPath := ""
	pos, err := parseGraphFlags(args, map[string]*string{"graph": &graphPath}, nil, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintln(a.stderr, "usage: icm graph explain <symbol> [--graph PATH]")
		return 2
	}
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}
	n := graphResolveNode(g, pos[0])
	if n == nil {
		fmt.Fprintf(a.stderr, "no node matched %q\n", pos[0])
		return 4
	}
	nodeMap := graphNodeMap(g)
	fmt.Fprintf(a.stdout, "Node: %s\n", graphNodeDisplay(n))
	fmt.Fprintf(a.stdout, "ID: %s\nKind: %s\n", n.ID, n.Kind)
	if n.File != "" {
		fmt.Fprintf(a.stdout, "Location: %s\n", graphNodeLocation(n))
	}
	if n.Community != "" {
		fmt.Fprintf(a.stdout, "Community: %s\n", n.Community)
	}
	if n.Summary != "" {
		fmt.Fprintf(a.stdout, "Summary: %s\n", n.Summary)
	}
	fmt.Fprintln(a.stdout, "\nOutgoing:")
	count := 0
	for _, e := range g.Edges {
		if e.Source != n.ID {
			continue
		}
		fmt.Fprintf(a.stdout, "  --%s [%s]--> %s (%s)\n", e.Relation, e.Confidence, graphNodeDisplay(nodeMap[e.Target]), graphNodeLocation(nodeMap[e.Target]))
		count++
	}
	if count == 0 {
		fmt.Fprintln(a.stdout, "  (none)")
	}
	fmt.Fprintln(a.stdout, "\nIncoming:")
	count = 0
	for _, e := range g.Edges {
		if e.Target != n.ID {
			continue
		}
		fmt.Fprintf(a.stdout, "  <--%s [%s]-- %s (%s)\n", e.Relation, e.Confidence, graphNodeDisplay(nodeMap[e.Source]), graphNodeLocation(nodeMap[e.Source]))
		count++
	}
	if count == 0 {
		fmt.Fprintln(a.stdout, "  (none)")
	}
	return 0
}

func (a *app) cmdGraphPath(root string, args []string) int {
	graphPath := ""
	undirected := false
	pos, err := parseGraphFlags(args, map[string]*string{"graph": &graphPath}, map[string]*bool{"undirected": &undirected}, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) != 2 {
		fmt.Fprintln(a.stderr, "usage: icm graph path <from> <to> [--undirected] [--graph PATH]")
		return 2
	}
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}
	start := graphResolveNode(g, pos[0])
	end := graphResolveNode(g, pos[1])
	if start == nil || end == nil {
		fmt.Fprintln(a.stderr, "no matching start or end node")
		return 4
	}
	if start.ID == end.ID {
		fmt.Fprintf(a.stdout, "Shortest path (0 hops): %s\n", graphNodeDisplay(start))
		return 0
	}
	type prev struct {
		id   string
		edge GraphEdge
	}
	adj := map[string][]GraphEdge{}
	for _, e := range g.Edges {
		adj[e.Source] = append(adj[e.Source], e)
		if undirected {
			adj[e.Target] = append(adj[e.Target], e)
		}
	}
	queue := []string{start.ID}
	seen := map[string]bool{start.ID: true}
	parent := map[string]prev{}
	found := false
	for len(queue) > 0 && !found {
		id := queue[0]
		queue = queue[1:]
		for _, e := range adj[id] {
			next := e.Target
			if undirected && next == id {
				next = e.Source
			}
			if seen[next] {
				continue
			}
			seen[next] = true
			parent[next] = prev{id: id, edge: e}
			if next == end.ID {
				found = true
				break
			}
			queue = append(queue, next)
		}
	}
	if !found {
		fmt.Fprintf(a.stderr, "no path between %q and %q\n", pos[0], pos[1])
		return 4
	}
	var chain []string
	var edges []GraphEdge
	cur := end.ID
	for cur != start.ID {
		p := parent[cur]
		chain = append(chain, cur)
		edges = append(edges, p.edge)
		cur = p.id
	}
	chain = append(chain, start.ID)
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	for i, j := 0, len(edges)-1; i < j; i, j = i+1, j-1 {
		edges[i], edges[j] = edges[j], edges[i]
	}
	nodeMap := graphNodeMap(g)
	fmt.Fprintf(a.stdout, "Shortest path (%d hops):\n", len(edges))
	for i, id := range chain {
		fmt.Fprintf(a.stdout, "  %s", graphNodeDisplay(nodeMap[id]))
		if i < len(edges) {
			fmt.Fprintf(a.stdout, " --%s [%s]-->", edges[i].Relation, edges[i].Confidence)
		}
		fmt.Fprintln(a.stdout)
	}
	return 0
}

func (a *app) cmdGraphAffected(root string, args []string) int {
	graphPath := ""
	depthStr := ""
	relation := ""
	pos, err := parseGraphFlags(args,
		map[string]*string{"graph": &graphPath, "depth": &depthStr, "relation": &relation},
		nil, nil,
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintln(a.stderr, "usage: icm graph affected <symbol> [--depth N] [--relation R] [--graph PATH]")
		return 2
	}
	depth := 2
	if depthStr != "" {
		depth, err = strconv.Atoi(depthStr)
		if err != nil || depth < 0 {
			fmt.Fprintln(a.stderr, "error: --depth must be a non-negative integer")
			return 2
		}
	}
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}
	start := graphResolveNode(g, pos[0])
	if start == nil {
		fmt.Fprintf(a.stderr, "no node matched %q\n", pos[0])
		return 4
	}
	nodeMap := graphNodeMap(g)
	incoming := map[string][]GraphEdge{}
	for _, e := range g.Edges {
		if relation != "" && !strings.EqualFold(e.Relation, relation) {
			continue
		}
		if relation == "" && (e.Relation == "contains" || e.Relation == "rationale" || e.Relation == "references") {
			continue
		}
		incoming[e.Target] = append(incoming[e.Target], e)
	}
	type affected struct {
		node  *GraphNode
		depth int
		edge  GraphEdge
	}
	seen := map[string]bool{start.ID: true}
	queue := []string{start.ID}
	var results []affected
	for d := 0; d < depth && len(queue) > 0; d++ {
		var next []string
		for _, id := range queue {
			for _, e := range incoming[id] {
				if seen[e.Source] {
					continue
				}
				seen[e.Source] = true
				next = append(next, e.Source)
				if n := nodeMap[e.Source]; n != nil {
					results = append(results, affected{node: n, depth: d + 1, edge: e})
				}
			}
		}
		queue = next
	}
	fmt.Fprintf(a.stdout, "Affected by %s (%d nodes):\n", graphNodeDisplay(start), len(results))
	for _, r := range results {
		fmt.Fprintf(a.stdout, "  [depth %d] %s --%s [%s]--> %s (%s)\n", r.depth, graphNodeDisplay(r.node), r.edge.Relation, r.edge.Confidence, graphNodeDisplay(start), graphNodeLocation(r.node))
	}
	return 0
}

func (a *app) cmdGraphGodNodes(root string, args []string) int {
	graphPath := ""
	limitStr := ""
	pos, err := parseGraphFlags(args, map[string]*string{"graph": &graphPath, "limit": &limitStr}, nil, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	_ = pos
	limit := 10
	if limitStr != "" {
		limit, err = strconv.Atoi(limitStr)
		if err != nil || limit <= 0 {
			fmt.Fprintln(a.stderr, "error: --limit must be a positive integer")
			return 2
		}
	}
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stderr, "error: graph not found at %s (run 'icm graph update' first)\n", path)
		return 1
	}
	deg := graphDegree(g)
	nodes := append([]GraphNode(nil), g.Nodes...)
	sort.Slice(nodes, func(i, j int) bool {
		if deg[nodes[i].ID] != deg[nodes[j].ID] {
			return deg[nodes[i].ID] > deg[nodes[j].ID]
		}
		return nodes[i].ID < nodes[j].ID
	})
	fmt.Fprintf(a.stdout, "God nodes in %s:\n", path)
	for i := 0; i < len(nodes) && i < limit; i++ {
		n := nodes[i]
		fmt.Fprintf(a.stdout, "%2d. %s (%s) degree=%d %s\n", i+1, graphNodeDisplay(&n), n.Kind, deg[n.ID], graphNodeLocation(&n))
	}
	return 0
}

func (a *app) cmdGraphTree(root string, args []string) int {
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
	counts := map[string]int{}
	for _, n := range g.Nodes {
		if n.File != "" {
			counts[n.File]++
		}
	}
	files := make([]string, 0, len(counts))
	for f := range counts {
		files = append(files, f)
	}
	sort.Strings(files)
	fmt.Fprintf(a.stdout, "Graph tree for %s (%d files):\n", path, len(files))
	for _, f := range files {
		fmt.Fprintf(a.stdout, "  %s (%d nodes)\n", f, counts[f])
	}
	return 0
}

func (a *app) cmdGraphBenchmark(root string, args []string) int {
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
	fmt.Fprintf(a.stdout, "Graph benchmark: %s\n", path)
	fmt.Fprintf(a.stdout, "  files: %d\n  nodes: %d\n  edges: %d\n  communities: %d\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges, g.Stats.Communities)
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
	return 0
}

func (a *app) cmdGraphMerge(root string, args []string) int {
	outPath := ""
	pos, err := parseGraphFlags(args, map[string]*string{"out": &outPath}, nil, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) < 1 {
		fmt.Fprintln(a.stderr, "usage: icm graph merge-graphs <graph.json>... [--out PATH]")
		return 2
	}
	merged := &Graph{Version: graphVersion, GeneratedAt: a.graphNow().UTC().Format("2006-01-02T15:04:05Z"), Nodes: []GraphNode{}, Edges: []GraphEdge{}}
	for _, p := range pos {
		g, err := a.loadGraphFile(graphAbs(root, p))
		if err != nil {
			fmt.Fprintf(a.stderr, "error: cannot read graph %s: %v\n", p, err)
			return 1
		}
		merged.Nodes = append(merged.Nodes, g.Nodes...)
		merged.Edges = append(merged.Edges, g.Edges...)
	}
	finalizeGraph(merged, graphOptions{})
	if outPath == "" {
		outPath = graphJSONPath(root)
	} else {
		outPath = graphAbs(root, outPath)
	}
	if err := a.saveGraphFile(outPath, merged); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Merged %d graphs into %s (%d nodes, %d edges)\n", len(pos), outPath, len(merged.Nodes), len(merged.Edges))
	return 0
}

func (a *app) cmdGraphGlobal(root string, args []string) int {
	outPath := ""
	pos, err := parseGraphFlags(args, map[string]*string{"out": &outPath}, nil, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	target := root
	if len(pos) > 0 {
		target = graphAbs(root, pos[0])
	}
	g, err := a.buildGraph(target, graphOptions{})
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if outPath == "" {
		outPath = filepath.Join(graphOutDir(root), "global-graph.json")
	} else {
		outPath = graphAbs(root, outPath)
	}
	if existing, err := a.loadGraphFile(outPath); err == nil {
		g.Nodes = append(existing.Nodes, g.Nodes...)
		g.Edges = append(existing.Edges, g.Edges...)
	}
	finalizeGraph(g, graphOptions{})
	if err := a.saveGraphFile(outPath, g); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	reportPath := filepath.Join(filepath.Dir(outPath), "GLOBAL_GRAPH_REPORT.md")
	_ = graphWriteFile(a.fs, reportPath, []byte(renderGraphReport(g)))
	fmt.Fprintf(a.stdout, "Global graph written to %s (%d nodes, %d edges)\n", outPath, len(g.Nodes), len(g.Edges))
	return 0
}

func (a *app) cmdGraphWorkMemory(root, kind string, args []string) int {
	text := strings.TrimSpace(strings.Join(args, " "))
	if text == "" {
		fmt.Fprintf(a.stderr, "usage: icm graph %s \"<text>\"\n", kind)
		return 2
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " ")
	fileName := "RESULTS.md"
	title := "# Results"
	if kind == "reflect" {
		fileName = "REFLECTIONS.md"
		title = "# Reflections"
	}
	p := filepath.Join(graphOutDir(root), "memory", fileName)
	content := ""
	if data, err := a.fs.ReadFile(p); err == nil {
		content = string(data)
	} else {
		content = title + "\n\n"
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += fmt.Sprintf("- [%s] %s\n", a.graphNow().Format("2006-01-02 15:04:05"), text)
	if err := graphWriteFile(a.fs, p, []byte(content)); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Saved %s to %s\n", kind, p)
	return 0
}

func (a *app) cmdGraphStatus(root string, args []string) int {
	graphPath := ""
	pos, err := parseGraphFlags(args, map[string]*string{"graph": &graphPath}, nil, nil)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	_ = pos
	g, path, err := a.graphLoadForCommand(root, graphPath)
	if err != nil {
		fmt.Fprintf(a.stdout, "graph: not built yet (%s)\n", path)
		return 0
	}
	fmt.Fprintf(a.stdout, "graph: %s\n", path)
	fmt.Fprintf(a.stdout, "files: %d\nnodes: %d\nedges: %d\ncommunities: %d\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges, g.Stats.Communities)
	return 0
}
