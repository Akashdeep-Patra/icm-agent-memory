package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemoryScopesTagsAndRoundTrip(t *testing.T) {
	te := newTestEnv(t)
	// Old-format file must parse without changes.
	oldLine := "- [2026-12-15 09:00:00] [03-implementation] Run migrations before tests"
	te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n"+oldLine+"\n")
	recs := te.app.readScopeLessons(scopeProject, te.root, false)
	require.Len(t, recs, 1)
	assert.Equal(t, "lesson", recs[0].Kind)
	assert.Equal(t, "03-implementation", recs[0].Stage)
	assert.Equal(t, "Run migrations before tests", recs[0].Text)
	assert.Len(t, recs[0].ID, 6)
	assert.Equal(t, recs[0].ID, parseMemContent(oldLine+"\n", scopeProject, false)[0].ID, "derived id must be stable")
	// Untagged lines format back byte-identical.
	assert.Equal(t, oldLine, formatMemLine(recs[0].TS, memRecord{Text: recs[0].Text, Stage: recs[0].Stage}, false))

	// Save a typed project record through the CLI.
	te.clearOutput()
	require.Equal(t, 0, te.run("remember", "--kind", "decision", "--topic", "database", "--pin", "--source", "pr:7", "Use SQLite for local storage", "02-planning"))
	content := te.read("graphify-out/memory/LESSONS.md")
	assert.Contains(t, content, "Run migrations before tests")
	assert.Contains(t, content, "[03-implementation]")
	recs = te.app.readScopeLessons(scopeProject, te.root, false)
	require.Len(t, recs, 2)
	got := recs[1]
	assert.Equal(t, "decision", got.Kind)
	assert.Equal(t, "database", got.Topic)
	assert.Equal(t, "pr:7", got.Source)
	assert.Equal(t, "02-planning", got.Stage)
	assert.True(t, got.Pinned)
	assert.Contains(t, got.Text, "Use SQLite for local storage")
	assert.True(t, te.exists("graphify-out/memory/HISTORY.md"))

	// Global scope lives under home/.icm.
	te.clearOutput()
	require.Equal(t, 0, te.run("remember", "--global", "--kind", "preference", "Prefer small commits"))
	globalPath := te.home + "/.icm/memory/LESSONS.md"
	data, err := te.app.fs.ReadFile(globalPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "[global]")
	assert.Contains(t, string(data), "[kind:preference]")

	// ICM_HOME overrides the global folder.
	te.env["ICM_HOME"] = te.path("custom-icm")
	_, _, err = te.app.saveMemory(te.root, saveMemoryOpts{Text: "Global fact one", Scope: scopeGlobal, Kind: "fact"})
	require.NoError(t, err)
	custom, err := te.app.fs.ReadFile(te.path("custom-icm/memory/LESSONS.md"))
	require.NoError(t, err)
	assert.Contains(t, string(custom), "Global fact one")
	delete(te.env, "ICM_HOME")

	// Extended recall reads both scopes and marks them.
	te.clearOutput()
	require.Equal(t, 0, te.run("recall", "--scope", "all", "SQLite"))
	assert.Contains(t, te.stdout.String(), "Use SQLite for local storage")
	assert.Contains(t, te.stdout.String(), "[project/decision]")
	te.clearOutput()
	require.Equal(t, 0, te.run("recall", "--scope", "global"))
	assert.Contains(t, te.stdout.String(), "Prefer small commits")
	assert.NotContains(t, te.stdout.String(), "Use SQLite for local storage")
	te.clearOutput()
	require.Equal(t, 0, te.run("recall", "--scope", "project", "--kind", "decision"))
	assert.Contains(t, te.stdout.String(), "Use SQLite for local storage")
	assert.NotContains(t, te.stdout.String(), "Run migrations")
	te.clearOutput()
	require.Equal(t, 0, te.run("recall", "--scope", "all", "--json"))
	var parsed struct {
		Count   int         `json:"count"`
		Records []memRecord `json:"records"`
	}
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &parsed))
	assert.GreaterOrEqual(t, parsed.Count, 3)

	// Classic recall without new flags keeps working.
	te.clearOutput()
	require.Equal(t, 0, te.run("recall"))
	assert.Contains(t, te.stdout.String(), "Use SQLite for local storage")
	// Invalid flags fail cleanly.
	te.clearOutput()
	assert.Equal(t, 1, te.run("remember", "--kind", "bogus", "bad kind"))
	assert.Equal(t, 2, te.run("recall", "--scope", "mars"))
}

