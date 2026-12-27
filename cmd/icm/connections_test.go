package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPRootFlagAndWorkspaceRoot(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir("other")
	require.Equal(t, 0, te.run("mcp", "--help"))
	assert.Contains(t, te.stdout.String(), "--root")
	te.clearOutput()

	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"cursor","version":"1.2.3"}}}`
	te.app.stdin = strings.NewReader(input)
	require.Equal(t, 0, te.run("mcp", "--root", te.path("other")))
	resps := parseMCPLines(t, te.stdout.String())
	require.Len(t, resps, 1)
	var initResult struct {
		ProtocolVersion string `json:"protocolVersion"`
		WorkspaceRoot   string `json:"workspaceRoot"`
	}
	require.NoError(t, json.Unmarshal(resps[0].Result, &initResult))
	assert.Equal(t, mcpDefaultProtocolVersion, initResult.ProtocolVersion)
	assert.Equal(t, filepath.Clean(te.path("other")), initResult.WorkspaceRoot)

	// --root=value is accepted too.
	te.clearOutput()
	te.app.stdin = strings.NewReader(input)
	require.Equal(t, 0, te.run("mcp", "--root="+te.path("other")))
	resps = parseMCPLines(t, te.stdout.String())
	require.Len(t, resps, 1)

	// Missing or non-directory roots fail clearly.
	te.clearOutput()
	require.Equal(t, 2, te.run("mcp", "--root"))
	assert.Contains(t, te.stderr.String(), "--root needs a path")
	te.clearOutput()
	require.Equal(t, 2, te.run("mcp", "--root", te.path("does-not-exist")))
	assert.Contains(t, te.stderr.String(), "not a directory")
}

func TestMCPRememberAuditRecordsClientNameAndVersion(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"claude-code","version":"1.9.0"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"remember_lesson","arguments":{"text":"Run audit tests","stage":"04-testing"}}}`,
	}, "\n")
	te.app.stdin = strings.NewReader(input)
	require.Equal(t, 0, te.run("mcp"))
	assert.Contains(t, te.read("graphify-out/mcp/audit.log"), "event=remember client=claude-code version=1.9.0 stage=04-testing text=Run audit tests")

	// A save without clientInfo still records "unknown" instead of dropping the line.
	te.clearOutput()
	te.app.stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"remember_lesson","arguments":{"text":"No client info"}}}`)
	require.Equal(t, 0, te.run("mcp"))
	assert.Contains(t, te.read("graphify-out/mcp/audit.log"), "event=remember client=unknown version=unknown")
}

func TestRepoMutationLockRejectsBusyAndReclaimsStale(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir("graphify-out")
	now := te.app.now()
	busy := fmt.Sprintf("pid=%d\nstarted=%s\ntoken=busy\n", os.Getpid(), now.UTC().Format(time.RFC3339Nano))
	te.write("graphify-out/.icm.lock", busy)
	require.Equal(t, 1, te.app.cmdConnect(te.root, []string{"agents"}, false))
	assert.Contains(t, te.stderr.String(), "another icm run is in progress")
	assert.False(t, te.exists("AGENTS.md"))
	te.clearOutput()

	// A dead owner is stale and is reclaimed safely.
	te.write("graphify-out/.icm.lock", "pid=999999\nstarted=2020-01-01T00:00:00Z\ntoken=old\n")
	require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"agents"}, false))
	assert.True(t, te.exists("AGENTS.md"))
	assert.False(t, te.exists("graphify-out/.icm.lock"))
}

func TestSharedRegistryMatchesHarnessRules(t *testing.T) {
	reg := loadAgentRegistry()
	assert.Equal(t, 1, reg.Version)
	assert.Contains(t, reg.SharedRules, "AGENTS.md")
	assert.Contains(t, reg.SharedRules, ".cursor/rules/icm-agent-memory.mdc")
	var ids []string
	for _, agent := range reg.Agents {
		ids = append(ids, agent.ID)
	}
	assert.ElementsMatch(t, []string{"vscode", "cursor", "claude", "gemini", "codex", "agents"}, ids)
	assert.Equal(t, "CLAUDE.md", registryPrimaryRule("claude"))
	assert.Equal(t, ".github/copilot-instructions.md", registryPrimaryRule("vscode"))
	assert.Equal(t, "AGENTS.md", registryPrimaryRule("codex"))
}
