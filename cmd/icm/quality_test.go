package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGraphIgnoreMatcherNestedAndGenerated(t *testing.T) {
	te := newTestEnv(t)
	te.write(".gitignore", "graphify-out/\n")
	te.write("editors/vscode/.gitignore", "out/\n")
	m := newGraphIgnoreMatcher(te.app.fs, te.root)

	assert.True(t, m.isIgnored("editors/vscode/out/extension.js", false))
	assert.True(t, m.isIgnored("editors/vscode/out", true))
	assert.False(t, m.isIgnored("editors/vscode/src/core/mcp.ts", false))
	assert.True(t, isGraphGeneratedPath("dist/app.js"))
	assert.True(t, isGraphGeneratedPath("node_modules/pkg/index.js"))
	assert.False(t, isGraphGeneratedPath("graphify-out/memory/LESSONS.md"))
}

func writeTestGraph(t *testing.T, te *testEnv, g Graph) {
	t.Helper()
	data, err := json.MarshalIndent(g, "", "  ")
	require.NoError(t, err)
	te.write("graphify-out/graph.json", string(data)+"\n")
}

func TestGraphQueryBudgetRankingAndJSON(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	g := Graph{
		Version: "1.0",
		Nodes: []GraphNode{
			{ID: "symbol:src/version.ts:function:evaluateVersionStatus", Label: "evaluateVersionStatus", Kind: "function", File: "src/version.ts", Line: 27},
			{ID: "symbol:src/version.test.ts:function:versionStatusTest", Label: "versionStatusTest", Kind: "function", File: "src/version.test.ts", Line: 10},
			{ID: "doc:docs/version.md:heading:version status", Label: "version status", Kind: "heading", File: "docs/version.md", Line: 1},
			{ID: "module:update", Label: "update", Kind: "module"},
		},
		Edges: []GraphEdge{
			{Source: "symbol:src/version.ts:function:evaluateVersionStatus", Target: "module:update", Relation: "calls", Confidence: "extracted"},
			{Source: "symbol:src/version.test.ts:function:versionStatusTest", Target: "symbol:src/version.ts:function:evaluateVersionStatus", Relation: "calls", Confidence: "extracted"},
		},
	}
	writeTestGraph(t, te, g)

	require.Equal(t, 0, te.run("graph", "query", "version status update", "--budget", "400"))
	out := te.stdout.String()
	assert.LessOrEqual(t, graphApproxTokens(out), 400)
	firstNode := ""
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "NODE ") {
			firstNode = line
			break
		}
	}
	assert.Contains(t, firstNode, "evaluateVersionStatus", "production code must rank above tests and docs")

	te.clearOutput()
	require.Equal(t, 0, te.run("graph", "query", "version status update", "--budget", "400", "--json"))
	var payload graphQueryPayload
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &payload))
	assert.LessOrEqual(t, payload.ApproxTokens, 400)
	assert.LessOrEqual(t, graphApproxTokens(te.stdout.String()), 400)
	require.NotEmpty(t, payload.Nodes)
	assert.Equal(t, "evaluateVersionStatus", payload.Nodes[0].Label)
}

func TestGraphQuerySingleTokenLesson(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	writeTestGraph(t, te, Graph{
		Version: "1.0",
		Nodes: []GraphNode{
			{ID: "lesson:1", Label: "Run database migrations before integration tests", Kind: "lesson", File: "graphify-out/memory/LESSONS.md", Line: 4},
		},
	})
	require.Equal(t, 0, te.run("graph", "query", "migrations"))
	assert.Contains(t, te.stdout.String(), "migrations")
}

func TestRecallQueryRanksRelevantLessons(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	lessons := "# Lessons Learned\n\n" +
		"- [2026-12-16 10:00:00] [05-reflection] practice test lesson\n" +
		"- [2026-12-16 10:01:00] [03-implementation] Run database migrations before integration tests\n" +
		"- [2026-12-16 10:02:00] [05-reflection] Keep the release checklist small\n"
	te.write("graphify-out/memory/LESSONS.md", lessons)

	require.Equal(t, 0, te.run("recall", "--query", "database migrations", "--budget", "150"))
	out := te.stdout.String()
	assert.LessOrEqual(t, graphApproxTokens(out), 150)
	assert.Contains(t, out, "database migrations")
	assert.NotContains(t, out, "practice test lesson")
	assert.NotContains(t, out, "release checklist")

	// No query keeps the historical full-file behavior, including placeholders.
	te.clearOutput()
	require.Equal(t, 0, te.run("recall"))
	assert.Contains(t, te.stdout.String(), "practice test lesson")
}

func decodeMCPRecallText(t *testing.T, te *testEnv) string {
	t.Helper()
	resps := parseMCPLines(t, te.stdout.String())
	require.NotEmpty(t, resps)
	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	require.NoError(t, json.Unmarshal(resps[0].Result, &result))
	require.Len(t, result.Content, 1)
	return result.Content[0].Text
}

