package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGraphDeepOption(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.write("big.js", "function late() { return 1 }\n"+strings.Repeat("// filler\n", 260000))
	te.write("calls.js", "function a() { return 1 }\nfunction b() { return 2 }\n"+strings.Repeat("a();\n", 300))

	normal, err := te.app.buildGraph(te.root, graphOptions{})
	require.NoError(t, err)
	normalFiles := map[string]bool{}
	normalCalls := 0
	for _, n := range normal.Nodes {
		normalFiles[n.ID] = true
	}
	for _, e := range normal.Edges {
		if e.Relation == "calls" && e.File == "calls.js" {
			normalCalls++
		}
	}
	assert.False(t, normalFiles["file:big.js"], "normal scan skips files larger than 2 MiB")
	assert.LessOrEqual(t, normalCalls, 250, "normal scan caps generic calls at 250 per file")

	deep, err := te.app.buildGraph(te.root, graphOptions{Deep: true})
	require.NoError(t, err)
	deepFiles := map[string]bool{}
	deepCalls := 0
	for _, n := range deep.Nodes {
		deepFiles[n.ID] = true
	}
	for _, e := range deep.Edges {
		if e.Relation == "calls" && e.File == "calls.js" {
			deepCalls++
		}
	}
	assert.True(t, deepFiles["file:big.js"], "deep scan includes files up to 16 MiB")
	assert.Greater(t, deepCalls, 250, "deep scan raises generic call cap to 1000")
	assert.LessOrEqual(t, deepCalls, 1000)
}

func TestGraphForceFlagRemoved(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	require.Equal(t, 2, te.app.cmdGraph(te.root, []string{"update", "--force"}))
	assert.Contains(t, te.stderr.String(), "unknown flag: --force")
}
