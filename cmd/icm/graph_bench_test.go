package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/spf13/afero"
)

func newGraphBenchEnv(b *testing.B) (*app, string, string, *Graph) {
	b.Helper()
	a := &app{
		fs:     aferoFS{afero.NewMemMapFs()},
		stdout: io.Discard,
		stderr: io.Discard,
		now:    func() time.Time { return time.Unix(0, 0).UTC() },
	}
	root := "/repo"
	g := &Graph{Version: graphVersion, Root: root}
	const n = 200
	for i := 0; i < n; i++ {
		id := "n" + itoaSimple(i)
		g.Nodes = append(g.Nodes, GraphNode{ID: id, Label: "node-" + itoaSimple(i), Kind: "function", File: "main.go", Line: i + 1})
		if i > 0 {
			g.Edges = append(g.Edges, GraphEdge{Source: "n" + itoaSimple(i-1), Target: id, Relation: "calls", Confidence: "EXTRACTED", File: "main.go", Line: i + 1})
		}
	}
	finalizeGraph(g, graphOptions{})
	path := graphJSONPath(root)
	if err := a.saveGraphFile(path, g); err != nil {
		b.Fatal(err)
	}
	return a, root, path, g
}

func BenchmarkGraphLoad(b *testing.B) {
	a, _, path, _ := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := a.loadGraphFile(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGraphQueryBFS(b *testing.B) {
	a, root, path, _ := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := a.cmdGraphQuery(root, []string{"n0", "--graph", path}); code != 0 {
			b.Fatalf("exit %d", code)
		}
	}
}

func BenchmarkGraphQueryDFS(b *testing.B) {
	a, root, path, _ := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := a.cmdGraphQuery(root, []string{"n0", "--dfs", "--graph", path}); code != 0 {
			b.Fatalf("exit %d", code)
		}
	}
}

func BenchmarkGraphExplain(b *testing.B) {
	a, root, path, _ := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := a.cmdGraphExplain(root, []string{"n100", "--graph", path}); code != 0 {
			b.Fatalf("exit %d", code)
		}
	}
}

func BenchmarkGraphPath(b *testing.B) {
	a, root, path, _ := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := a.cmdGraphPath(root, []string{"n0", "n199", "--undirected", "--graph", path}); code != 0 {
			b.Fatalf("exit %d", code)
		}
	}
}

func BenchmarkGraphAffected(b *testing.B) {
	a, root, path, _ := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if code := a.cmdGraphAffected(root, []string{"n199", "--depth", "3", "--graph", path}); code != 0 {
			b.Fatalf("exit %d", code)
		}
	}
}

func BenchmarkGraphCluster(b *testing.B) {
	_, _, _, g := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cp := &Graph{Nodes: append([]GraphNode(nil), g.Nodes...), Edges: append([]GraphEdge(nil), g.Edges...)}
		clusterGraph(cp, false)
	}
}

func BenchmarkGraphReport(b *testing.B) {
	_, _, _, g := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = renderGraphReport(g)
	}
}

func BenchmarkGraphHTML(b *testing.B) {
	_, _, _, g := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = renderGraphHTML(g)
	}
}

func BenchmarkGraphJSONMarshal(b *testing.B) {
	_, _, _, g := newGraphBenchEnv(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := json.Marshal(g); err != nil {
			b.Fatal(err)
		}
	}
}
