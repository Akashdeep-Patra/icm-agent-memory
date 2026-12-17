package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

const graphVersion = "1.0"

// Graph is the built-in, local knowledge graph written to graphify-out/graph.json.
type Graph struct {
	Version     string           `json:"version"`
	GeneratedAt string           `json:"generated_at"`
	Root        string           `json:"root,omitempty"`
	Nodes       []GraphNode      `json:"nodes"`
	Edges       []GraphEdge      `json:"edges"`
	Communities []GraphCommunity `json:"communities,omitempty"`
	Stats       GraphStats       `json:"stats"`
}

// GraphNode is one code, document, note, or memory item in the graph.
type GraphNode struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	Kind      string            `json:"kind"`
	File      string            `json:"file,omitempty"`
	Line      int               `json:"line,omitempty"`
	Language  string            `json:"language,omitempty"`
	Community string            `json:"community,omitempty"`
	Summary   string            `json:"summary,omitempty"`
	Source    string            `json:"source,omitempty"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// GraphEdge is a directed relationship between two graph nodes.
type GraphEdge struct {
	Source     string  `json:"source"`
	Target     string  `json:"target"`
	Relation   string  `json:"relation"`
	Context    string  `json:"context,omitempty"`
	Confidence string  `json:"confidence,omitempty"`
	File       string  `json:"file,omitempty"`
	Line       int     `json:"line,omitempty"`
	Weight     float64 `json:"weight,omitempty"`
}

// GraphCommunity is a local cluster of related nodes.
type GraphCommunity struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Size    int      `json:"size"`
	Members []string `json:"members,omitempty"`
}

// GraphStats summarizes a graph.
type GraphStats struct {
	Files       int            `json:"files"`
	Nodes       int            `json:"nodes"`
	Edges       int            `json:"edges"`
	Communities int            `json:"communities"`
	Languages   map[string]int `json:"languages,omitempty"`
	Relations   map[string]int `json:"relations,omitempty"`
}

type graphOptions struct {
	NoCluster  bool
	NoViz      bool
	NoLabel    bool
	Force      bool
	Deep       bool
	CodeOnly   bool
	OutDir     string
	GraphPath  string
	Budget     int
	DFS        bool
	Undirected bool
	Depth      int
	Relation   string
	Seeds      []string
	Contexts   []string
	Limit      int
	Interval   time.Duration
	Once       bool
	NoGraph    bool
}

func graphOutDir(root string) string {
	return filepath.Join(root, "graphify-out")
}

func graphJSONPath(root string) string {
	return filepath.Join(graphOutDir(root), "graph.json")
}

func graphReportPath(root string) string {
	return filepath.Join(graphOutDir(root), "GRAPH_REPORT.md")
}

func graphHTMLPath(root string) string {
	return filepath.Join(graphOutDir(root), "graph.html")
}

func (a *app) graphNow() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *app) loadGraphFile(path string) (*Graph, error) {
	data, err := a.fs.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g Graph
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("read graph %s: %w", path, err)
	}
	if g.Nodes == nil {
		g.Nodes = []GraphNode{}
	}
	if g.Edges == nil {
		g.Edges = []GraphEdge{}
	}
	normalizeGraph(&g)
	return &g, nil
}

func (a *app) saveGraphFile(path string, g *Graph) error {
	normalizeGraph(g)
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := a.fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return a.fs.WriteFile(path, data, 0o644)
}

func normalizeGraph(g *Graph) {
	if g.Version == "" {
		g.Version = graphVersion
	}
	seenNodes := map[string]bool{}
	nodes := make([]GraphNode, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		if n.ID == "" || seenNodes[n.ID] {
			continue
		}
		if n.Label == "" {
			n.Label = n.ID
		}
		if n.Source == "" {
			n.Source = "EXTRACTED"
		}
		seenNodes[n.ID] = true
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	g.Nodes = nodes

	seenEdges := map[string]bool{}
	edges := make([]GraphEdge, 0, len(g.Edges))
	for _, e := range g.Edges {
		if e.Source == "" || e.Target == "" || e.Source == e.Target {
			continue
		}
		if e.Relation == "" {
			e.Relation = "related"
		}
		if e.Confidence == "" {
			e.Confidence = "EXTRACTED"
		}
		key := graphEdgeKey(e)
		if seenEdges[key] {
			continue
		}
		seenEdges[key] = true
		edges = append(edges, e)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Source != edges[j].Source {
			return edges[i].Source < edges[j].Source
		}
		if edges[i].Target != edges[j].Target {
			return edges[i].Target < edges[j].Target
		}
		if edges[i].Relation != edges[j].Relation {
			return edges[i].Relation < edges[j].Relation
		}
		if edges[i].File != edges[j].File {
			return edges[i].File < edges[j].File
		}
		return edges[i].Line < edges[j].Line
	})
	g.Edges = edges
	computeGraphStats(g)
}

func graphEdgeKey(e GraphEdge) string {
	return e.Source + "\x00" + e.Target + "\x00" + e.Relation + "\x00" + e.Context + "\x00" + e.File + "\x00" + strconv.Itoa(e.Line)
}

func computeGraphStats(g *Graph) {
	stats := GraphStats{
		Nodes:     len(g.Nodes),
		Edges:     len(g.Edges),
		Languages: map[string]int{},
		Relations: map[string]int{},
	}
	files := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Kind == "file" || n.Kind == "memory" {
			if n.File != "" {
				files[n.File] = true
			}
		}
		if n.Language != "" {
			stats.Languages[n.Language]++
		}
	}
	for _, e := range g.Edges {
		stats.Relations[e.Relation]++
	}
	stats.Files = len(files)
	stats.Communities = len(g.Communities)
	g.Stats = stats
}

func graphNodeMap(g *Graph) map[string]*GraphNode {
	m := make(map[string]*GraphNode, len(g.Nodes))
	for i := range g.Nodes {
		m[g.Nodes[i].ID] = &g.Nodes[i]
	}
	return m
}

func graphDegree(g *Graph) map[string]int {
	deg := map[string]int{}
	for _, e := range g.Edges {
		deg[e.Source]++
		deg[e.Target]++
	}
	return deg
}

func graphNodeLocation(n *GraphNode) string {
	if n.File == "" {
		return ""
	}
	if n.Line > 0 {
		return fmt.Sprintf("%s:%d", n.File, n.Line)
	}
	return n.File
}

func graphNodeDisplay(n *GraphNode) string {
	if n == nil {
		return ""
	}
	if n.Label != "" {
		return n.Label
	}
	return n.ID
}

func graphFileExists(fs fileSystem, path string) bool {
	st, err := fs.Stat(path)
	return err == nil && !st.IsDir()
}

func graphDirExists(fs fileSystem, path string) bool {
	st, err := fs.Stat(path)
	return err == nil && st.IsDir()
}

func graphAbs(root, p string) string {
	if p == "" || p == "." {
		return root
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(root, filepath.FromSlash(p))
}

func graphWriteFile(fs fileSystem, path string, data []byte) error {
	if err := fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fs.WriteFile(path, data, 0o644)
}

func graphFileExistsOS(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
