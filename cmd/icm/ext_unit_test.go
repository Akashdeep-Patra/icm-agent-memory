package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMemoryCLIWorkflow covers the icm memory, knowlege, and export commands
// through the CLI command layer.
func TestMemoryCLIWorkflow(t *testing.T) {
	te := newTestEnv(t)
	require.Equal(t, 0, te.run("remember", "--kind", "decision", "--topic", "storage", "Use SQLite for project storage", "02-planning"))
	require.Equal(t, 0, te.run("remember", "--kind", "fact", "--topic", "build", "Build takes 30 seconds"))
	require.Equal(t, 0, te.run("remember", "--global", "--kind", "preference", "--topic", "style", "Prefer short status updates"))
	recs := te.app.readScopeLessons(scopeProject, te.root, false)
	require.Len(t, recs, 2)
	a, b := recs[0].ID, recs[1].ID

	// list: text, JSON, filters, search, errors.
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "list"))
	assert.Contains(t, te.stdout.String(), "Use SQLite for project storage")
	assert.Contains(t, te.stdout.String(), "[project/decision]")
	assert.Contains(t, te.stdout.String(), "stage=02-planning")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "list", "--scope", "global"))
	assert.Contains(t, te.stdout.String(), "Prefer short status updates")
	assert.NotContains(t, te.stdout.String(), "Build takes 30 seconds")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "list", "--json", "--kind", "fact"))
	var listOut struct {
		Count   int         `json:"count"`
		Records []memRecord `json:"records"`
	}
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &listOut))
	require.Equal(t, 1, listOut.Count)
	assert.Equal(t, "Build takes 30 seconds", listOut.Records[0].Text)
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "search", "SQLite", "--topic", "storage"))
	assert.Contains(t, te.stdout.String(), "Use SQLite")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "list", "--query", "nothing-matches"))
	assert.Contains(t, te.stdout.String(), "(no matching memory)")
	te.clearOutput()
	assert.Equal(t, 2, te.run("memory", "list", "--scope", "mars"))
	assert.Equal(t, 2, te.run("memory", "list", "--bogus"))

	// show: text, JSON, missing id, missing argument.
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "show", a))
	assert.Contains(t, te.stdout.String(), "links: 0, history: 1 entries")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "show", a, "--json"))
	assert.Contains(t, te.stdout.String(), `"record"`)
	te.clearOutput()
	assert.Equal(t, 1, te.run("memory", "show", "nope"))
	assert.Equal(t, 2, te.run("memory", "show"))

	// edit, pin/unpin, archive/restore, history.
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "edit", a, "Use SQLite for project storage and tests"))
	assert.Contains(t, te.stdout.String(), "Updated "+a)
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "pin", a))
	assert.Contains(t, te.stdout.String(), "pin "+a)
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "unpin", a))
	te.clearOutput()
	require.Equal(t, 1, te.run("memory", "pin", "nope"))
	assert.Equal(t, 2, te.run("memory", "pin"))
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "history", a))
	assert.Contains(t, te.stdout.String(), "add")
	assert.Contains(t, te.stdout.String(), "edit")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "history", a, "--json"))
	assert.Contains(t, te.stdout.String(), `"action"`)
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "history", "unknown-id"))
	assert.Contains(t, te.stdout.String(), "(no history)")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "restore-version", a, "1"))
	assert.Contains(t, te.stdout.String(), "to version 1")
	te.clearOutput()
	assert.Equal(t, 1, te.run("memory", "restore-version", a, "99"))
	assert.Equal(t, 2, te.run("memory", "restore-version", a))
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "archive", b))
	assert.Contains(t, te.stdout.String(), "Archived "+b)
	te.clearOutput()
	assert.Equal(t, 1, te.run("memory", "archive", "nope"))
	assert.Equal(t, 2, te.run("memory", "archive"))
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "restore", b))
	assert.Contains(t, te.stdout.String(), "Restored "+b)
	te.clearOutput()
	assert.Equal(t, 1, te.run("memory", "restore", "nope"))
	assert.Equal(t, 2, te.run("memory", "restore"))

	// link, unlink, errors.
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "link", a, "related", b, "--note", "both matter"))
	assert.Contains(t, te.stdout.String(), "Linked")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "unlink", a, "related", b))
	te.clearOutput()
	assert.Equal(t, 1, te.run("memory", "link", a, "related", "nope"))
	assert.Equal(t, 1, te.run("memory", "link", a, "bogus", b))
	assert.Equal(t, 2, te.run("memory", "link", a, "related"))

	// merge and review through the CLI.
	require.NoError(t, func() error {
		_, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Do not use SQLite for project storage", Kind: "decision", Topic: "storage"})
		return err
	}())
	conflict := te.app.readScopeLessons(scopeProject, te.root, false)
	require.Len(t, conflict, 3)
	c := conflict[2].ID
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "check", "--dry-run"))
	assert.Contains(t, te.stdout.String(), "opposite advice")
	assert.NotContains(t, te.stdout.String(), "[linked]")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "check"))
	assert.Contains(t, te.stdout.String(), "Conflicts were linked")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "check", "--json"))
	assert.Contains(t, te.stdout.String(), `"count"`)
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "review", a, c, "merge", "--text", "Use SQLite for project storage and tests only"))
	assert.Contains(t, te.stdout.String(), "Reviewed")
	te.clearOutput()
	require.Equal(t, 1, te.run("memory", "review", a, c, "keep"))
	assert.Equal(t, 2, te.run("memory", "review", a, c))
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "merge", a, b))
	assert.Contains(t, te.stdout.String(), "Merged")

	// topics, export, knowledge.
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "topics"))
	assert.Contains(t, te.stdout.String(), "storage (1)")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "topics", "--json"))
	assert.Contains(t, te.stdout.String(), `"topic"`)
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "topics"))
	assert.Contains(t, te.stdout.String(), "storage")
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "export", "--scope", "project", "--json"))
	var exportOut struct {
		Count int `json:"count"`
	}
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &exportOut))
	assert.Equal(t, 1, exportOut.Count)
	te.clearOutput()
	require.Equal(t, 0, te.run("knowledge"))
	assert.Contains(t, te.stdout.String(), "## storage")
	te.clearOutput()
	require.Equal(t, 0, te.run("knowledge", "--json"))
	assert.Contains(t, te.stdout.String(), `"topic"`)
	te.clearOutput()
	require.Equal(t, 0, te.run("knowledge", "topics"))
	assert.Contains(t, te.stdout.String(), "storage")
	te.clearOutput()
	assert.Equal(t, 2, te.run("memory", "bogus"))
	assert.Equal(t, 0, te.run("memory", "help"))

	// Empty knowledge and memory list.
	empty := newTestEnv(t)
	empty.clearOutput()
	require.Equal(t, 0, empty.run("knowledge"))
	assert.Contains(t, empty.stdout.String(), "(no memory yet)")
	empty.clearOutput()
	require.Equal(t, 0, empty.run("memory", "topics"))
	assert.Contains(t, empty.stdout.String(), "(no memory yet)")
}