func TestMemoryHistoryLinksArchiveMerge(t *testing.T) {
	te := newTestEnv(t)
	r1, created, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Original decision text", Kind: "decision", Topic: "api"})
	require.NoError(t, err)
	assert.True(t, created)
	r2, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Second related decision", Kind: "decision", Topic: "api"})
	require.NoError(t, err)
	// Saving the same text again is a duplicate and creates nothing.
	same, created2, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Original decision text", Kind: "decision", Topic: "api"})
	require.NoError(t, err)
	assert.False(t, created2)
	assert.Equal(t, r1.ID, same.ID)

	// History: add then edit, then restore version 1.
	hist := te.app.memoryHistory(te.root, r1.ID)
	require.Len(t, hist, 1)
	assert.Equal(t, "add", hist[0].Action)
	require.NoError(t, func() error { _, err := te.app.editMemory(te.root, r1.ID, "Edited decision text"); return err }())
	hist = te.app.memoryHistory(te.root, r1.ID)
	require.Len(t, hist, 2)
	assert.Equal(t, "edit", hist[1].Action)
	assert.Equal(t, "Original decision text", hist[1].Old)
	restored, err := te.app.restoreVersion(te.root, r1.ID, 1)
	require.NoError(t, err)
	assert.Equal(t, "Original decision text", restored.Text)
	_, err = te.app.restoreVersion(te.root, r1.ID, 99)
	assert.Error(t, err)

	// Pin and unpin.
	rec, err := te.app.pinMemory(te.root, r1.ID, true)
	require.NoError(t, err)
	assert.True(t, rec.Pinned)
	rec, err = te.app.pinMemory(te.root, r1.ID, false)
	require.NoError(t, err)
	assert.False(t, rec.Pinned)

	// Link and unlink.
	require.NoError(t, te.app.linkMemory(te.root, r1.ID, "depends_on", r2.ID, "needs r2"))
	links, err := te.app.readLinks(te.root)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, "depends_on", links[0].Kind)
	assert.Error(t, te.app.linkMemory(te.root, r1.ID, "nonsense", r2.ID, ""))
	assert.Error(t, te.app.linkMemory(te.root, r1.ID, "related", "missing", ""))
	require.NoError(t, te.app.linkMemory(te.root, r1.ID, "supports", r2.ID, ""))
	// Duplicate link is ignored.
	require.NoError(t, te.app.linkMemory(te.root, r1.ID, "depends_on", r2.ID, "again"))
	links, _ = te.app.readLinks(te.root)
	assert.Len(t, links, 2)
	require.NoError(t, te.app.unlinkMemory(te.root, r1.ID, "depends_on", r2.ID))
	links, _ = te.app.readLinks(te.root)
	assert.Len(t, links, 1)
	assert.Error(t, te.app.unlinkMemory(te.root, r1.ID, "depends_on", r2.ID))

	// Archive, find in archive, restore.
	require.NoError(t, te.app.archiveMemory(te.root, r2.ID))
	active := te.app.listMemory(te.root, scopeAll, "", "", "", "")
	assert.Len(t, active, 1)
	archived := te.app.listMemory(te.root, scopeAll, "", "", "", "archived")
	require.Len(t, archived, 1)
	assert.Equal(t, r2.ID, archived[0].ID)
	assert.True(t, archived[0].Archived)
	require.NoError(t, te.app.restoreMemory(te.root, r2.ID))
	active = te.app.listMemory(te.root, scopeAll, "", "", "", "")
	assert.Len(t, active, 2)

	// Merge archives the other record and adds a supersedes link row in history.
	merged, err := te.app.mergeMemory(te.root, r1.ID, r2.ID, "")
	require.NoError(t, err)
	assert.Contains(t, merged.Text, "Original decision text")
	assert.Contains(t, merged.Text, "Second related decision")
	active = te.app.listMemory(te.root, scopeAll, "", "", "", "")
	assert.Len(t, active, 1)
	links, _ = te.app.readLinks(te.root)
	foundSupersedes := false
	for _, l := range links {
		if l.Kind == "supersedes" && l.From == r1.ID && l.To == r2.ID {
			foundSupersedes = true
		}
	}
	assert.True(t, foundSupersedes)
	assert.NotEmpty(t, te.app.memoryHistory(te.root, r1.ID))
}

