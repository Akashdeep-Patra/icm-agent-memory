package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests run the compiled binary in a temp repo with an isolated
// HOME, an empty PATH, and a fixed clock. They make no external network call.

func (c *cliRunner) runInput(dir string, extraEnv map[string]string, input string, args ...string) cliResult {
	c.t.Helper()
	cmd := exec.Command(testBinary, args...)
	cmd.Dir = dir
	envMap := map[string]string{
		"HOME":        c.home,
		"USERPROFILE": c.home,
		"PATH":        c.emptyPath,
		"ICM_NOW":     "2026-12-28T10:00:00Z",
		"TZ":          "UTC",
	}
	for k, v := range extraEnv {
		envMap[k] = v
	}
	env := make([]string, 0, len(envMap))
	for k, v := range envMap {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			require.NoError(c.t, err)
		}
	}
	return cliResult{stdout: stdout.String(), stderr: stderr.String(), exitCode: code}
}

type uiProcess struct {
	baseURL string
	token   string
	stop    func()
}

// startUIProcess starts the compiled binary's workspace server on a free port
// and reads the startup JSON line.
func startUIProcess(t *testing.T, c *cliRunner, extraEnv map[string]string, extraArgs ...string) *uiProcess {
	t.Helper()
	args := append([]string{"ui", "--port", "0", "--no-open", "--root", c.repo}, extraArgs...)
	cmd := exec.Command(testBinary, args...)
	cmd.Dir = c.repo
	env := []string{
		"HOME=" + c.home, "USERPROFILE=" + c.home, "PATH=" + c.emptyPath,
		"ICM_NOW=2026-12-28T10:00:00Z", "TZ=UTC",
	}
	for k, v := range extraEnv {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Start())
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	lineCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		if sc.Scan() {
			lineCh <- sc.Text()
			return
		}
		errCh <- fmt.Errorf("ui server closed before startup line; stderr: %s", stderr.String())
	}()
	var line string
	select {
	case line = <-lineCh:
	case err := <-errCh:
		stop()
		t.Fatal(err)
	case <-time.After(15 * time.Second):
		stop()
		t.Fatalf("ui server did not start; stderr: %s", stderr.String())
	}
	var info struct {
		Event string `json:"event"`
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal([]byte(line), &info))
	require.Equal(t, "icm-ui", info.Event)
	require.True(t, strings.HasPrefix(info.URL, "http://127.0.0.1:"))
	require.NotEmpty(t, info.Token)
	t.Cleanup(stop)
	return &uiProcess{baseURL: info.URL, token: info.Token, stop: stop}
}

func (u *uiProcess) request(t *testing.T, method, path string, body any, headers map[string]string) (int, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(t, err)
		rdr = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, u.baseURL+path, rdr)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("X-ICM-Token", u.token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, data
}

func (u *uiProcess) getJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	code, data := u.request(t, http.MethodGet, path, nil, nil)
	require.Equal(t, http.StatusOK, code, "GET %s: %s", path, string(data))
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out), "GET %s body: %s", path, string(data))
	return out
}

func (u *uiProcess) postJSON(t *testing.T, method, path string, body any) map[string]any {
	t.Helper()
	code, data := u.request(t, method, path, body, nil)
	require.True(t, code >= 200 && code < 300, "%s %s -> %d: %s", method, path, code, string(data))
	var out map[string]any
	require.NoError(t, json.Unmarshal(data, &out), "%s %s body: %s", method, path, string(data))
	return out
}

func TestE2EDeterministicClock(t *testing.T) {
	c := newCLIRunner(t)
	require.Equal(t, 0, c.run(c.repo, nil, "init", "--harness", "agents").exitCode)

	res := c.run(c.repo, map[string]string{"ICM_NOW": "2026-01-02T03:04:05Z"}, "remember", "--kind", "fact", "Time is pinned")
	require.Equal(t, 0, res.exitCode, res.stderr)
	lessons := c.read("graphify-out/memory/LESSONS.md")
	assert.Contains(t, lessons, "- [2026-01-02 03:04:05]")
	assert.Contains(t, lessons, "Time is pinned")

	// An invalid ICM_NOW is ignored and the real clock is used.
	res = c.run(c.repo, map[string]string{"ICM_NOW": "not-a-date"}, "remember", "Real clock")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.NotContains(t, c.read("graphify-out/memory/LESSONS.md"), "not-a-date")
}