func TestMCPRecallQueryAndMetrics(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n"+
		"- [2026-12-16 10:01:00] [03-implementation] Run database migrations before integration tests\n")
	te.app.stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"recall_lessons","arguments":{"query":"database migrations","budget":120}}}`)
	require.Equal(t, 0, te.run("mcp"))
	text := decodeMCPRecallText(t, te)
	assert.LessOrEqual(t, graphApproxTokens(text), 120)
	assert.Contains(t, text, "database migrations")

	metricsDataBytes, err := te.app.fs.ReadFile(metricsPath(te.root))
	require.NoError(t, err)
	var md metricsData
	require.NoError(t, json.Unmarshal(metricsDataBytes, &md))
	assert.Equal(t, 1, md.Recall.Query)
	assert.Equal(t, 1, md.Recall.Lessons)
	assert.NotContains(t, string(metricsDataBytes), "database migrations")
}

func TestMetricsAggregateAndExport(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	require.Equal(t, 0, te.run("remember", "Use a snapshot before each chat", "05-reflection"))
	te.clearOutput()
	require.Equal(t, 0, te.run("recall"))
	te.app.recordQueryMetric(te.root, true, 3, 120)
	te.app.recordMCPClient(te.root, "test-client")

	te.clearOutput()
	require.Equal(t, 0, te.run("metrics", "--json", "--export", "metrics-export.json"))
	var report map[string]any
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &report))
	assert.Equal(t, true, report["local_only"])
	export := te.read("metrics-export.json")
	assert.Equal(t, te.stdout.String(), export)
	assert.NotContains(t, export, "snapshot before each chat")
	assert.NotContains(t, export, "secret")
	assert.Contains(t, export, `"query_total": 1`)
	assert.Contains(t, export, `"remember"`)

	te2 := newTestEnv(t)
	te2.mkdir(".")
	te2.env["ICM_NO_METRICS"] = "1"
	require.Equal(t, 0, te2.run("remember", "No metrics for this one", "05-reflection"))
	assert.False(t, te2.exists(metricsRelPath))
}

func TestDoctorFreshInitWithGitIsHealthy(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.app.runOutput = func(name string, args ...string) ([]byte, error) {
		if name == "git" && len(args) >= 4 && args[len(args)-2] == "ls-files" {
			return nil, nil
		}
		if name == "git" && len(args) >= 3 && args[len(args)-3] == "log" {
			return []byte("1765000000\n"), nil
		}
		return nil, nil
	}
	te.env["ICM_SKIP_GRAPH"] = ""
	require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
	te.clearOutput()
	require.Equal(t, 0, te.run("doctor"))
	assert.Contains(t, te.stdout.String(), "doctor: all checks passed")
}

func TestDoctorHealthAndFix(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
	te.write("src/main.go", "package main\n\nfunc Add(a, b int) int { return a + b }\n")
	te.write(".gitignore", "out/\n")
	te.write("out/generated.js", "function generated() { return 1 }\n")
	te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n- [2026-12-16 10:00:00] [05-reflection] practice test lesson\n")
	writeTestGraph(t, te, Graph{
		Version: "1.0",
		Nodes:   []GraphNode{{ID: "symbol:out/generated.js:function:generated", Label: "generated", Kind: "function", File: "out/generated.js"}},
	})

	type doctorJSON struct {
		Status   string        `json:"status"`
		Warnings int           `json:"warnings"`
		Issues   []healthIssue `json:"issues"`
		Fixed    []string      `json:"fixed"`
	}
	te.clearOutput()
	require.Equal(t, 1, te.run("doctor", "--strict", "--json"))
	var strictReport doctorJSON
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &strictReport))
	assert.Equal(t, "warning", strictReport.Status)
	codes := map[string]bool{}
	for _, issue := range strictReport.Issues {
		codes[issue.Code] = true
	}
	assert.True(t, codes["graph_ignored_files"])
	assert.True(t, codes["memory_low_signal"])
	assert.True(t, codes["stage_contexts_template"])

	te.clearOutput()
	require.Equal(t, 0, te.run("doctor", "--fix", "--json"))
	var fixedReport doctorJSON
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &fixedReport))
	joined := strings.Join(fixedReport.Fixed, "; ")
	assert.Contains(t, joined, "rebuilt graph")
	graphData := te.read("graphify-out/graph.json")
	assert.NotContains(t, graphData, "out/generated.js")
	assert.Contains(t, graphData, "Add")

	te.clearOutput()
	require.Equal(t, 0, te.run("doctor", "--json"))
	var after doctorJSON
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &after))
	for _, issue := range after.Issues {
		assert.NotEqual(t, "graph_ignored_files", issue.Code)
	}
}
