package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mcpTestResponse struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *mcpError       `json:"error"`
}

func parseMCPLines(t *testing.T, out string) []mcpTestResponse {
	t.Helper()
	var resps []mcpTestResponse
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var r mcpTestResponse
		require.NoError(t, json.Unmarshal([]byte(line), &r), "line: %s", line)
		resps = append(resps, r)
	}
	return resps
}

func TestMCPHelpAndUnknownArg(t *testing.T) {
	te := newTestEnv(t)
	require.Equal(t, 0, te.run("mcp", "--help"))
	assert.Contains(t, te.stdout.String(), "usage: icm mcp")
	te.clearOutput()
	require.Equal(t, 2, te.run("mcp", "bad"))
	assert.Contains(t, te.stderr.String(), "unknown argument")
}

func TestMCPProtocolAndTools(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n- lesson one\n")
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"recall_lessons","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"remember_lesson","arguments":{"text":"Always run tests","stage":"04-testing","pin":true}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"graph_query","arguments":{"query":"anything"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"nope"}}`,
		`{"jsonrpc":"2.0","id":7,"method":"missing/method"}`,
		`{not json`,
	}, "\n")
	te.app.stdin = strings.NewReader(input)

	require.Equal(t, 0, te.run("mcp"))
	assert.Empty(t, te.stderr.String())

	resps := parseMCPLines(t, te.stdout.String())
	// Notifications produce no response, so 9 lines become 8 responses.
	require.Len(t, resps, 8)

	var initResult struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      map[string]any `json:"serverInfo"`
	}
	require.NoError(t, json.Unmarshal(resps[0].Result, &initResult))
	assert.Equal(t, "2025-03-26", initResult.ProtocolVersion)
	assert.Contains(t, initResult.Capabilities, "tools")
	assert.Equal(t, "icm", initResult.ServerInfo["name"])

	var listResult struct {
		Tools []mcpTool `json:"tools"`
	}
	require.NoError(t, json.Unmarshal(resps[1].Result, &listResult))
	var names []string
	for _, tool := range listResult.Tools {
		names = append(names, tool.Name)
	}
	require.GreaterOrEqual(t, len(names), 3)
	assert.Equal(t, []string{"recall_lessons", "remember_lesson", "graph_query"}, names[:3])
	assert.Contains(t, names, "memory_search")
	assert.Contains(t, names, "memory_save")
	assert.Contains(t, names, "handoff_create")
	assert.Contains(t, names, "session_brief")
	seenNames := map[string]bool{}
	for _, n := range names {
		assert.False(t, seenNames[n], "duplicate tool name: %s", n)
		seenNames[n] = true
	}

	var recallResult struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	require.NoError(t, json.Unmarshal(resps[2].Result, &recallResult))
	assert.False(t, recallResult.IsError)
	require.Len(t, recallResult.Content, 1)
	assert.Contains(t, recallResult.Content[0].Text, "- lesson one")

	content := te.read("graphify-out/memory/LESSONS.md")
	assert.Contains(t, content, "[pinned] Always run tests")
	assert.Contains(t, content, "[04-testing]")

	// No graph file exists, so graph_query reports a tool error.
	var graphResult struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	require.NoError(t, json.Unmarshal(resps[4].Result, &graphResult))
	assert.True(t, graphResult.IsError)
	assert.Contains(t, graphResult.Content[0].Text, "graph not found")

	require.NotNil(t, resps[5].Error)
	assert.Equal(t, -32602, resps[5].Error.Code)
	require.NotNil(t, resps[6].Error)
	assert.Equal(t, -32601, resps[6].Error.Code)
	require.NotNil(t, resps[7].Error)
	assert.Equal(t, -32700, resps[7].Error.Code)
}

func TestMCPToolArgumentErrors(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.app.stdin = strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"remember_lesson","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"graph_query","arguments":{}}}`,
	}, "\n"))
	require.Equal(t, 0, te.run("mcp"))
	resps := parseMCPLines(t, te.stdout.String())
	require.Len(t, resps, 2)
	for _, r := range resps {
		var result struct {
			IsError bool `json:"isError"`
		}
		require.NoError(t, json.Unmarshal(r.Result, &result))
		assert.True(t, result.IsError)
	}
	assert.False(t, te.exists("graphify-out/memory/LESSONS.md"))
}

func TestMCPRobustness(t *testing.T) {
	t.Run("empty input exits cleanly", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.stdin = strings.NewReader("")
		require.Equal(t, 0, te.run("mcp"))
		assert.Empty(t, te.stdout.String())
		assert.Empty(t, te.stderr.String())
	})

	t.Run("blank lines and EOF without newline are ignored", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		te.app.stdin = strings.NewReader("\n  \n{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}")
		require.Equal(t, 0, te.run("mcp"))
		resps := parseMCPLines(t, te.stdout.String())
		require.Len(t, resps, 1)
		assert.Nil(t, resps[0].Error)
	})

	t.Run("initialize without protocol version uses default", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
		require.Equal(t, 0, te.run("mcp"))
		resps := parseMCPLines(t, te.stdout.String())
		require.Len(t, resps, 1)
		var r struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		require.NoError(t, json.Unmarshal(resps[0].Result, &r))
		assert.Equal(t, mcpDefaultProtocolVersion, r.ProtocolVersion)
	})

	t.Run("invalid line does not stop later valid lines", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.stdin = strings.NewReader("{bad json\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"ping\"}\n")
		require.Equal(t, 0, te.run("mcp"))
		resps := parseMCPLines(t, te.stdout.String())
		require.Len(t, resps, 2)
		assert.NotNil(t, resps[0].Error)
		assert.Nil(t, resps[1].Error)
	})

	t.Run("unknown tool returns tool error without crashing", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope"}}`)
		require.Equal(t, 0, te.run("mcp"))
		resps := parseMCPLines(t, te.stdout.String())
		require.Len(t, resps, 1)
		require.NotNil(t, resps[0].Error)
		assert.Equal(t, -32602, resps[0].Error.Code)
	})
}