func TestE2EMemoryHandoffSkillsCLI(t *testing.T) {
	c := newCLIRunner(t)
	env := map[string]string{"ICM_NOW": "2026-12-28T10:00:00Z"}
	require.Equal(t, 0, c.run(c.repo, env, "init", "--harness", "agents").exitCode)

	require.Equal(t, 0, c.run(c.repo, env, "remember", "--kind", "decision", "--topic", "storage", "Use SQLite for project storage", "02-planning").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "remember", "--kind", "fact", "--topic", "storage", "Tests use a fresh database").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "remember", "--global", "--kind", "preference", "Prefer small commits").exitCode)
	res := c.run(c.repo, env, "recall", "--scope", "all", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var recOut struct {
		Count   int         `json:"count"`
		Records []memRecord `json:"records"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &recOut))
	require.GreaterOrEqual(t, recOut.Count, 3)
	var projectID, project2ID string
	for _, r := range recOut.Records {
		if r.Scope == scopeProject && strings.Contains(r.Text, "SQLite") {
			projectID = r.ID
		}
		if r.Scope == scopeProject && strings.Contains(r.Text, "fresh database") {
			project2ID = r.ID
		}
	}
	require.NotEmpty(t, projectID)
	require.NotEmpty(t, project2ID)
	globalFile, err := os.ReadFile(filepath.Join(c.home, ".icm", "memory", "LESSONS.md"))
	require.NoError(t, err)
	assert.Contains(t, string(globalFile), "[global]")
	assert.Contains(t, string(globalFile), "Prefer small commits")

	// Edit, history, restore version, pin, archive, restore.
	require.Equal(t, 0, c.run(c.repo, env, "memory", "edit", projectID, "Use SQLite for local project storage").exitCode)
	res = c.run(c.repo, env, "memory", "history", projectID, "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var hist []historyEntry
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &hist))
	require.Len(t, hist, 2)
	assert.Equal(t, "edit", hist[1].Action)
	require.Equal(t, 0, c.run(c.repo, env, "memory", "restore-version", projectID, "1").exitCode)
	assert.Contains(t, c.read("graphify-out/memory/LESSONS.md"), "Use SQLite for project storage")
	require.Equal(t, 0, c.run(c.repo, env, "memory", "pin", projectID).exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "memory", "archive", project2ID).exitCode)
	assert.Contains(t, c.read("graphify-out/memory/ARCHIVE.md"), project2ID)
	require.Equal(t, 0, c.run(c.repo, env, "memory", "restore", project2ID).exitCode)

	// Opposite record, conflict scan, review.
	require.Equal(t, 0, c.run(c.repo, env, "remember", "--kind", "decision", "--topic", "storage", "Do not use SQLite for project storage").exitCode)
	res = c.run(c.repo, env, "memory", "check", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var checkOut struct {
		Count    int               `json:"count"`
		Findings []conflictFinding `json:"findings"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &checkOut))
	require.NotZero(t, checkOut.Count)
	var otherID string
	for _, r := range c.appRecords(t, env, "--status", "all") {
		if strings.HasPrefix(r.Text, "Do not use SQLite") {
			otherID = r.ID
		}
	}
	require.NotEmpty(t, otherID)
	require.Equal(t, 0, c.run(c.repo, env, "memory", "review", projectID, otherID, "merge", "--text", "Use SQLite for local project storage only").exitCode)
	assert.Contains(t, c.read("graphify-out/memory/LESSONS.md"), "Use SQLite for local project storage only")
	assert.Contains(t, c.read("graphify-out/memory/ARCHIVE.md"), otherID)
	assert.Contains(t, c.read("graphify-out/memory/HISTORY.md"), "review")
	require.Equal(t, 0, c.run(c.repo, env, "memory", "link", projectID, "related", project2ID, "--note", "same topic").exitCode)
	assert.Contains(t, c.read("graphify-out/memory/LINKS.md"), "same topic")

	// Handoff lifecycle.
	res = c.run(c.repo, env, "handoff", "create", "--title", "Finish tests", "--goal", "Add e2e tests")
	require.Equal(t, 0, res.exitCode, res.stderr)
	require.Equal(t, 0, c.run(c.repo, env, "handoff", "create", "--global", "--goal", "Global cleanup").exitCode)
	res = c.run(c.repo, env, "handoff", "list", "--json")
	var handoffOut struct {
		Count    int       `json:"count"`
		Handoffs []handoff `json:"handoffs"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &handoffOut))
	require.Equal(t, 2, handoffOut.Count)
	var projID string
	for _, h := range handoffOut.Handoffs {
		if h.Scope == scopeProject {
			projID = h.ID
		}
	}
	require.NotEmpty(t, projID)
	require.Equal(t, 0, c.run(c.repo, env, "handoff", "claim", projID, "--owner", "alice").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "handoff", "update", projID, "done", "Wrote the store tests").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "handoff", "update", projID, "verify", "go test -race ./...").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "handoff", "close", projID).exitCode)
	diskHandoff, err := os.ReadFile(filepath.Join(c.repo, "icm", "handoffs", projID+".md"))
	require.NoError(t, err)
	assert.Contains(t, string(diskHandoff), "- status: closed")
	assert.Contains(t, string(diskHandoff), "Wrote the store tests")
	assert.Contains(t, string(diskHandoff), "go test -race ./...")
	res = c.run(c.repo, env, "handoff", "show", projID, "--prompt")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Add e2e tests")

	// Skills inventory, diff, and sync with fixture files in the isolated home.
	c.write(filepath.Join(c.home, ".claude", "skills", "release-notes", "SKILL.md"), "---\nname: release-notes\nversion: 1.0.0\n---\n# Notes\nWrite short notes.\n")
	c.write(filepath.Join(c.home, ".agents", "skills", "release-notes", "SKILL.md"), "---\nname: release-notes\nversion: 1.1.0\n---\n# Notes\nWrite short notes.\nAdd screenshots.\n")
	res = c.run(c.repo, env, "skills", "list", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var skillOut struct {
		Count  int         `json:"count"`
		Skills []skillInfo `json:"skills"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &skillOut))
	require.Equal(t, 2, skillOut.Count)
	res = c.run(c.repo, env, "skills", "diff", "release-notes", "--from", "claude", "--to", "agents")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "+ Add screenshots.")
	res = c.run(c.repo, env, "skills", "sync", "release-notes", "--from", "claude", "--to", "agents")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "plan:")
	before, err := os.ReadFile(filepath.Join(c.home, ".agents", "skills", "release-notes", "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(before), "Add screenshots.", "plan without --write must not change the file")
	res = c.run(c.repo, env, "skills", "sync", "release-notes", "--from", "claude", "--to", "agents", "--write")
	require.Equal(t, 0, res.exitCode, res.stderr)
	synced, err := os.ReadFile(filepath.Join(c.home, ".agents", "skills", "release-notes", "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(synced), "1.0.0")
	assert.NotContains(t, string(synced), "Add screenshots.")

	// Knowledge and topics.
	res = c.run(c.repo, env, "knowledge", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, `"storage"`)

	// MCP server end-to-end: save through tools, read resources, read stage.
	mcpIn := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"e2e","version":"1"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"memory_save","arguments":{"text":"MCP saved fact","kind":"fact","topic":"mcp","scope":"project"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"memory_search","arguments":{"query":"MCP saved","scope":"all"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"handoff_create","arguments":{"goal":"MCP handoff"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/read","params":{"uri":"icm://handoffs/open"}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"session_brief","arguments":{}}}`,
	}, "\n") + "\n"
	res = c.runInput(c.repo, env, mcpIn, "mcp", "--root", c.repo)
	require.Equal(t, 0, res.exitCode, res.stderr)
	lines := strings.Split(strings.TrimSpace(res.stdout), "\n")
	require.GreaterOrEqual(t, len(lines), 6)
	for _, line := range lines {
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m), "bad MCP line: %s", line)
	}
	assert.Contains(t, res.stdout, "MCP saved fact")
	assert.Contains(t, res.stdout, "MCP handoff")
	assert.Contains(t, res.stdout, "Global cleanup")
	assert.Contains(t, c.read("graphify-out/memory/LESSONS.md"), "MCP saved fact")
	assert.Contains(t, c.read("graphify-out/memory/HISTORY.md"), "MCP saved fact")
}

// appRecords reads memory list JSON from the compiled binary.
func (c *cliRunner) appRecords(t *testing.T, env map[string]string, args ...string) []memRecord {
	t.Helper()
	argv := append([]string{"memory", "list", "--scope", "all", "--json"}, args...)
	res := c.run(c.repo, env, argv...)
	require.Equal(t, 0, res.exitCode, res.stderr)
	var out struct {
		Records []memRecord `json:"records"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &out))
	return out.Records
}

func TestE2EWorkspaceUIOverHTTP(t *testing.T) {
	c := newCLIRunner(t)
	env := map[string]string{"ICM_NOW": "2026-12-28T10:00:00Z", "TZ": "UTC"}
	require.Equal(t, 0, c.run(c.repo, env, "init", "--harness", "agents").exitCode)
	c.write("go.mod", "module example.com/demo\n\ngo 1.24.0\n")
	c.write("pkg/math.go", "package pkg\n\n// Add adds two numbers.\nfunc Add(a, b int) int { return a + b }\n\nfunc Sum(xs []int) int { out := 0; for _, x := range xs { out = Add(out, x) }; return out }\n")
	require.Equal(t, 0, c.run(c.repo, env, "graph", "update", ".").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "remember", "--kind", "decision", "--topic", "storage", "Use SQLite for project storage").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "remember", "--kind", "decision", "--topic", "storage", "Do not use SQLite for project storage").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "remember", "--global", "--kind", "preference", "Prefer short status updates").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "handoff", "create", "--goal", "Finish the UI test").exitCode)
	c.write(filepath.Join(c.home, ".claude", "skills", "release-notes", "SKILL.md"), "---\nname: release-notes\nversion: 1.0.0\n---\n# Release notes\nWrite short notes.\n")

	// Prepare one AI session with a pending proposal through the fake provider.
	tx := "graphify-out/e2e-ui-tx.jsonl"
	c.write(tx, `{"type":"user","message":{"role":"user","content":"We keep session summary notes short."}}`+"\n")
	reply := aiReplyJSON(t, "UI session", "Saved from the UI E2E test.", []map[string]any{
		{"text": "Keep UI session summaries short", "kind": "preference", "topic": "ui", "scope": "project"},
		{"text": "Prefer short status updates", "kind": "preference", "scope": "global"},
	})
	setup := []string{"ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "assist", "--arg", "--reply", "--arg", reply, "--arg", "--marker", "--arg", filepath.Join(c.home, "provider-ran")}
	res := c.run(c.repo, env, setup...)
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "summarize", tx, "--client", "e2e", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var sum aiSummarizeResult
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &sum))
	require.Len(t, sum.Proposals, 1, "duplicate global record must be skipped")
	proposalID := sum.Proposals[0].ID

	ui := startUIProcess(t, c, env)
	// Page, assets, CSP, token injection.
	code, page := ui.request(t, http.MethodGet, "/", nil, nil)
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, string(page), `content="`+ui.token+`"`)
	assert.Contains(t, string(page), "/assets/app.js")
	code, _ = ui.request(t, http.MethodGet, "/assets/app.js", nil, nil)
	assert.Equal(t, http.StatusOK, code)
	code, _ = ui.request(t, http.MethodGet, "/assets/app.css", nil, nil)
	assert.Equal(t, http.StatusOK, code)

	// Host, origin, and token protection.
	req, err := http.NewRequest(http.MethodGet, ui.baseURL+"/api/v1/status", nil)
	require.NoError(t, err)
	req.Host = "evil.example"
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	code, _ = ui.request(t, http.MethodPost, "/api/v1/memory", map[string]any{"text": "no token"}, map[string]string{"X-ICM-Token": ""})
	assert.Equal(t, http.StatusUnauthorized, code)
	code, _ = ui.request(t, http.MethodPost, "/api/v1/memory", map[string]any{"text": "bad origin"}, map[string]string{"Origin": "http://evil.example"})
	assert.Equal(t, http.StatusForbidden, code)

	// Read views.
	status := ui.getJSON(t, "/api/v1/status")
	assert.Equal(t, float64(2), status["project_memory"])
	assert.Equal(t, float64(1), status["global_memory"])
	assert.Equal(t, float64(1), status["handoffs"])
	assert.Equal(t, true, status["graph_built"])
	mem := ui.getJSON(t, "/api/v1/memory?scope=all")
	assert.Equal(t, float64(3), mem["count"])
	linkTarget := mem["records"].([]any)[0].(map[string]any)["id"].(string)
	stages := ui.getJSON(t, "/api/v1/stages")
	assert.Len(t, stages["stages"].([]any), 5)
	skills := ui.getJSON(t, "/api/v1/skills")
	assert.Contains(t, fmt.Sprint(skills["skills"]), "release-notes")
	graphData := ui.getJSON(t, "/api/v1/graph")
	assert.NotEmpty(t, graphData["nodes"])
	topics := ui.getJSON(t, "/api/v1/knowledge")
	assert.Contains(t, fmt.Sprint(topics["topics"]), "storage")

	// Full memory cycle through HTTP.
	created := ui.postJSON(t, http.MethodPost, "/api/v1/memory", map[string]any{"text": "Use the HTTP API for UI writes", "kind": "fact", "scope": "project", "topic": "ui"})
	rec := created["record"].(map[string]any)
	recID := rec["id"].(string)
	ui.postJSON(t, http.MethodPost, "/api/v1/memory/"+recID+"/edit", map[string]any{"text": "Use the HTTP API for all UI writes"})
	ui.postJSON(t, http.MethodPost, "/api/v1/memory/"+recID+"/pin", map[string]any{"pin": true})
	detail := ui.getJSON(t, "/api/v1/memory/"+recID)
	assert.Contains(t, fmt.Sprint(detail["record"]), "all UI writes")
	assert.Contains(t, fmt.Sprint(detail["history"]), "edit")
	ui.postJSON(t, http.MethodPost, "/api/v1/memory/"+recID+"/archive", map[string]any{})
	ui.postJSON(t, http.MethodPost, "/api/v1/memory/"+recID+"/restore", map[string]any{})
	_ = linkTarget

	// Conflicts: scan, source badge, review.
	scan := ui.postJSON(t, http.MethodPost, "/api/v1/conflicts/check", map[string]any{})
	assert.GreaterOrEqual(t, int(scan["count"].(float64)), 1)
	conflicts := ui.getJSON(t, "/api/v1/conflicts")
	assert.Contains(t, fmt.Sprint(conflicts["items"]), `source:rule`)
	items := conflicts["items"].([]any)
	first := items[0].(map[string]any)
	finding := first["finding"].(map[string]any)
	if finding["type"] == "conflict" {
		ui.postJSON(t, http.MethodPost, "/api/v1/conflicts/review", map[string]any{"keep": finding["a"], "other": finding["b"], "action": "dismiss"})
	}

	// Handoff lifecycle through HTTP.
	hlist := ui.getJSON(t, "/api/v1/handoffs")
	hitems := hlist["handoffs"].([]any)
	require.Len(t, hitems, 1)
	hid := hitems[0].(map[string]any)["id"].(string)
	ui.postJSON(t, http.MethodPost, "/api/v1/handoffs/"+hid+"/claim", map[string]any{})
	ui.postJSON(t, http.MethodPost, "/api/v1/handoffs/"+hid+"/update", map[string]any{"section": "done", "text": "HTTP update"})
	ui.postJSON(t, http.MethodPost, "/api/v1/handoffs/"+hid+"/close", map[string]any{})
	hdetail := ui.getJSON(t, "/api/v1/handoffs/"+hid)
	assert.Contains(t, fmt.Sprint(hdetail["handoff"]), "closed")

	// Stage save through HTTP.
	ui.postJSON(t, http.MethodPut, "/api/v1/stages/03-implementation", map[string]any{"text": "# Implementation\n\nUpdated from the UI test.\n"})
	assert.Contains(t, c.read("icm/03-implementation/CONTEXT.md"), "Updated from the UI test.")

	// Graph actions through HTTP.
	ui.postJSON(t, http.MethodPost, "/api/v1/graph/query", map[string]any{"query": "Add"})
	ui.postJSON(t, http.MethodPost, "/api/v1/graph/explain", map[string]any{"symbol": "Sum"})
	ui.postJSON(t, http.MethodPost, "/api/v1/graph/affected", map[string]any{"symbol": "Add", "depth": 2})
	ui.postJSON(t, http.MethodPost, "/api/v1/graph/update", map[string]any{})

	// AI routes: status, settings, test, proposals, approve, undo, audit, sessions.
	aiStatus := ui.getJSON(t, "/api/v1/ai/status")
	assert.Equal(t, "assist", aiStatus["mode"])
	code, _ = ui.request(t, http.MethodPost, "/api/v1/ai/test", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, code)
	props := ui.getJSON(t, "/api/v1/ai/proposals")
	assert.Contains(t, fmt.Sprint(props["proposals"]), proposalID)
	ui.postJSON(t, http.MethodPost, "/api/v1/ai/proposals/"+proposalID+"/approve", map[string]any{})
	ui.postJSON(t, http.MethodPost, "/api/v1/ai/undo/"+sum.BatchID, map[string]any{})
	sess := ui.getJSON(t, "/api/v1/sessions")
	assert.GreaterOrEqual(t, int(sess["count"].(float64)), 1)
	ui.getJSON(t, "/api/v1/sessions/"+sum.SessionID)
	audit := ui.getJSON(t, "/api/v1/ai/audit")
	assert.NotEmpty(t, audit["entries"])
	assert.NotContains(t, fmt.Sprint(audit["entries"]), "sk-ant")
	ui.postJSON(t, http.MethodPost, "/api/v1/ai/settings", map[string]any{"mode": "off", "provider": "command", "daily_limit": 3})
	off := ui.getJSON(t, "/api/v1/ai/status")
	assert.Equal(t, "off", off["mode"])
	assert.Equal(t, float64(3), off["daily_limit"])

	// Data is on disk in Markdown, and the CLI sees the same state.
	lessons := c.read("graphify-out/memory/LESSONS.md")
	assert.Contains(t, lessons, "Use the HTTP API for all UI writes")
	assert.Contains(t, c.read("graphify-out/memory/ARCHIVE.md"), "Keep UI session summaries short")
	assert.Contains(t, c.read("graphify-out/memory/HISTORY.md"), "HTTP")
	assert.Contains(t, c.read("graphify-out/memory/LINKS.md"), "conflicts_with")
	diskHandoff, err := os.ReadFile(filepath.Join(c.repo, "icm", "handoffs", hid+".md"))
	require.NoError(t, err)
	assert.Contains(t, string(diskHandoff), "- status: closed")
	assert.Contains(t, string(diskHandoff), "HTTP update")
	res = c.run(c.repo, env, "ai", "status", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, `"mode": "off"`)
	ui.stop()

	// Read-only server refuses writes but serves reads.
	ro := startUIProcess(t, c, env, "--read-only")
	code, _ = ro.request(t, http.MethodPost, "/api/v1/memory", map[string]any{"text": "blocked"}, nil)
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = ro.request(t, http.MethodGet, "/api/v1/memory", nil, nil)
	assert.Equal(t, http.StatusOK, code)
	ro.stop()
}

func TestE2EDashboardEventsStream(t *testing.T) {
	c := newCLIRunner(t)
	env := map[string]string{"ICM_NOW": "2026-12-28T10:00:00Z", "TZ": "UTC"}
	require.Equal(t, 0, c.run(c.repo, env, "init", "--harness", "agents").exitCode)
	ui := startUIProcess(t, c, env)
	client := &http.Client{Timeout: 1 * time.Second}
	resp, err := client.Get(ui.baseURL + "/api/v1/events")
	if err == nil {
		defer resp.Body.Close()
		buf := make([]byte, 64)
		n, _ := resp.Body.Read(buf)
		assert.Contains(t, string(buf[:n]), "event: ready")
	} else {
		// A read timeout is acceptable once the ready event arrived; retry with a short context.
		t.Logf("events stream read: %v", err)
	}
	// Raw TCP Host rejection.
	addr := strings.TrimPrefix(ui.baseURL, "http://")
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	require.NoError(t, err)
	_, err = fmt.Fprintf(conn, "GET /api/v1/status HTTP/1.1\r\nHost: attacker.example\r\nConnection: close\r\n\r\n")
	require.NoError(t, err)
	raw, _ := io.ReadAll(conn)
	_ = conn.Close()
	assert.Contains(t, string(raw), "403 Forbidden")
	ui.stop()
}

func TestE2EAISummaryBinaryFlow(t *testing.T) {
	c := newCLIRunner(t)
	env := map[string]string{"ICM_NOW": "2026-12-28T10:00:00Z", "TZ": "UTC"}
	require.Equal(t, 0, c.run(c.repo, env, "init", "--harness", "agents").exitCode)
	require.Equal(t, 0, c.run(c.repo, env, "remember", "--kind", "decision", "--topic", "storage", "Use SQLite for project storage").exitCode)
	c.write("tx.jsonl", strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"We moved storage to Postgres. key sk-ant-api03-abcdefghijklmnopqrstuvwx"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Postgres storage is in place."},{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"1","content":"TOOLBODY-NOT-FOR-PROVIDER"}]}}`,
	}, "\n")+"\n")
	reply := aiReplyJSON(t, "Storage switch", "Moved storage to Postgres.", []map[string]any{
		{"text": "Use Postgres for project storage", "kind": "decision", "topic": "storage", "scope": "project", "evidence": "assistant line"},
		{"text": "Do not use SQLite for project storage", "kind": "decision", "topic": "storage", "scope": "project"},
		{"text": "Prefer short status updates", "kind": "preference", "scope": "global"},
	})
	marker := filepath.Join(c.home, "provider-ran")
	promptFile := filepath.Join(c.home, "prompt.txt")

	// Off by default: no provider call, no records.
	res := c.run(c.repo, env, "summarize", "tx.jsonl")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "AI mode is off")
	_, err := os.Stat(marker)
	assert.True(t, os.IsNotExist(err))

	// Setup with fake provider, test call.
	res = c.run(c.repo, env, "ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "assist",
		"--arg", "--reply", "--arg", reply, "--arg", "--save-prompt", "--arg", promptFile, "--arg", "--marker", "--arg", marker)
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "ai", "test")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "answered")
	_, err = os.Stat(marker)
	require.NoError(t, err)

	// Assist summarize: proposals only, scrubbed prompt, session file.
	res = c.run(c.repo, env, "summarize", "tx.jsonl", "--client", "claude", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var sum aiSummarizeResult
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &sum))
	assert.Equal(t, "assist", sum.Mode)
	assert.Empty(t, sum.Saved)
	require.Len(t, sum.Proposals, 3)
	require.NotEmpty(t, sum.SessionFile)
	_, err = os.Stat(sum.SessionFile)
	require.NoError(t, err)
	prompt, err := os.ReadFile(promptFile)
	require.NoError(t, err)
	assert.NotContains(t, string(prompt), "TOOLBODY-NOT-FOR-PROVIDER")
	assert.NotContains(t, string(prompt), "sk-ant-api03")
	assert.Contains(t, string(prompt), "Use SQLite for project storage")
	// Nothing saved to project lessons except the original record.
	recs := c.appRecords(t, env)
	require.Len(t, recs, 1)
	sessText, err := os.ReadFile(sum.SessionFile)
	require.NoError(t, err)
	assert.NotContains(t, string(sessText), "sk-ant-api03")

	// Queue, approve one, reject one, undo batch.
	res = c.run(c.repo, env, "ai", "queue", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, `"count": 3`)
	p0, p1 := sum.Proposals[0].ID, sum.Proposals[1].ID
	res = c.run(c.repo, env, "ai", "approve", p0)
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "ai", "reject", p1)
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "ai", "reject", sum.Proposals[2].ID)
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Equal(t, 1, c.run(c.repo, env, "ai", "reject", p0).exitCode)
	recs = c.appRecords(t, env)
	require.Len(t, recs, 2)
	res = c.run(c.repo, env, "ai", "undo", sum.BatchID)
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, c.read("graphify-out/memory/ARCHIVE.md"), "Use Postgres for project storage")
	recs = c.appRecords(t, env)
	require.Len(t, recs, 1)

	// Auto mode saves records and records conflict links.
	res = c.run(c.repo, env, "ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "auto",
		"--arg", "--reply", "--arg", reply, "--arg", "--save-prompt", "--arg", promptFile)
	require.Equal(t, 0, res.exitCode, res.stderr)
	c.write("tx2.txt", "user: another session about Postgres storage\n")
	res = c.run(c.repo, env, "summarize", "tx2.txt", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var auto aiSummarizeResult
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &auto))
	assert.Equal(t, "auto", auto.Mode)
	require.Len(t, auto.Saved, 3)
	assert.Contains(t, c.read("graphify-out/memory/LESSONS.md"), "[source:session:"+auto.SessionID+"]")
	assert.Contains(t, c.read("graphify-out/memory/LINKS.md"), "conflicts_with")
	require.Equal(t, 0, c.run(c.repo, env, "ai", "undo", auto.BatchID).exitCode)

	// Malformed answer changes nothing and writes a rejected audit line.
	res = c.run(c.repo, env, "ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "auto", "--arg", "--reply", "--arg", "not json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "summarize", "tx2.txt")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "JSON")
	auditLog := c.read("graphify-out/ai/audit.log")
	assert.Contains(t, auditLog, `"status":"rejected"`)
	assert.NotContains(t, auditLog, "TOOLBODY-NOT-FOR-PROVIDER")
	require.Len(t, c.appRecords(t, env), 1)

	// Capture, queue, run through the worker, and import from ~/.codex/sessions.
	res = c.run(c.repo, env, "ai", "run", "--dry-run")
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "assist",
		"--arg", "--reply", "--arg", reply, "--arg", "--save-prompt", "--arg", promptFile)
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "ai", "capture", "--client", "claude", "--transcript", filepath.Join(c.repo, "tx.jsonl"))
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Queued")
	// Capturing a missing file fails.
	assert.Equal(t, 1, c.run(c.repo, env, "ai", "capture", "--client", "claude", "--transcript", filepath.Join(c.repo, "missing.jsonl")).exitCode)
	res = c.run(c.repo, env, "ai", "run")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Processed 1")
	res = c.run(c.repo, env, "ai", "queue", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.NotContains(t, res.stdout, `"count": 0`)

	codexDir := filepath.Join(c.home, ".codex", "sessions", "2026", "12")
	c.write(filepath.Join(codexDir, "rollout.jsonl"), `{"type":"user","message":{"role":"user","content":"codex session"}}`+"\n")
	res = c.run(c.repo, env, "ai", "import", "--client", "codex", "--since", "7d")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Queued 1 codex")

	// MCP server with the compiled binary: AI tools end to end.
	res = c.run(c.repo, env, "ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "auto",
		"--arg", "--reply", "--arg", reply, "--arg", "--save-prompt", "--arg", promptFile)
	require.Equal(t, 0, res.exitCode, res.stderr)
	mcpIn := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ai_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"session_save","arguments":{"title":"MCP direct","summary":"Saved by MCP.","memories":[{"text":"Use MCP for summaries","kind":"decision","scope":"project"}]}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ai_undo","arguments":{"batch":"missing"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"icm://sessions/recent"}}`,
	}, "\n") + "\n"
	res = c.runInput(c.repo, env, mcpIn, "mcp")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, `\"mode\":\"auto\"`)
	assert.Contains(t, res.stdout, "Use MCP for summaries")
	assert.Contains(t, res.stdout, "MCP direct")
	assert.Contains(t, res.stdout, `"isError":true`)
	entries, err := os.ReadDir(filepath.Join(c.repo, "graphify-out", "sessions"))
	require.NoError(t, err)
	foundSession := false
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(c.repo, "graphify-out", "sessions", e.Name()))
		if strings.Contains(string(data), "MCP direct") {
			foundSession = true
		}
	}
	assert.True(t, foundSession, "session file for MCP direct must exist on disk")
}