func TestConflictCheckAndReview(t *testing.T) {
	te := newTestEnv(t)
	a, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Use SQLite for project storage", Kind: "decision", Topic: "storage"})
	require.NoError(t, err)
	b, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Do not use SQLite for project storage", Kind: "decision", Topic: "storage"})
	require.NoError(t, err)
	// Global record also participates in the scan.
	g, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Never use SQLite for project storage in any repo", Kind: "preference", Scope: scopeGlobal, Topic: "storage"})
	require.NoError(t, err)
	// Unrelated record must not be flagged.
	_, _, err = te.app.saveMemory(te.root, saveMemoryOpts{Text: "Deploy on Tuesdays with the release captain", Kind: "fact"})
	require.NoError(t, err)

	findings, err := te.app.checkConflicts(te.root, false)
	require.NoError(t, err)
	conflictPairs := map[string]conflictFinding{}
	for _, f := range findings {
		if f.Type == "conflict" {
			conflictPairs[f.A+"|"+f.B] = f
			conflictPairs[f.B+"|"+f.A] = f
		}
	}
	assert.Contains(t, conflictPairs, a.ID+"|"+b.ID)
	assert.Contains(t, conflictPairs, a.ID+"|"+g.ID)
	// A record and a global record that disagree are flagged across scopes.
	_, hasProjectGlobal := conflictPairs[a.ID+"|"+g.ID]
	assert.True(t, hasProjectGlobal)
	// Dry run must not write links.
	links, _ := te.app.readLinks(te.root)
	assert.Empty(t, links)

	// Persist adds links; continuing scan adds no duplicate rows.
	findings, err = te.app.checkConflicts(te.root, true)
	require.NoError(t, err)
	links, _ = te.app.readLinks(te.root)
	assert.NotEmpty(t, links)
	countLinks := len(links)
	_, err = te.app.checkConflicts(te.root, true)
	require.NoError(t, err)
	links2, _ := te.app.readLinks(te.root)
	assert.Equal(t, countLinks, len(links2))

	// Review keep archives the other record and marks the link resolved.
	require.NoError(t, te.app.reviewConflict(te.root, a.ID, b.ID, "keep", ""))
	rec, err := te.app.findMemory(te.root, b.ID)
	require.NoError(t, err)
	assert.True(t, rec.Archived)
	links, _ = te.app.readLinks(te.root)
	resolvedFound := false
	for _, l := range links {
		if l.Kind == "conflicts_with" && strings.Contains(l.Note, "resolved:keep") {
			resolvedFound = true
		}
	}
	assert.True(t, resolvedFound)
	// Reviewing again reports a clear error for the missing link pair.
	assert.Error(t, te.app.reviewConflict(te.root, a.ID, b.ID, "keep", ""))

	// Version mismatch pattern.
	v1, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "The billing API version 2.3 is current", Kind: "fact"})
	require.NoError(t, err)
	v2, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "The billing API version 2.4 is current", Kind: "fact"})
	require.NoError(t, err)
	findings, _ = te.app.checkConflicts(te.root, false)
	foundVersion := false
	for _, f := range findings {
		if f.Type == "conflict" && ((f.A == v1.ID && f.B == v2.ID) || (f.A == v2.ID && f.B == v1.ID)) {
			foundVersion = true
			assert.Contains(t, f.Reason, "2.3")
		}
	}
	assert.True(t, foundVersion)

	// Failed approach warning.
	failed, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Tried Redis for the job queue; it failed because jobs were lost", Kind: "failed"})
	require.NoError(t, err)
	good, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Use Redis for the job queue in production", Kind: "decision"})
	require.NoError(t, err)
	findings, _ = te.app.checkConflicts(te.root, false)
	foundFailed := false
	for _, f := range findings {
		if f.Type == "failed_warning" && ((f.A == failed.ID && f.B == good.ID) || (f.A == good.ID && f.B == failed.ID)) {
			foundFailed = true
		}
	}
	assert.True(t, foundFailed)

	// CLI check and review exit codes.
	te.clearOutput()
	require.Equal(t, 0, te.run("memory", "check", "--dry-run", "--json"))
	var out struct {
		Count    int               `json:"count"`
		Findings []conflictFinding `json:"findings"`
	}
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &out))
	assert.GreaterOrEqual(t, out.Count, 2)
}

