package main

import (
	"encoding/json"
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

const graphQuerySeedLimit = 6

var graphQueryMemoryWords = map[string]bool{
	"lesson": true, "lessons": true, "memory": true, "remember": true,
	"recall": true, "convention": true, "conventions": true, "decision": true,
	"decisions": true, "rule": true, "rules": true, "pin": true, "pinned": true,
}

func graphQueryMentionsMemory(tokens []string) bool {
	for _, tok := range tokens {
		if graphQueryMemoryWords[tok] {
			return true
		}
	}
	return false
}

// graphNodeRankWeight keeps production code above tests, docs, generated files,
// unresolved modules, and memory nodes. Tests stay searchable but do not crowd
// production code out of the first results.
func graphNodeRankWeight(n *GraphNode) float64 {
	weight := 0.8
	switch n.Kind {
	case "function", "method", "type", "struct", "interface", "class", "const", "var":
		weight = 1.25
	case "file":
		weight = 0.9
	case "module":
		weight = 0.35
	case "heading", "note":
		weight = 0.45
	case "lesson":
		weight = 0.2
	case "memory":
		weight = 0.1
	}
	if n.Kind == "module" {
		weight *= 0.8
	}
	if isGraphTestPath(n.File) {
		weight *= 0.35
	}
	if isGraphGeneratedPath(n.File) {
		weight *= 0.1
	}
	return weight
}

var graphQueryStopWords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "can": true, "do": true, "does": true, "for": true,
	"from": true, "how": true, "in": true, "is": true, "it": true, "of": true,
	"on": true, "or": true, "should": true, "that": true, "the": true, "this": true,
	"to": true, "what": true, "when": true, "where": true, "which": true, "with": true,
	"use": true, "using": true, "need": true, "about": true,
}

// graphQueryTokens removes stop words and collapses prefix duplicates such as
// "lesson" plus "lessons" so one word cannot count twice.
func graphQueryTokens(q string) []string {
	raw := graphTokenize(q)
	unique := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, tok := range raw {
		if len(tok) < 2 || graphQueryStopWords[tok] || seen[tok] {
			continue
		}
		seen[tok] = true
		unique = append(unique, tok)
	}
	out := make([]string, 0, len(unique))
	for _, tok := range unique {
		redundant := false
		for _, other := range unique {
			if other == tok || len(other) < len(tok) {
				continue
			}
			if strings.HasPrefix(other, tok) {
				redundant = true
				break
			}
		}
		if !redundant {
			out = append(out, tok)
		}
	}
	return out
}