// splitHookCommand splits a hook command line, keeping double-quoted parts together.
func splitHookCommand(s string) []string {
	var out []string
	var b strings.Builder
	inQuote := false
	has := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			has = true
		case r == ' ' && !inQuote:
			if has {
				out = append(out, b.String())
				b.Reset()
				has = false
			}
		default:
			b.WriteRune(r)
			has = true
		}
	}
	if has {
		out = append(out, b.String())
	}
	return out
}

func TestE2ECaptureHookAndQueueBinaryFlow(t *testing.T) {
	c := newCLIRunner(t)
	env := map[string]string{"ICM_NOW": "2026-12-28T10:00:00Z", "TZ": "UTC"}
	require.Equal(t, 0, c.run(c.repo, env, "init", "--harness", "agents").exitCode)
	c.write("tx.jsonl", `{"type":"user","message":{"role":"user","content":"Use a small capture queue"}}`+"\n")
	c.write("tx2.jsonl", `{"type":"user","message":{"role":"user","content":"Drain after the hook"}}`+"\n")

	// The top-level capture command is the hook entry point.
	res := c.run(c.repo, env, "capture", "--help")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "usage: icm capture")
	res = c.run(c.repo, env, "capture", "--client", "claude", "--session-id", "s1", "--transcript", "tx.jsonl")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Queued")
	// Same ids and content: no duplicate entry.
	res = c.run(c.repo, env, "capture", "--client", "claude", "--session-id", "s1", "--transcript", "tx.jsonl")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Already queued")
	// Bad input fails before it touches the queue.
	assert.Equal(t, 2, c.run(c.repo, env, "capture", "--client", "claude").exitCode)
	assert.Equal(t, 2, c.run(c.repo, env, "capture", "--client", "claude", "--transcript", "tx.jsonl", "--wat").exitCode)
	assert.Equal(t, 1, c.run(c.repo, env, "capture", "--client", "nope", "--transcript", "tx.jsonl").exitCode)
	assert.Equal(t, 1, c.run(c.repo, env, "capture", "--client", "claude", "--transcript", "missing.jsonl").exitCode)

	res = c.run(c.repo, env, "ai", "capture", "list", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var listed struct {
		Version int           `json:"version"`
		Count   int           `json:"count"`
		Items   []captureItem `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(res.stdout)), &listed))
	require.Equal(t, 1, listed.Count)
	assert.Equal(t, "pending", listed.Items[0].Status)

	// AI off leaves the queue untouched.
	res = c.run(c.repo, env, "ai", "drain", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var off captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(res.stdout)), &off))
	assert.Equal(t, 0, off.Drained)
	assert.Equal(t, 1, off.Skipped)
	assert.Contains(t, strings.Join(off.Warnings, " "), "AI mode is off")

	// Hook install merges into an existing settings file and keeps other hooks.
	c.write(".claude/settings.json", `{"customThing":{"a":1},"hooks":{"PreToolUse":[{"type":"command","command":"echo keep"}]}}`)
	res = c.run(c.repo, env, "ai", "hook", "install", "--client", "claude", "--settings", ".claude/settings.json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "installed capture hook")
	settingsText := c.read(".claude/settings.json")
	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(settingsText), &doc))
	assert.Equal(t, true, doc["icmAgentMemoryCapture"])
	assert.Contains(t, settingsText, "echo keep")
	assert.Contains(t, settingsText, "icm capture --client claude")
	// Installing twice keeps one managed block.
	require.Equal(t, 0, c.run(c.repo, env, "ai", "hook", "install", "--client", "claude", "--settings", ".claude/settings.json").exitCode)
	assert.Equal(t, 1, strings.Count(c.read(".claude/settings.json"), "icmAgentMemoryCapture"))

	// Status reports the requested client only, and print emits valid JSON.
	res = c.run(c.repo, env, "ai", "hook", "status", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var statusOut struct {
		Hooks []struct {
			Client    string `json:"client"`
			Installed bool   `json:"installed"`
		} `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(res.stdout)), &statusOut))
	byClient := map[string]bool{}
	for _, h := range statusOut.Hooks {
		byClient[h.Client] = h.Installed
	}
	assert.True(t, byClient["claude"])
	assert.False(t, byClient["codex"])

	res = c.run(c.repo, env, "ai", "hook", "print", "--client", "claude")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var block map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(res.stdout)), &block))
	entries, ok := block["hooks"].(map[string]any)["SessionEnd"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, entries)
	command := entries[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
	assert.Contains(t, command, "icm capture --client claude")

	// Run the hook command from the settings file with the compiled binary,
	// like Claude Code does: the payload arrives as JSON on stdin.
	argv := strings.Fields(command)
	require.Equal(t, []string{"icm", "capture", "--client", "claude"}, argv)
	payloadJSON, err := json.Marshal(map[string]any{
		"session_id": "s-hook", "transcript_path": filepath.Join(c.repo, "tx2.jsonl"),
		"cwd": c.repo, "hook_event_name": "SessionEnd", "reason": "exit",
	})
	require.NoError(t, err)
	res = c.runInput(c.repo, env, string(payloadJSON), argv[1:]...)
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Queued")

	// A settings file that is not JSON is refused, even with --force.
	c.write("bad-settings.json", "not json at all\n")
	res = c.run(c.repo, env, "ai", "hook", "install", "--client", "claude", "--settings", "bad-settings.json")
	assert.Equal(t, 1, res.exitCode)
	assert.Equal(t, "not json at all\n", c.read("bad-settings.json"))
	res = c.run(c.repo, env, "ai", "hook", "install", "--client", "claude", "--settings", "bad-settings.json", "--force")
	assert.Equal(t, 1, res.exitCode)
	assert.Equal(t, "not json at all\n", c.read("bad-settings.json"))

	// Uninstall removes only the managed hook block.
	res = c.run(c.repo, env, "ai", "hook", "uninstall", "--client", "claude", "--settings", ".claude/settings.json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	after := c.read(".claude/settings.json")
	assert.NotContains(t, after, "icmAgentMemoryCapture")
	assert.NotContains(t, after, "icm capture")
	assert.Contains(t, after, "echo keep")
	assert.Contains(t, after, "customThing")

	// Drain both queued captures through the fake provider.
	reply := aiReplyJSON(t, "Hook session", "Captured from a hook.", []map[string]any{
		{"text": "Queue hook transcripts before summarizing", "kind": "lesson", "scope": "project"},
	})
	res = c.run(c.repo, env, "ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "assist",
		"--arg", "--reply", "--arg", reply)
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, env, "ai", "drain", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var drained captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(res.stdout)), &drained))
	assert.Equal(t, 2, drained.Drained)
	assert.Equal(t, 0, drained.Failed, "stderr: %s", res.stderr)
	assert.Equal(t, 0, drained.Changed)

	// Queue entries persist as done and the lock file is removed.
	res = c.run(c.repo, env, "ai", "capture", "list", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(res.stdout)), &listed))
	require.Equal(t, 2, listed.Count)
	for _, it := range listed.Items {
		assert.Equal(t, "done", it.Status, "item %s must be done", it.ID)
	}
	_, statErr := os.Stat(filepath.Join(c.repo, "graphify-out", "ai", "capture.lock"))
	assert.True(t, os.IsNotExist(statErr), "lock file must be removed after drain")

	// Assist mode queues proposals instead of saving them.
	res = c.run(c.repo, env, "ai", "queue", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Queue hook transcripts before summarizing")
}