func TestHandoffCLIWorkflow(t *testing.T) {
	te := newTestEnv(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "create", "--title", "Finish tests", "--goal", "Add e2e tests", "--owner", "dev"))
	assert.Contains(t, te.stdout.String(), "Created handoff")
	require.Equal(t, 0, te.run("handoff", "create", "--global", "--goal", "Global cleanup"))
	handoffs := te.app.listHandoffs(te.root, scopeAll, "")
	require.Len(t, handoffs, 2)
	var proj, glob handoff
	for _, h := range handoffs {
		if h.Scope == scopeGlobal {
			glob = h
		} else {
			proj = h
		}
	}
	require.NotEmpty(t, proj.ID)
	require.NotEmpty(t, glob.ID)

	// list filters and missing items.
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "list"))
	assert.Contains(t, te.stdout.String(), proj.ID)
	assert.Contains(t, te.stdout.String(), glob.ID)
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "list", "--scope", "global", "--json"))
	var listOut struct {
		Count    int       `json:"count"`
		Handoffs []handoff `json:"handoffs"`
	}
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &listOut))
	require.Equal(t, 1, listOut.Count)
	assert.Equal(t, glob.ID, listOut.Handoffs[0].ID)
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "list", "--status", "closed"))
	assert.Contains(t, te.stdout.String(), "(no handoffs)")
	te.clearOutput()
	assert.Equal(t, 2, te.run("handoff", "list", "--scope", "mars"))

	// show text, JSON, prompt, missing.
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "show", proj.ID))
	assert.Contains(t, te.stdout.String(), "Add e2e tests")
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "show", proj.ID, "--json"))
	assert.Contains(t, te.stdout.String(), `"goal"`)
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "show", proj.ID, "--prompt"))
	assert.Contains(t, te.stdout.String(), "Add e2e tests")
	te.clearOutput()
	assert.Equal(t, 1, te.run("handoff", "show", "missing-id"))
	assert.Equal(t, 2, te.run("handoff", "show"))

	// claim, update each section, close, reopen.
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "claim", proj.ID, "--owner", "alice"))
	assert.Contains(t, te.stdout.String(), "claimed")
	te.clearOutput()
	assert.Equal(t, 1, te.run("handoff", "claim", "missing-id"))
	for _, sec := range []string{"done", "blockers", "decisions", "verify"} {
		te.clearOutput()
		require.Equal(t, 0, te.run("handoff", "update", proj.ID, sec, "entry for "+sec))
		assert.Contains(t, te.stdout.String(), "Updated")
	}
	te.clearOutput()
	assert.Equal(t, 1, te.run("handoff", "update", proj.ID, "bogus", "text"))
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "close", proj.ID))
	assert.Contains(t, te.stdout.String(), "closed")
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "reopen", proj.ID))
	assert.Contains(t, te.stdout.String(), "open")
	te.clearOutput()
	assert.Equal(t, 1, te.run("handoff", "close", "missing-id"))
	te.clearOutput()
	assert.Equal(t, 2, te.run("handoff", "bogus"))
	te.clearOutput()
	assert.Equal(t, 0, te.run("handoff", "help"))
	te.clearOutput()
	assert.Equal(t, 1, te.run("handoff", "create"))
	te.clearOutput()
	assert.Equal(t, 2, te.run("handoff", "create", "--bogus", "x"))
}