func TestHandoffs(t *testing.T) {
	te := newTestEnv(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "create", "--title", "Finish MCP", "--goal", "Add the handoff tools"))
	assert.Contains(t, te.stdout.String(), "Created handoff h")
	list := te.app.listHandoffs(te.root, scopeAll, "")
	require.Len(t, list, 1)
	h := list[0]
	assert.Equal(t, "open", h.Status)
	assert.Equal(t, scopeProject, h.Scope)
	assert.Equal(t, "Finish MCP", h.Title)
	assert.True(t, te.exists("icm/handoffs/"+h.ID+".md"))

	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "claim", h.ID, "--owner", "codex"))
	h, err := te.app.findHandoff(te.root, h.ID)
	require.NoError(t, err)
	assert.Equal(t, "claimed", h.Status)
	assert.Equal(t, "codex", h.Owner)

	require.Equal(t, 0, te.run("handoff", "update", h.ID, "done", "Wrote store tests"))
	require.Equal(t, 0, te.run("handoff", "update", h.ID, "blockers", "Needs review"))
	require.Equal(t, 0, te.run("handoff", "update", h.ID, "verify", "make test"))
	h, _ = te.app.findHandoff(te.root, h.ID)
	assert.Equal(t, []string{"Wrote store tests"}, h.Done)
	assert.Equal(t, []string{"Needs review"}, h.Blockers)
	assert.Equal(t, []string{"make test"}, h.Verify)
	prompt := handoffPrompt(h)
	assert.Contains(t, prompt, "Wrote store tests")
	assert.Contains(t, prompt, "Add the handoff tools")
	te.clearOutput()
	require.Equal(t, 0, te.run("handoff", "show", h.ID, "--prompt"))
	assert.Equal(t, prompt, te.stdout.String())

	require.Equal(t, 0, te.run("handoff", "close", h.ID))
	h, _ = te.app.findHandoff(te.root, h.ID)
	assert.Equal(t, "closed", h.Status)
	require.Equal(t, 0, te.run("handoff", "list", "--status", "open", "--json"))
	assert.Contains(t, te.stdout.String(), "\"count\": 0")
	require.Equal(t, 0, te.run("handoff", "reopen", h.ID))
	h, _ = te.app.findHandoff(te.root, h.ID)
	assert.Equal(t, "open", h.Status)

	// Global handoff lands under ~/.icm/handoffs.
	gh, err := te.app.createHandoff(te.root, scopeGlobal, "", "Global chore", "")
	require.NoError(t, err)
	_, statErr := te.app.fs.Stat(te.home + "/.icm/handoffs/" + gh.ID + ".md")
	assert.NoError(t, statErr)
	assert.Len(t, te.app.listHandoffs(te.root, scopeGlobal, ""), 1)
	assert.Len(t, te.app.listHandoffs(te.root, scopeAll, ""), 2)

	// Errors are clean and do not change state.
	assert.Error(t, func() error { _, err := te.app.updateHandoff(te.root, h.ID, "bogus", "x"); return err }())
	assert.Error(t, func() error { _, err := te.app.setHandoffState(te.root, h.ID, "bogus", ""); return err }())
	assert.Error(t, func() error { _, err := te.app.findHandoff(te.root, "../escape"); return err }())
	te.clearOutput()
	assert.Equal(t, 1, te.run("handoff", "show", "hmissing"))
}

func TestSkillsInventoryDiffAndSync(t *testing.T) {
	te := newTestEnv(t)
	skillA := "---\nname: release-notes\nversion: 1.0.0\n---\n# Release notes\nWrite short notes.\n"
	skillB := "---\nname: release-notes\nversion: 1.1.0\n---\n# Release notes\nWrite short notes.\nAdd screenshots.\n"
	writeHome := func(rel, content string) {
		p := te.home + "/" + rel
		require.NoError(t, te.app.fs.MkdirAll(strings.TrimSuffix(p, "/SKILL.md"), 0o755))
		require.NoError(t, te.app.fs.WriteFile(p, []byte(content), 0o644))
	}
	writeHome(".claude/skills/release-notes/SKILL.md", skillA)
	writeHome(".codex/skills/release-notes/SKILL.md", skillB)
	writeHome(".claude/skills/other/SKILL.md", "---\nname: other\n---\nOther\n")

	te.clearOutput()
	require.Equal(t, 0, te.run("skills", "list", "--json"))
	var out struct {
		Count  int         `json:"count"`
		Skills []skillInfo `json:"skills"`
	}
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &out))
	assert.Equal(t, 3, out.Count)
	foundVersions := map[string]string{}
	for _, s := range out.Skills {
		if s.Name == "release-notes" {
			foundVersions[s.Source] = s.Version
		}
	}
	assert.Equal(t, "1.0.0", foundVersions["claude"])
	assert.Equal(t, "1.1.0", foundVersions["codex"])

	te.clearOutput()
	require.Equal(t, 0, te.run("skills", "show", "release-notes", "--source", "claude"))
	assert.Contains(t, te.stdout.String(), "Write short notes.")
	assert.NotContains(t, te.stdout.String(), "Add screenshots.")

	te.clearOutput()
	require.Equal(t, 0, te.run("skills", "diff", "release-notes", "--from", "claude", "--to", "codex"))
	diff := te.stdout.String()
	assert.Contains(t, diff, "+++ codex")
	assert.Contains(t, diff, "+ Add screenshots.")
	assert.Contains(t, diff, "- version: 1.0.0")

	// Sync without --write only prints a plan.
	te.clearOutput()
	require.Equal(t, 0, te.run("skills", "sync", "release-notes", "--from", "codex", "--to", "claude"))
	assert.Contains(t, te.stdout.String(), "plan:")
	data, _ := te.app.fs.ReadFile(te.home + "/.claude/skills/release-notes/SKILL.md")
	assert.Equal(t, skillA, string(data))

	// With --write it replaces the file and keeps a backup.
	te.clearOutput()
	require.Equal(t, 0, te.run("skills", "sync", "release-notes", "--from", "codex", "--to", "claude", "--write"))
	assert.Contains(t, te.stdout.String(), "copied release-notes")
	data, _ = te.app.fs.ReadFile(te.home + "/.claude/skills/release-notes/SKILL.md")
	assert.Equal(t, skillB, string(data))
	entries, err := te.app.fs.ReadDir(te.home + "/.claude/skills/release-notes")
	require.NoError(t, err)
	backupFound := false
	for _, e := range entries {
		if strings.Contains(e.Name(), ".bak-") {
			backupFound = true
		}
	}
	assert.True(t, backupFound)

	// Unknown skill or source returns an error.
	te.clearOutput()
	assert.Equal(t, 1, te.run("skills", "show", "missing-skill"))
	assert.Equal(t, 1, te.run("skills", "sync", "release-notes", "--from", "codex", "--to", "nowhere"))
}

