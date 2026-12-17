package main

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGraphBenchmarkJSON(t *testing.T) {
	te := newTestEnv(t)
	te.write("main.go", "package main\n\nfunc main() { helper() }\n\nfunc helper() {}\n")
	require.Equal(t, 0, te.run("graph", "update", "."))
	te.clearOutput()

	require.Equal(t, 0, te.run("graph", "benchmark", "--iterations", "2", "--json"))
	var res graphBenchResult
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &res))
	assert.Equal(t, 2, res.Iterations)
	assert.NotEmpty(t, res.Path)
	require.GreaterOrEqual(t, len(res.Operations), 8)
	seen := map[string]bool{}
	for _, op := range res.Operations {
		seen[op.Name] = true
		assert.Empty(t, op.Error, op.Name)
	}
	for _, name := range []string{"load", "query-bfs", "query-dfs", "explain", "path", "affected", "cluster", "report", "html", "json-marshal", "save"} {
		assert.True(t, seen[name], "missing benchmark operation %s", name)
	}
}

func TestGraphBenchmarkTextAndErrors(t *testing.T) {
	te := newTestEnv(t)
	te.write("main.go", "package main\n\nfunc main() { helper() }\n\nfunc helper() {}\n")
	require.Equal(t, 0, te.run("graph", "update", "."))
	te.clearOutput()

	require.Equal(t, 0, te.run("graph", "benchmark", "--iterations", "1"))
	assert.Contains(t, te.stdout.String(), "Graph benchmark")
	assert.Contains(t, te.stdout.String(), "query-bfs")
	assert.Contains(t, te.stdout.String(), "Operations (avg / min / max)")

	te.clearOutput()
	require.Equal(t, 2, te.run("graph", "benchmark", "--iterations", "0"))
	assert.Contains(t, te.stderr.String(), "--iterations")

	empty := newTestEnv(t)
	require.Equal(t, 1, empty.run("graph", "benchmark"))
	assert.Contains(t, empty.stderr.String(), "graph not found")
}