func TestAIScrubberAllPatternsAndHelpers(t *testing.T) {
	cases := []string{
		"-----BEGIN RSA PRIVATE KEY-----\nMIIEow\n-----END RSA PRIVATE KEY-----",
		"aws AKIAIOSFODNN7EXAMPLE here",
		"ghp_abcdefghijklmnopqrstuvwxyz0123456789",
		"github_pat_abcdefghijklmnopqrstuvwxyz0123456789",
		"sk-proj-abcdefghijklmnopqrstuvwxyz123456",
		"AIzaSyA1234567890abcdefghijklmnopqrstuv",
		"xoxb-1234567890-abcdefghij",
		"Authorization: Bearer abcdefghijklmnop.qrst",
		"postgres://user:hunter2@db.local/app",
		"OPENAI_API_KEY=sk-abc1234567890123456",
		"db_password: supersecret",
		"MY_TOKEN=\"abcdef123456\"",
	}
	for _, in := range cases {
		out := scrubAISecrets(in)
		assert.Contains(t, out, "[REDACTED", "input should be scrubbed: %s", in)
		assert.NotEqual(t, in, out, "input should change: %s", in)
	}
	safe := "Run go test ./... and read docs/README.md before you commit."
	assert.Equal(t, safe, scrubAISecrets(safe))
	// A private key block keeps its message shape but no key body.
	pk := scrubAISecrets("key: -----BEGIN PRIVATE KEY-----\nSECRETBODY\n-----END PRIVATE KEY----- done")
	assert.NotContains(t, pk, "SECRETBODY")
	assert.Contains(t, pk, "done")

	// aiCleanAnswerText strips fences and surrounding prose.
	assert.Equal(t, `{"a":1}`, aiCleanAnswerText("```json\n{\"a\":1}\n```"))
	assert.Equal(t, `{"a":1}`, aiCleanAnswerText("Here is the answer:\n{\"a\":1}\nThanks"))
	assert.Equal(t, `{"a":1}`, aiCleanAnswerText("  {\"a\":1}  "))

	// Default models and key env names.
	assert.Equal(t, "haiku", aiDefaultModel("claude-code"))
	assert.Equal(t, "claude-3-5-haiku-latest", aiDefaultModel("anthropic"))
	assert.Equal(t, "gpt-4o-mini", aiDefaultModel("openai"))
	assert.Equal(t, "gemini-2.0-flash", aiDefaultModel("google"))
	assert.Equal(t, "", aiDefaultModel("command"))
	assert.Equal(t, "ANTHROPIC_API_KEY", aiKeyEnv("anthropic"))
	assert.Equal(t, "OPENAI_API_KEY", aiKeyEnv("openai"))
	assert.Equal(t, "GEMINI_API_KEY", aiKeyEnv("google"))
	assert.Equal(t, "", aiKeyEnv("command"))
	assert.Equal(t, "", aiKeyEnv("claude-code"))

	// providerKeyState reports presence without revealing values.
	te := newTestEnv(t)
	te.env["ANTHROPIC_API_KEY"] = "sk-ant-secret-value"
	te.env["OPENAI_API_KEY"] = ""
	te.env["GEMINI_API_KEY"] = "gemini-secret"
	_, model, ok := te.app.providerKeyState("anthropic", "")
	assert.True(t, ok)
	assert.Equal(t, "claude-3-5-haiku-latest", model)
	_, _, ok = te.app.providerKeyState("openai", "")
	assert.False(t, ok)
	_, model, ok = te.app.providerKeyState("google", "custom")
	assert.True(t, ok)
	assert.Equal(t, "custom", model)
	_, _, ok = te.app.providerKeyState("claude-code", "")
	assert.False(t, ok)
	_, _, ok = te.app.providerKeyState("unknown", "")
	assert.False(t, ok)

	// aiCallsOn only counts audit lines for the given day with a job.
	te.write("graphify-out/ai/audit.log", strings.Join([]string{
		`{"time":"2026-12-15T10:00:00Z","job":"summary","status":"ok"}`,
		`{"time":"2026-12-16T09:00:00Z","job":"test","status":"ok"}`,
		`{"time":"2026-12-16T09:05:00Z","job":"summary","status":"rejected"}`,
		`{"time":"2026-12-16T09:06:00Z","status":"ok"}`,
		`not json`,
		``,
	}, "\n")+"\n")
	assert.Equal(t, 2, te.app.aiCallsOn(te.root, "2026-12-16"))
	assert.Equal(t, 1, te.app.aiCallsOn(te.root, "2026-12-15"))
	assert.Equal(t, 0, te.app.aiCallsOn(te.root, "2026-12-14"))
	assert.Equal(t, "2026-12-16", te.app.aiToday())
	assert.NoError(t, te.app.appendAIAudit(te.root, aiAuditEntry{Job: "test", Status: "ok"}))
	assert.Equal(t, 3, te.app.aiCallsToday(te.root))
}