func mcpCallLines(t *testing.T, te *testEnv, lines ...string) []map[string]any {
	t.Helper()
	te.clearOutput()
	te.app.stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	require.Equal(t, 0, te.run("mcp"))
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(te.stdout.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m), "output line: %s", line)
		out = append(out, m)
	}
	return out
}

func mcpToolText(t *testing.T, resp map[string]any) (string, bool) {
	t.Helper()
	result, ok := resp["result"].(map[string]any)
	require.True(t, ok, "missing result: %v", resp)
	content, ok := result["content"].([]any)
	require.True(t, ok && len(content) > 0)
	text, _ := content[0].(map[string]any)["text"].(string)
	isErr, _ := result["isError"].(bool)
	return text, isErr
}

func TestMCPExtendedToolsAndResources(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir("icm/01-problem")
	te.write("icm/01-problem/CONTEXT.md", "# Problem\n\nGoal here.\n")
	resps := mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	)
	initResult := resps[0]["result"].(map[string]any)
	assert.Contains(t, initResult["instructions"], "project memory")
	assert.Contains(t, initResult["capabilities"], "resources")
	var list struct {
		Tools []mcpTool `json:"tools"`
	}
	require.NoError(t, json.Unmarshal(mustJSON(t, resps[1]["result"]), &list))
	names := map[string]bool{}
	for _, tool := range list.Tools {
		require.NotEmpty(t, tool.Description)
		require.NotNil(t, tool.InputSchema)
		names[tool.Name] = true
	}
	for _, want := range []string{"memory_search", "memory_save", "memory_get", "memory_list", "memory_link", "memory_history", "memory_restore", "memory_forget", "memory_merge", "memory_review", "memory_check_conflicts", "handoff_create", "handoff_claim", "handoff_update", "stage_get", "stage_update", "graph_explain", "session_brief", "status", "doctor_summary", "knowledge_topics"} {
		assert.True(t, names[want], "missing MCP tool %s", want)
	}
	assert.GreaterOrEqual(t, len(list.Tools), 30)

	// Save one project decision and one global preference.
	resps = mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"memory_save","arguments":{"text":"Use SQLite for local storage","kind":"decision","topic":"storage","stage":"02-planning"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"memory_save","arguments":{"text":"Prefer small commits","kind":"preference","scope":"global"}}}`,
	)
	text, isErr := mcpToolText(t, resps[0])
	require.False(t, isErr, text)
	var saved struct {
		Record memRecord `json:"record"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &saved))
	id1 := saved.Record.ID
	require.NotEmpty(t, id1)
	text, isErr = mcpToolText(t, resps[1])
	require.False(t, isErr, text)
	require.NoError(t, json.Unmarshal([]byte(text), &saved))
	id2 := saved.Record.ID
	assert.Equal(t, scopeGlobal, saved.Record.Scope)

	// Search across scopes, get, link, history, forget, restore, merge.
	resps = mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"memory_search","arguments":{"query":"SQLite storage","scope":"all"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"memory_get","arguments":{"id":"`+id1+`"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"memory_link","arguments":{"from":"`+id1+`","kind":"related","to":"`+id2+`"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"memory_history","arguments":{"id":"`+id1+`"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"memory_forget","arguments":{"id":"`+id1+`"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"memory_list","arguments":{"scope":"all"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"memory_restore_record","arguments":{"id":"`+id1+`"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"memory_save","arguments":{"text":"Do not use SQLite for local storage","kind":"decision","topic":"storage"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"memory_check_conflicts","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"memory_merge","arguments":{"keep":"`+id2+`","other":"`+id1+`"}}}`,
	)
	text, isErr = mcpToolText(t, resps[0])
	require.False(t, isErr, text)
	assert.Contains(t, text, id1)
	assert.Contains(t, text, "Use SQLite for local storage")
	text, _ = mcpToolText(t, resps[1])
	assert.Contains(t, text, "Use SQLite for local storage")
	text, isErr = mcpToolText(t, resps[2])
	require.False(t, isErr, text)
	text, _ = mcpToolText(t, resps[3])
	assert.Contains(t, text, `"action":"add"`)
	text, isErr = mcpToolText(t, resps[4])
	require.False(t, isErr, text)
	text, _ = mcpToolText(t, resps[5])
	assert.NotContains(t, text, "Use SQLite for local storage")
	text, isErr = mcpToolText(t, resps[6])
	require.False(t, isErr, text)
	text, isErr = mcpToolText(t, resps[8])
	require.False(t, isErr, text)
	assert.Contains(t, text, `"type":"conflict"`)
	text, isErr = mcpToolText(t, resps[9])
	require.False(t, isErr, text)
	assert.Contains(t, text, `"kept"`)

	// Handoff tools.
	resps = mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"handoff_create","arguments":{"goal":"Ship the UI"}}}`,
	)
	text, isErr = mcpToolText(t, resps[0])
	require.False(t, isErr, text)
	var h handoff
	require.NoError(t, json.Unmarshal([]byte(text), &h))
	resps = mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"handoff_claim","arguments":{"id":"`+h.ID+`"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"handoff_update","arguments":{"id":"`+h.ID+`","section":"done","text":"Built the server"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"handoff_get","arguments":{"id":"`+h.ID+`","format":"prompt"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"handoff_close","arguments":{"id":"`+h.ID+`"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"handoff_list","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"handoff_reopen","arguments":{"id":"`+h.ID+`"}}}`,
	)
	text, _ = mcpToolText(t, resps[0])
	assert.Contains(t, text, `"status":"claimed"`)
	text, _ = mcpToolText(t, resps[1])
	assert.Contains(t, text, "Built the server")
	text, isErr = mcpToolText(t, resps[2])
	require.False(t, isErr)
	assert.Contains(t, text, "Ship the UI")
	text, _ = mcpToolText(t, resps[3])
	assert.Contains(t, text, `"status":"closed"`)
	text, _ = mcpToolText(t, resps[4])
	assert.Contains(t, text, h.ID)
	text, _ = mcpToolText(t, resps[5])
	assert.Contains(t, text, `"status":"open"`)

	// Stage tools and resources.
	resps = mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"stage_get","arguments":{"stage":"01-problem"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"stage_update","arguments":{"stage":"01-problem","text":"changed","dry_run":true}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"icm://stage/01-problem"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"session_brief","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"status","arguments":{}}}`,
	)
	text, isErr = mcpToolText(t, resps[0])
	require.False(t, isErr)
	assert.Contains(t, text, "Goal here.")
	text, isErr = mcpToolText(t, resps[1])
	require.False(t, isErr)
	assert.Contains(t, text, `"dry_run":true`)
	// Dry run must not change the file on disk.
	data, _ := te.app.fs.ReadFile(te.path("icm/01-problem/CONTEXT.md"))
	assert.Contains(t, string(data), "Goal here.")
	resList, _ := json.Marshal(resps[2]["result"])
	assert.Contains(t, string(resList), "icm://handoffs/open")
	assert.Contains(t, string(resList), "icm://conflicts/open")
	assert.Contains(t, string(resList), "icm://stage/01-problem")
	resRead, _ := json.Marshal(resps[3]["result"])
	assert.Contains(t, string(resRead), "Goal here.")
	text, _ = mcpToolText(t, resps[4])
	assert.Contains(t, text, `"handoffs"`)
	text, _ = mcpToolText(t, resps[5])
	assert.Contains(t, text, `"project_memory"`)

	// Classic names still work through the alias path.
	resps = mcpCallLines(t, te,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"remember_lesson","arguments":{"text":"Classic save works"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"recall_lessons","arguments":{"query":"Classic"}}}`,
	)
	text, isErr = mcpToolText(t, resps[0])
	require.False(t, isErr, text)
	text, _ = mcpToolText(t, resps[1])
	assert.Contains(t, text, "Classic save works")
	// Unknown tool is an error, not a panic.
	resps = mcpCallLines(t, te, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`)
	assert.Contains(t, resps[0], "error")
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return data
}

func uiRequest(t *testing.T, handler http.Handler, method, path, host, origin, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req := httptest.NewRequest(method, "http://127.0.0.1"+path, &buf)
	if host != "" {
		req.Host = host
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("X-ICM-Token", token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestUIHTTPAPIEndToEnd(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir("icm/01-problem")
	te.write("icm/01-problem/CONTEXT.md", "# Problem\n")
	te.mkdir("icm/02-planning")
	te.write("icm/02-planning/CONTEXT.md", "# Planning\n")
	te.write("main.go", "package main\n\nfunc main() {}\n")
	srv := &uiServer{a: te.app, root: te.root, token: "test-token-123"}

	// Page serves the app with the token injected and a strict CSP.
	rec := uiRequest(t, srv, "GET", "/", "127.0.0.1:8765", "", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `content="test-token-123"`)
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "frame-ancestors")
	assert.Equal(t, http.StatusOK, uiRequest(t, srv, "GET", "/assets/app.js", "127.0.0.1:8765", "", "", nil).Code)
	assert.Equal(t, http.StatusOK, uiRequest(t, srv, "GET", "/assets/app.css", "127.0.0.1:8765", "", "", nil).Code)

	// Host and origin protection.
	assert.Equal(t, http.StatusForbidden, uiRequest(t, srv, "GET", "/api/v1/status", "evil.example", "", "", nil).Code)
	assert.Equal(t, http.StatusOK, uiRequest(t, srv, "GET", "/api/v1/status", "icm.localhost:8765", "", "", nil).Code)
	assert.Equal(t, http.StatusUnauthorized, uiRequest(t, srv, "POST", "/api/v1/memory", "127.0.0.1:8765", "", "", map[string]any{"text": "x"}).Code)
	assert.Equal(t, http.StatusForbidden, uiRequest(t, srv, "POST", "/api/v1/memory", "127.0.0.1:8765", "https://evil.example", "test-token-123", map[string]any{"text": "x"}).Code)

	// Status read.
	rec = uiRequest(t, srv, "GET", "/api/v1/status", "127.0.0.1:8765", "", "", nil)
	var status map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &status))
	assert.Equal(t, float64(0), status["project_memory"])
	assert.Equal(t, true, status["read_only"] == false)

	// Create project and global memory through the API.
	rec = uiRequest(t, srv, "POST", "/api/v1/memory", "", "", "test-token-123", map[string]any{"text": "Use SQLite for storage", "kind": "decision", "topic": "storage"})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created struct {
		Record memRecord `json:"record"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	id := created.Record.ID
	require.NotEmpty(t, id)
	rec = uiRequest(t, srv, "POST", "/api/v1/memory", "", "", "test-token-123", map[string]any{"text": "Do not use SQLite for storage", "kind": "decision", "topic": "storage"})
	require.Equal(t, http.StatusCreated, rec.Code)
	var created2 struct {
		Record memRecord `json:"record"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created2))
	rec = uiRequest(t, srv, "POST", "/api/v1/memory", "", "", "test-token-123", map[string]any{"text": "Prefer tabs over spaces", "kind": "preference", "scope": "global"})
	require.Equal(t, http.StatusCreated, rec.Code)

	// List with filters.
	rec = uiRequest(t, srv, "GET", "/api/v1/memory?scope=all", "", "", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Prefer tabs over spaces")
	rec = uiRequest(t, srv, "GET", "/api/v1/memory?scope=project&kind=decision&query=SQLite", "", "", "", nil)
	assert.Contains(t, rec.Body.String(), id)
	rec = uiRequest(t, srv, "GET", "/api/v1/memory/"+id, "", "", "", nil)
	assert.Contains(t, rec.Body.String(), "Use SQLite for storage")
	assert.Equal(t, http.StatusNotFound, uiRequest(t, srv, "GET", "/api/v1/memory/zzz999", "", "", "", nil).Code)
	assert.Equal(t, http.StatusBadRequest, uiRequest(t, srv, "GET", "/api/v1/memory/bad%20id", "", "", "", nil).Code)

	// Edit, pin, history actions.
	rec = uiRequest(t, srv, "POST", "/api/v1/memory/"+id+"/edit", "", "", "test-token-123", map[string]any{"text": "Use SQLite for project storage"})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "Use SQLite for project storage")
	rec = uiRequest(t, srv, "POST", "/api/v1/memory/"+id+"/pin", "", "", "test-token-123", map[string]any{"pin": true})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"pinned":true`)
	rec = uiRequest(t, srv, "GET", "/api/v1/memory/"+id, "", "", "", nil)
	assert.Contains(t, rec.Body.String(), `"action":"edit"`)

	// Conflicts: list, check, review.
	rec = uiRequest(t, srv, "GET", "/api/v1/conflicts", "", "", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "opposite advice")
	rec = uiRequest(t, srv, "POST", "/api/v1/conflicts/check", "", "", "test-token-123", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	rec = uiRequest(t, srv, "POST", "/api/v1/conflicts/review", "", "", "test-token-123", map[string]any{"keep": created2.Record.ID, "other": id, "action": "keep"})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = uiRequest(t, srv, "GET", "/api/v1/memory/"+created2.Record.ID, "", "", "", nil)
	assert.Contains(t, rec.Body.String(), "resolved:keep")

	// Handoffs cycle.
	rec = uiRequest(t, srv, "POST", "/api/v1/handoffs", "", "", "test-token-123", map[string]any{"goal": "Ship the workspace UI"})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var h handoff
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &h))
	require.NotEmpty(t, h.ID)
	rec = uiRequest(t, srv, "POST", "/api/v1/handoffs/"+h.ID+"/claim", "", "", "test-token-123", map[string]any{"owner": "claude"})
	require.Equal(t, http.StatusOK, rec.Code)
	rec = uiRequest(t, srv, "POST", "/api/v1/handoffs/"+h.ID+"/update", "", "", "test-token-123", map[string]any{"section": "done", "text": "API ready"})
	require.Equal(t, http.StatusOK, rec.Code)
	rec = uiRequest(t, srv, "GET", "/api/v1/handoffs/"+h.ID, "", "", "", nil)
	assert.Contains(t, rec.Body.String(), "API ready")
	assert.Contains(t, rec.Body.String(), "Continue handoff")
	rec = uiRequest(t, srv, "POST", "/api/v1/handoffs/"+h.ID+"/close", "", "", "test-token-123", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	rec = uiRequest(t, srv, "GET", "/api/v1/handoffs?status=open", "", "", "", nil)
	assert.NotContains(t, rec.Body.String(), h.ID)

	// Stages read and write.
	rec = uiRequest(t, srv, "GET", "/api/v1/stages", "", "", "", nil)
	assert.Contains(t, rec.Body.String(), "01-problem")
	rec = uiRequest(t, srv, "PUT", "/api/v1/stages/01-problem", "", "", "test-token-123", map[string]any{"text": "# Problem\n\nNew text\n"})
	require.Equal(t, http.StatusOK, rec.Code)
	data, _ := te.app.fs.ReadFile(te.path("icm/01-problem/CONTEXT.md"))
	assert.Contains(t, string(data), "New text")

	// Knowledge and skills.
	rec = uiRequest(t, srv, "GET", "/api/v1/knowledge", "", "", "", nil)
	assert.Contains(t, rec.Body.String(), "storage")
	rec = uiRequest(t, srv, "GET", "/api/v1/skills", "", "", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)

	// Graph: build, query, explain.
	rec = uiRequest(t, srv, "POST", "/api/v1/graph/update", "", "", "test-token-123", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = uiRequest(t, srv, "GET", "/api/v1/graph", "", "", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "nodes")
	rec = uiRequest(t, srv, "POST", "/api/v1/graph/query", "", "", "test-token-123", map[string]any{"query": "main"})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "output")
	rec = uiRequest(t, srv, "POST", "/api/v1/graph/explain", "", "", "test-token-123", map[string]any{"symbol": "main"})
	assert.Equal(t, http.StatusOK, rec.Code)

	// Doctor returns JSON.
	rec = uiRequest(t, srv, "GET", "/api/v1/doctor", "", "", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "{")

	// Read-only server blocks all writes even with the token.
	ro := &uiServer{a: te.app, root: te.root, token: "test-token-123", readOnly: true}
	rec = uiRequest(t, ro, "POST", "/api/v1/memory", "", "", "test-token-123", map[string]any{"text": "blocked"})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	// Unknown endpoint and method are clean errors.
	assert.Equal(t, http.StatusNotFound, uiRequest(t, srv, "GET", "/api/v1/nope", "", "", "", nil).Code)
	assert.Equal(t, http.StatusMethodNotAllowed, uiRequest(t, srv, "GET", "/api/v1/memory/"+h.ID+"/x", "", "", "", nil).Code)
}

func TestUICmdFlags(t *testing.T) {
	te := newTestEnv(t)
	te.clearOutput()
	assert.Equal(t, 0, te.run("ui", "--help"))
	assert.Contains(t, te.stdout.String(), "icm ui")
	assert.Equal(t, 2, te.run("ui", "--port", "99999"))
	assert.Equal(t, 2, te.run("ui", "--bogus"))
	// UI host checks cover macOS local domain and loopback only.
	assert.True(t, uiHostAllowed("127.0.0.1:8765"))
	assert.True(t, uiHostAllowed("localhost:8765"))
	assert.True(t, uiHostAllowed("icm.localhost:8765"))
	assert.False(t, uiHostAllowed("example.com"))
	assert.False(t, uiHostAllowed("127.0.0.1.evil.com"))
	assert.True(t, uiOriginAllowed(""))
	assert.True(t, uiOriginAllowed("vscode-webview://abc"))
	assert.True(t, uiOriginAllowed("http://127.0.0.1:8765"))
	assert.False(t, uiOriginAllowed("https://evil.example"))
}