// graphLabelWords splits camelCase, snake_case, and punctuation into words.
func graphLabelWords(s string) []string {
	var b strings.Builder
	var prev rune
	for _, r := range s {
		if r >= 'A' && r <= 'Z' && ((prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9')) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prev = r
	}
	raw := graphTokenize(b.String())
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, w := range raw {
		if len(w) == 0 || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

func graphWordMatches(tok string, words []string) bool {
	for _, w := range words {
		if w == tok {
			return true
		}
		if len(tok) >= 4 && len(w) >= 4 && (strings.HasPrefix(w, tok) || strings.HasPrefix(tok, w)) {
			return true
		}
	}
	return false
}

func graphTokenOverlap(text string, tokens []string) int {
	words := graphLabelWords(text)
	overlap := 0
	for _, tok := range tokens {
		if graphWordMatches(tok, words) {
			overlap++
		}
	}
	return overlap
}

func graphNodeSearchScore(n *GraphNode, q string, qTokens []string, memoryQuery bool) float64 {
	label := strings.ToLower(n.Label)
	id := strings.ToLower(n.ID)
	file := strings.ToLower(n.File)
	raw := 0.0
	switch {
	case q != "" && (label == q || id == q):
		raw = 120
	case q != "" && (strings.Contains(label, q) || strings.Contains(id, q)):
		raw = 80
	case q != "" && file != "" && strings.Contains(file, q):
		raw = 55
	default:
		overlap := graphTokenOverlap(n.Label+" "+n.ID+" "+n.File, qTokens)
		if overlap > 0 {
			raw = float64(overlap) * 18
		}
	}
	if raw == 0 {
		return 0
	}
	if n.Kind == "lesson" {
		overlap := graphTokenOverlap(label, qTokens)
		if isLowSignalLesson(n.Label) {
			return 0
		}
		if !memoryQuery {
			// Long lesson text often matches common words. For multi-word
			// queries, use lessons only with an explicit memory word or a
			// strong two-word match. Single-word queries stay searchable.
			if len(qTokens) > 1 && raw < 100 && overlap < 2 {
				return 0
			}
			raw *= 0.45
		} else if raw < 100 {
			raw += 8
		}
	} else if n.Kind == "heading" || n.Kind == "note" {
		raw *= 0.6
	}
	return raw * graphNodeRankWeight(n)
}

func graphFindNodes(g *Graph, query string) []*GraphNode {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	qTokens := graphQueryTokens(q)
	memoryQuery := graphQueryMentionsMemory(qTokens)
	type scored struct {
		node  *GraphNode
		score float64
	}
	var matches []scored
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if score := graphNodeSearchScore(n, q, qTokens, memoryQuery); score > 0 {
			matches = append(matches, scored{node: n, score: score})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		li, lj := len([]rune(matches[i].node.Label)), len([]rune(matches[j].node.Label))
		if li != lj {
			return li < lj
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

type graphQueryNode struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Kind      string `json:"kind"`
	File      string `json:"file,omitempty"`
	Line      int    `json:"line,omitempty"`
	Community string `json:"community,omitempty"`
}

type graphQueryEdge struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Relation   string `json:"relation"`
	Confidence string `json:"confidence,omitempty"`
}

type graphQueryPayload struct {
	Graph        string           `json:"graph"`
	Budget       int              `json:"budget"`
	ApproxTokens int              `json:"approx_tokens"`
	Truncated    bool             `json:"truncated"`
	Nodes        []graphQueryNode `json:"nodes"`
	Edges        []graphQueryEdge `json:"edges"`
}

// graphApproxTokens uses the common chars/4 estimate. Budgets use this
// estimate on the complete output, including metadata and edge lines.
func graphApproxTokens(s string) int {
	if len(s) == 0 {
		return 0
	}
	return (len([]byte(s)) + 3) / 4
}

func graphEdgePriority(e GraphEdge) int {
	switch e.Relation {
	case "calls":
		return 4
	case "imports":
		return 3
	case "references":
		return 2
	case "contains":
		return 1
	default:
		return 0
	}
}

func graphQueryNodeLine(n *GraphNode) string {
	loc := ""
	if n.File != "" {
		loc = fmt.Sprintf(" loc=%s", graphNodeLocation(n))
	}
	comm := ""
	if n.Community != "" {
		comm = " community=" + n.Community
	}
	return fmt.Sprintf("NODE %s [kind=%s src=%s%s%s]\n", graphNodeDisplay(n), n.Kind, n.File, loc, comm)
}

func graphQueryEdgeLine(from, to *GraphNode, e GraphEdge) string {
	return fmt.Sprintf("EDGE %s --%s [%s]--> %s\n", graphNodeDisplay(from), e.Relation, e.Confidence, graphNodeDisplay(to))
}

func (a *app) cmdGraphQuery(root string, args []string) int {
	budgetStr := ""
	graphPath := ""
	dfs := false
	jsonOut := false
	var seeds, contexts []string
	pos, err := parseGraphFlags(args,
		map[string]*string{"budget": &budgetStr, "graph": &graphPath},
		map[string]*bool{"dfs": &dfs, "json": &jsonOut},
		map[string]*[]string{"seed": &seeds, "context": &contexts},
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	question := strings.Join(pos, " ")
	if strings.TrimSpace(question) == "" && len(seeds) == 0 {
		fmt.Fprintln(a.stderr, "usage: icm graph query \"<question>\" [--budget N] [--dfs] [--seed X] [--context C] [--json] [--graph PATH]")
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
		a.recordQueryMetric(root, false, 0, 0)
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
		matches := graphFindNodes(g, question)
		if len(matches) > graphQuerySeedLimit {
			matches = matches[:graphQuerySeedLimit]
		}
		seedNodes = matches
	}
	if len(seedNodes) == 0 {
		fmt.Fprintln(a.stderr, "no matching nodes for query")
		a.recordQueryMetric(root, false, 0, 0)
		return 4
	}
	adj := make(map[string][]GraphEdge, len(g.Nodes))
	for _, e := range g.Edges {
		if len(contexts) > 0 && !graphEdgeAllowed(e, contexts) {
			continue
		}
		adj[e.Source] = append(adj[e.Source], e)
		adj[e.Target] = append(adj[e.Target], e)
	}
	nodeMap := graphNodeMap(g)
	traversal := "BFS"
	if dfs {
		traversal = "DFS"
	}
	startLabels := make([]string, 0, len(seedNodes))
	for i, n := range seedNodes {
		if i >= 3 {
			startLabels = append(startLabels, fmt.Sprintf("+%d more", len(seedNodes)-3))
			break
		}
		startLabels = append(startLabels, truncateLabel(graphNodeDisplay(n), 40))
	}
	header := fmt.Sprintf("Graph: %s (%d nodes) | Traversal: %s | Start: %v\n", path, len(g.Nodes), traversal, startLabels)
	used := graphApproxTokens(header)
	reserve := graphApproxTokens(fmt.Sprintf("[!] TRUNCATED: showing %d nodes (~%d-token budget). Use --budget to see more.\n", 999999, budget))
	limit := budget - reserve
	if limit < used {
		limit = used
	}
	visited := map[string]bool{}
	var selected []*GraphNode
	var nodeLines []string
	stack := make([]string, 0, len(seedNodes))
	for _, n := range seedNodes {
		stack = append(stack, n.ID)
	}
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
		n := nodeMap[id]
		if n == nil {
			visited[id] = true
			continue
		}
		line := graphQueryNodeLine(n)
		lineTokens := graphApproxTokens(line)
		if used+lineTokens > limit {
			truncated = true
			break
		}
		visited[id] = true
		selected = append(selected, n)
		nodeLines = append(nodeLines, line)
		used += lineTokens

		type neighbor struct {
			id    string
			prio  int
			label string
		}
		byID := map[string]neighbor{}
		for _, e := range adj[id] {
			other := e.Target
			if other == id {
				other = e.Source
			}
			if visited[other] {
				continue
			}
			on := nodeMap[other]
			candidate := neighbor{id: other, prio: graphEdgePriority(e)}
			if on != nil {
				candidate.label = graphNodeDisplay(on)
			}
			if existing, ok := byID[other]; !ok || candidate.prio > existing.prio {
				byID[other] = candidate
			}
		}
		neighbors := make([]neighbor, 0, len(byID))
		for _, n := range byID {
			neighbors = append(neighbors, n)
		}
		sort.Slice(neighbors, func(i, j int) bool {
			if neighbors[i].prio != neighbors[j].prio {
				return neighbors[i].prio > neighbors[j].prio
			}
			if neighbors[i].label != neighbors[j].label {
				return neighbors[i].label < neighbors[j].label
			}
			return neighbors[i].id < neighbors[j].id
		})
		for _, n := range neighbors {
			stack = append(stack, n.id)
		}
	}
	var edges []graphQueryEdge
	var edgeLines []string
	seenEdges := map[string]bool{}
	for _, e := range g.Edges {
		if !visited[e.Source] || !visited[e.Target] || (len(contexts) > 0 && !graphEdgeAllowed(e, contexts)) {
			continue
		}
		key := graphEdgeKey(e)
		if seenEdges[key] {
			continue
		}
		seenEdges[key] = true
		line := graphQueryEdgeLine(nodeMap[e.Source], nodeMap[e.Target], e)
		lineTokens := graphApproxTokens(line)
		if used+lineTokens > limit {
			truncated = true
			break
		}
		edgeLines = append(edgeLines, line)
		edges = append(edges, graphQueryEdge{From: e.Source, To: e.Target, Relation: e.Relation, Confidence: e.Confidence})
		used += lineTokens
	}
	truncNote := ""
	if truncated {
		truncNote = fmt.Sprintf("[!] TRUNCATED: showing %d nodes (~%d-token budget). Use --budget to see more.\n", len(selected), budget)
	}
	if jsonOut {
		payload := graphQueryPayload{Graph: path, Budget: budget, Truncated: truncated, Nodes: make([]graphQueryNode, 0, len(selected)), Edges: edges}
		for _, n := range selected {
			payload.Nodes = append(payload.Nodes, graphQueryNode{ID: n.ID, Label: n.Label, Kind: n.Kind, File: n.File, Line: n.Line, Community: n.Community})
		}
		data, _ := json.MarshalIndent(payload, "", "  ")
		for len(payload.Edges) > 0 && graphApproxTokens(string(data)) > budget {
			payload.Edges = payload.Edges[:len(payload.Edges)-1]
			payload.Truncated = true
			data, _ = json.MarshalIndent(payload, "", "  ")
		}
		for len(payload.Nodes) > 1 && graphApproxTokens(string(data)) > budget {
			payload.Nodes = payload.Nodes[:len(payload.Nodes)-1]
			payload.Truncated = true
			data, _ = json.MarshalIndent(payload, "", "  ")
		}
		payload.ApproxTokens = graphApproxTokens(string(data))
		data, _ = json.MarshalIndent(payload, "", "  ")
		if _, err := fmt.Fprintln(a.stdout, string(data)); err != nil {
			return 1
		}
		a.recordQueryMetric(root, len(payload.Nodes) > 0, len(payload.Nodes), graphApproxTokens(string(data)))
		return 0
	}
	fmt.Fprint(a.stdout, header)
	for _, line := range nodeLines {
		fmt.Fprint(a.stdout, line)
	}
	for _, line := range edgeLines {
		fmt.Fprint(a.stdout, line)
	}
	if truncNote != "" {
		fmt.Fprint(a.stdout, truncNote)
	}
	a.recordQueryMetric(root, len(selected) > 0, len(selected), graphApproxTokens(header+strings.Join(nodeLines, "")+strings.Join(edgeLines, "")+truncNote))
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
	var outgoing, incoming []GraphEdge
	for _, e := range g.Edges {
		if e.Source == n.ID {
			outgoing = append(outgoing, e)
		}
		if e.Target == n.ID {
			incoming = append(incoming, e)
		}
	}
	fmt.Fprintln(a.stdout, "\nOutgoing:")
	if len(outgoing) == 0 {
		fmt.Fprintln(a.stdout, "  (none)")
	}
	for _, e := range outgoing {
		fmt.Fprintf(a.stdout, "  --%s [%s]--> %s (%s)\n", e.Relation, e.Confidence, graphNodeDisplay(nodeMap[e.Target]), graphNodeLocation(nodeMap[e.Target]))
	}
	fmt.Fprintln(a.stdout, "\nIncoming:")
	if len(incoming) == 0 {
		fmt.Fprintln(a.stdout, "  (none)")
	}
	for _, e := range incoming {
		fmt.Fprintf(a.stdout, "  <--%s [%s]-- %s (%s)\n", e.Relation, e.Confidence, graphNodeDisplay(nodeMap[e.Source]), graphNodeLocation(nodeMap[e.Source]))
	}
	a.recordCommand(root, "graph_explain")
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
	adj := make(map[string][]GraphEdge, len(g.Nodes))
	for _, e := range g.Edges {
		adj[e.Source] = append(adj[e.Source], e)
		if undirected {
			adj[e.Target] = append(adj[e.Target], e)
		}
	}
	queue := make([]string, 0, len(g.Nodes))
	queue = append(queue, start.ID)
	seen := make(map[string]bool, len(g.Nodes))
	seen[start.ID] = true
	parent := make(map[string]prev, len(g.Nodes))
	found := false
	for head := 0; head < len(queue) && !found; head++ {
		id := queue[head]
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
	a.recordCommand(root, "graph_path")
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
	incoming := make(map[string][]GraphEdge, len(g.Nodes))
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
	seen := make(map[string]bool, len(g.Nodes))
	seen[start.ID] = true
	queue := make([]string, 0, len(g.Nodes))
	queue = append(queue, start.ID)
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
	a.recordCommand(root, "graph_affected")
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
	_ = a.writeFileAtomic(reportPath, []byte(renderGraphReport(g)), 0o644)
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
	// Serialize read-modify-write with the lesson lock so parallel saves never
	// drop an entry, and write atomically so readers never see a partial file.
	lock, err := a.acquireLessonLock(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	defer a.releaseAutoLock(lock)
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
	if err := a.writeFileAtomic(p, []byte(content), 0o644); err != nil {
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