func TestAIExtraCLIAndUIEdges(t *testing.T) {
	te := newTestEnv(t)
	// CLI help and status text.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai"))
	assert.Contains(t, te.stdout.String(), "usage: icm ai")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "status"))
	assert.Contains(t, te.stdout.String(), "mode: off")
	assert.Contains(t, te.stdout.String(), "AI summaries are off")
	// Enable without a provider fails.
	te.clearOutput()
	assert.Equal(t, 1, te.run("ai", "enable"))
	assert.Contains(t, te.stderr.String(), "set a provider first")

	// Setup validation.
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "setup", "--provider", "command", "--command", testFakeProvider, "--daily-limit", "0"))
	assert.Equal(t, 2, te.run("ai", "setup", "--provider", "command", "--command", testFakeProvider, "--daily-limit", "abc"))
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "setup", "--provider", "command", "--command", testFakeProvider, "--bogus"))
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "assist", "--arg", "--fail", "--arg", "boom"))
	// A missing credential prints the env var hint.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "setup", "--provider", "anthropic", "--mode", "assist"))
	assert.Contains(t, te.stdout.String(), "ANTHROPIC_API_KEY")
	// AI test failure returns 1 and writes an error audit line.
	te.clearOutput()
	assert.Equal(t, 1, te.run("ai", "test"))
	// ai hook prints the snippet and edits nothing.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook"))
	assert.Contains(t, te.stdout.String(), "SessionEnd")
	assert.Contains(t, te.stdout.String(), "icm ai capture")
	// Queue filter and empty queue output.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "queue"))
	assert.Contains(t, te.stdout.String(), "(no pending proposals)")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "queue", "--status", "approved", "--json"))
	assert.Contains(t, te.stdout.String(), `"count": 0`)

	// Capture errors.
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "capture", "--client", "claude"))
	te.clearOutput()
	assert.Equal(t, 1, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/missing.jsonl")))
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "capture", "--client"))
	// Summarize usage and text mode through the fake provider.
	te.clearOutput()
	assert.Equal(t, 2, te.run("summarize"))
	te.clearOutput()
	assert.Equal(t, 2, te.run("summarize", "--bogus"))
	// run syntax errors.
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "run", "--limit", "0"))
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "run", "--bogus"))
	te.clearOutput()
	assert.Equal(t, 1, te.run("ai", "run", "--from-git", "HEAD~1..HEAD"))
	// import errors.
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "import", "--client", "claude"))
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "import", "--client", "codex", "--since", "bad"))
	te.clearOutput()
	assert.Equal(t, 2, te.run("ai", "import", "--bogus", "x"))
	// homeDir error during import.
	te.app.homeDir = func() (string, error) { return "", errText("no home") }
	te.clearOutput()
	assert.Equal(t, 1, te.run("ai", "import", "--client", "codex"))
	te.app.homeDir = func() (string, error) { return te.home, nil }

	// ai run while another worker holds the lock fails fast.
	aiSetupCommand(t, te, "assist", "--reply", "OK")
	te.write("graphify-out/tx.txt", "user: hello")
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx.txt")))
	lock, err := te.app.acquireLock(te.root, "graphify-out/ai/worker.lock", autoLockMaxAge)
	require.NoError(t, err)
	te.clearOutput()
	assert.Equal(t, 1, te.run("ai", "run"))
	assert.Contains(t, te.stderr.String(), "another AI worker is running")
	te.app.releaseAutoLock(lock)

	// Unknown provider and missing keys in provider layer.
	_, _, err = te.app.aiComplete(t.Context(), aiConfig{Mode: aiModeAssist, Provider: "bogus", KeyPresent: true}, "summary", "s", "u")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown provider")
	_, _, err = te.app.aiComplete(t.Context(), aiConfig{Mode: aiModeAssist, Provider: "command", KeyPresent: true}, "summary", "s", "u")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider command is empty")
	_, _, err = te.app.aiComplete(t.Context(), aiConfig{Mode: aiModeAssist, Provider: "anthropic", KeyPresent: true}, "summary", "s", "u")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ANTHROPIC_API_KEY")
	_, _, err = te.app.aiComplete(t.Context(), aiConfig{Mode: aiModeAssist, Provider: "openai", KeyPresent: true}, "summary", "s", "u")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "OPENAI_API_KEY")
	_, _, err = te.app.aiComplete(t.Context(), aiConfig{Mode: aiModeAssist, Provider: "google", KeyPresent: true}, "summary", "s", "u")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "GEMINI_API_KEY")

	// UI routes: base AI endpoint, method checks, unknown routes, settings read.
	srv := &uiServer{a: te.app, root: te.root, token: "test-token-123"}
	call := func(method, path string, body any) int {
		return uiRequest(t, srv, method, "/api/v1"+path, "127.0.0.1:8765", "", "test-token-123", body).Code
	}
	assert.Equal(t, http.StatusOK, call("GET", "/ai", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, call("POST", "/ai", map[string]any{}))
	assert.Equal(t, http.StatusOK, call("GET", "/ai/status", nil))
	assert.Equal(t, http.StatusOK, call("GET", "/ai/settings", nil))
	assert.Equal(t, http.StatusNotFound, call("GET", "/ai/unknown", nil))
	assert.Equal(t, http.StatusNotFound, call("GET", "/ai/proposals/x", nil))
	assert.Equal(t, http.StatusNotFound, call("GET", "/ai/undo/b1", nil))
	assert.Equal(t, http.StatusNotFound, call("GET", "/sessions/id/extra", nil))
	assert.Equal(t, http.StatusNotFound, call("GET", "/sessions/nope", nil))
	rec := uiRequest(t, srv, "GET", "/api/v1/ai/audit", "127.0.0.1:8765", "", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"entries":[]`)

	// MCP AI tools: argument errors and resource reads.
	resps := mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"icm://ai/proposals"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"icm://sessions/recent"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"session_save","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"session_save","arguments":{"summary":"s","memories":[{"text":"x","kind":"bogus","scope":"project"}]}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"session_save","arguments":{"summary":"s","memories":[{"text":"x","kind":"fact","scope":"all"}]}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"ai_undo","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"ai_proposals","arguments":{"status":"all"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"ai_review_proposal","arguments":{"id":"p1","action":"approve"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"session_save","arguments":{"summary":"s","memories":"bad"}}}`,
	)
	for i, resp := range resps {
		if i == 0 || i == 1 {
			contents, ok := resp["result"].(map[string]any)["contents"].([]any)
			require.True(t, ok && len(contents) > 0, "resource read %d should return contents", i)
			assert.NotEmpty(t, contents[0].(map[string]any)["text"])
			continue
		}
		_, isErr := mcpToolText(t, resp)
		if i == 6 {
			assert.False(t, isErr, "ai_proposals list should pass")
		} else {
			assert.True(t, isErr, "call %d should return a tool error", i)
		}
	}
}
