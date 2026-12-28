package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Extra MCP tools built on the Markdown store, handoffs, stages, and graph.
// All local stdio, no network calls. The three classic tool names stay.

func schema(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func sprop(kind, desc string) map[string]any {
	return map[string]any{"type": kind, "description": desc}
}

const scopeDesc = "Scope: project (repo files), global (user library), or all for reads. Default project."

func mcpExtTools() []mcpTool {
	linkItem := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"kind": sprop("string", "related, supersedes, derived_from, conflicts_with, depends_on, or supports"),
			"to":   sprop("string", "Target record id"),
			"note": sprop("string", "Optional short note"),
		},
		"required": []string{"kind", "to"},
	}
	return []mcpTool{
		{Name: "memory_search", Description: "Search project and global memory. Local ranking, no model.", InputSchema: schema(map[string]any{
			"query": sprop("string", "Task or topic words"), "scope": sprop("string", scopeDesc), "kind": sprop("string", "lesson, decision, fact, preference, failed, question, handoff"),
			"topic": sprop("string", "Topic filter"), "status": sprop("string", "active (default), archived, all, pinned"), "limit": sprop("integer", "Maximum results (default 10)"),
		}, "query")},
		{Name: "memory_save", Description: "Save one memory line to Markdown. Kinds: lesson, decision, fact, preference, failed (what did not work and why), question, handoff. Use scope global for lasting user preferences.", InputSchema: schema(map[string]any{
			"text": sprop("string", "One-line memory text"), "kind": sprop("string", "Kind, default lesson"), "scope": sprop("string", "project (default) or global"),
			"stage": sprop("string", "Optional ICM stage for project memory"), "topic": sprop("string", "Optional topic"), "pin": sprop("boolean", "Keep this record during trimming"),
			"source": sprop("string", "Optional source, for example commit:<sha>, pr:<n>, file:<path>"), "links": map[string]any{"type": "array", "items": linkItem, "description": "Optional links from the new record"},
		}, "text")},
		{Name: "memory_get", Description: "Get records by id, with links and history.", InputSchema: schema(map[string]any{
			"id": sprop("string", "Record id"), "ids": map[string]any{"type": "array", "items": sprop("string", "Record id")},
		})},
		{Name: "memory_list", Description: "List memory records with filters.", InputSchema: schema(map[string]any{
			"scope": sprop("string", scopeDesc), "kind": sprop("string", "Kind filter"), "topic": sprop("string", "Topic filter"), "status": sprop("string", "active, archived, all, pinned"), "limit": sprop("integer", "Maximum results (default 50)"),
		})},
		{Name: "memory_edit", Description: "Replace the text of a memory record. The old text stays in HISTORY.md.", InputSchema: schema(map[string]any{"id": sprop("string", "Record id"), "text": sprop("string", "New text")}, "id", "text")},
		{Name: "memory_pin", Description: "Pin or unpin a record so trimming keeps it.", InputSchema: schema(map[string]any{"id": sprop("string", "Record id"), "pin": sprop("boolean", "true to pin, false to unpin")}, "id")},
		{Name: "memory_link", Description: "Link two records. Kinds: related, supersedes, derived_from, conflicts_with, depends_on, supports.", InputSchema: schema(map[string]any{
			"from": sprop("string", "Source record id"), "kind": sprop("string", "Link kind"), "to": sprop("string", "Target record id"), "note": sprop("string", "Optional note"),
		}, "from", "kind", "to")},
		{Name: "memory_unlink", Description: "Remove a link between two records.", InputSchema: schema(map[string]any{"from": sprop("string", "Source id"), "kind": sprop("string", "Link kind"), "to": sprop("string", "Target id")}, "from", "kind", "to")},
		{Name: "memory_history", Description: "Show the change log for a record.", InputSchema: schema(map[string]any{"id": sprop("string", "Record id")}, "id")},
		{Name: "memory_restore", Description: "Restore an archived record (omit version or 0), or restore the text of the n-th recorded version (version 1 or higher).", InputSchema: schema(map[string]any{"id": sprop("string", "Record id"), "version": sprop("integer", "0 restores from archive; 1+ restores that text version")}, "id")},
		{Name: "memory_restore_record", Description: "Restore an archived record back to active memory.", InputSchema: schema(map[string]any{"id": sprop("string", "Archived record id")}, "id")},
		{Name: "memory_forget", Description: "Archive a record. It stays in ARCHIVE.md and HISTORY.md, and nothing is deleted for good.", InputSchema: schema(map[string]any{"id": sprop("string", "Record id")}, "id")},
		{Name: "memory_merge", Description: "Merge another record into a kept record and archive the other.", InputSchema: schema(map[string]any{"keep": sprop("string", "Record to keep"), "other": sprop("string", "Record to merge and archive"), "text": sprop("string", "Optional combined text")}, "keep", "other")},
		{Name: "memory_review", Description: "Resolve a flagged conflict between two records. action: keep, keep_other, merge, or dismiss.", InputSchema: schema(map[string]any{"keep": sprop("string", "First record id"), "other": sprop("string", "Second record id"), "action": sprop("string", "keep, keep_other, merge, or dismiss"), "text": sprop("string", "Optional merged text for merge")}, "keep", "other", "action")},
		{Name: "memory_check_conflicts", Description: "Local rule-based scan for opposite advice, version mismatches, setting mismatches, duplicates, and failed-approach warnings. Adds conflicts_with links unless persist is false.", InputSchema: schema(map[string]any{"persist": sprop("boolean", "Default true; false is a dry run")})},
		{Name: "knowledge_topics", Description: "Group active memory by topic with record ids as citations.", InputSchema: schema(map[string]any{})},
		{Name: "handoff_list", Description: "List handoffs.", InputSchema: schema(map[string]any{"scope": sprop("string", scopeDesc), "status": sprop("string", "open, claimed, or closed")})},
		{Name: "handoff_get", Description: "Show one handoff as text, json, or a prompt ready to paste into the next agent.", InputSchema: schema(map[string]any{"id": sprop("string", "Handoff id"), "format": sprop("string", "text (default), json, prompt")}, "id")},
		{Name: "handoff_create", Description: "Open a handoff with a goal. Other agents claim it and update sections.", InputSchema: schema(map[string]any{"goal": sprop("string", "What the next agent must finish"), "title": sprop("string", "Optional short title"), "scope": sprop("string", "project (default) or global"), "owner": sprop("string", "Optional owner")}, "goal")},
		{Name: "handoff_claim", Description: "Claim a handoff before working on it.", InputSchema: schema(map[string]any{"id": sprop("string", "Handoff id"), "owner": sprop("string", "Owner name, default agent")}, "id")},
		{Name: "handoff_update", Description: "Append one item to a handoff section.", InputSchema: schema(map[string]any{"id": sprop("string", "Handoff id"), "section": sprop("string", "done, blockers, decisions, or verify"), "text": sprop("string", "One line to append")}, "id", "section", "text")},
		{Name: "handoff_close", Description: "Close a handoff after its checks pass.", InputSchema: schema(map[string]any{"id": sprop("string", "Handoff id")}, "id")},
		{Name: "handoff_reopen", Description: "Reopen a closed handoff.", InputSchema: schema(map[string]any{"id": sprop("string", "Handoff id")}, "id")},
		{Name: "stage_get", Description: "Read one stage CONTEXT.md, or all five when stage is empty.", InputSchema: schema(map[string]any{"stage": sprop("string", "01-problem, 02-planning, 03-implementation, 04-testing, or 05-reflection")})},
		{Name: "stage_update", Description: "Replace the content of one stage CONTEXT.md. Project memory only.", InputSchema: schema(map[string]any{"stage": sprop("string", "Stage name"), "text": sprop("string", "New file content"), "dry_run": sprop("boolean", "When true, return the diff plan without writing")}, "stage", "text")},
		{Name: "graph_update", Description: "Rebuild graph.json, GRAPH_REPORT.md, and graph.html.", InputSchema: schema(map[string]any{})},
		{Name: "graph_explain", Description: "Explain one symbol in the built-in graph.", InputSchema: schema(map[string]any{"symbol": sprop("string", "Symbol name")}, "symbol")},
		{Name: "graph_path", Description: "Shortest path between two graph nodes.", InputSchema: schema(map[string]any{"from": sprop("string", "Start node"), "to": sprop("string", "End node")}, "from", "to")},
		{Name: "graph_affected", Description: "Find nodes affected by a symbol.", InputSchema: schema(map[string]any{"symbol": sprop("string", "Symbol name"), "depth": sprop("integer", "Depth, default 1")}, "symbol")},
		{Name: "session_brief", Description: "Session start brief: harness, rule file, active handoffs, open conflicts, and saved lessons.", InputSchema: schema(map[string]any{"query": sprop("string", "Optional topic for ranked lessons")})},
		{Name: "status", Description: "Show project, memory counts by scope, handoffs, and graph state.", InputSchema: schema(map[string]any{})},
		{Name: "doctor_summary", Description: "Run local health checks and return the JSON report.", InputSchema: schema(map[string]any{})},
	}
}

func mcpJSONResult(v any, isErr bool) map[string]any {
	data, err := json.Marshal(v)
	if err != nil {
		return mcpTextResult("error: cannot encode result", true)
	}
	return mcpTextResult(string(data), isErr)
}

func (a *app) mcpErr(err error) (any, *mcpError) {
	return mcpTextResult("error: "+err.Error(), true), nil
}

func runMCPCapture(a *app, fn func(sub *app) int) (string, int) {
	sub := *a
	var out, errOut bytes.Buffer
	sub.stdout = &out
	sub.stderr = &errOut
	code := fn(&sub)
	text := strings.TrimSpace(out.String())
	if code != 0 && text == "" {
		text = strings.TrimSpace(errOut.String())
	}
	return text, code
}

func (a *app) mcpExtCall(root, name string, raw json.RawMessage) (any, *mcpError) {
	if res, rpcErr, handled := a.mcpAICall(root, name, raw); handled {
		return res, rpcErr
	}
	decode := func(v any) bool {
		if len(raw) == 0 || string(raw) == "null" {
			return true
		}
		return json.Unmarshal(raw, v) == nil
	}
	switch name {
	case "memory_search":
		var args struct {
			Query  string `json:"query"`
			Scope  string `json:"scope"`
			Kind   string `json:"kind"`
			Topic  string `json:"topic"`
			Status string `json:"status"`
			Limit  int    `json:"limit"`
		}
		if !decode(&args) || strings.TrimSpace(args.Query) == "" {
			return mcpTextResult("error: query is required", true), nil
		}
		if args.Limit <= 0 {
			args.Limit = 10
		}
		recs := a.listMemory(root, args.Scope, args.Query, args.Kind, args.Topic, args.Status)
		if len(recs) > args.Limit {
			recs = recs[:args.Limit]
		}
		if recs == nil {
			recs = []memRecord{}
		}
		a.recordCommand(root, "mcp_memory_search")
		a.recordRecallMetric(root, len(recs), 0, true)
		return mcpJSONResult(map[string]any{"count": len(recs), "records": recs}, false), nil
	case "memory_save":
		var args struct {
			Text   string     `json:"text"`
			Kind   string     `json:"kind"`
			Scope  string     `json:"scope"`
			Stage  string     `json:"stage"`
			Topic  string     `json:"topic"`
			Pin    bool       `json:"pin"`
			Source string     `json:"source"`
			Links  []linkSpec `json:"links"`
		}
		if !decode(&args) || strings.TrimSpace(args.Text) == "" {
			return mcpTextResult("error: text is required", true), nil
		}
		rec, created, err := a.saveMemory(root, saveMemoryOpts{Text: args.Text, Kind: args.Kind, Scope: args.Scope, Stage: args.Stage, Topic: args.Topic, Pin: args.Pin, Source: args.Source, Links: args.Links})
		if err != nil {
			return a.mcpErr(err)
		}
		if rec.Scope == scopeProject {
			a.refreshGraph(root)
		}
		a.recordCommand(root, "mcp_memory_save")
		a.recordRememberMetric(root, "mcp")
		a.recordMCPAudit(root, args.Text, args.Stage)
		return mcpJSONResult(map[string]any{"saved": true, "created": created, "record": rec}, false), nil
	case "memory_get":
		var args struct {
			ID  string   `json:"id"`
			IDs []string `json:"ids"`
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		ids := args.IDs
		if args.ID != "" {
			ids = append(ids, args.ID)
		}
		if len(ids) == 0 {
			return mcpTextResult("error: id or ids is required", true), nil
		}
		links, _ := a.readLinks(root)
		var out []map[string]any
		for _, id := range ids {
			rec, err := a.findMemory(root, id)
			if err != nil {
				return a.mcpErr(err)
			}
			out = append(out, map[string]any{"record": rec, "links": linksFor(links, rec.ID), "history": a.memoryHistory(root, rec.ID)})
		}
		return mcpJSONResult(map[string]any{"count": len(out), "items": out}, false), nil
	case "memory_list":
		var args struct {
			Scope  string `json:"scope"`
			Kind   string `json:"kind"`
			Topic  string `json:"topic"`
			Status string `json:"status"`
			Limit  int    `json:"limit"`
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		if args.Limit <= 0 {
			args.Limit = 50
		}
		recs := a.listMemory(root, args.Scope, "", args.Kind, args.Topic, args.Status)
		if len(recs) > args.Limit {
			recs = recs[:args.Limit]
		}
		if recs == nil {
			recs = []memRecord{}
		}
		return mcpJSONResult(map[string]any{"count": len(recs), "records": recs}, false), nil
	case "memory_edit":
		var args struct{ ID, Text string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		rec, err := a.editMemory(root, args.ID, args.Text)
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(rec, false), nil
	case "memory_pin":
		var args struct {
			ID  string `json:"id"`
			Pin *bool  `json:"pin"`
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		pin := true
		if args.Pin != nil {
			pin = *args.Pin
		}
		rec, err := a.pinMemory(root, args.ID, pin)
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(rec, false), nil
	case "memory_link":
		var args struct {
			From, Kind, To, Note string
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		if err := a.linkMemory(root, args.From, args.Kind, args.To, args.Note); err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"linked": true, "from": args.From, "kind": args.Kind, "to": args.To}, false), nil
	case "memory_unlink":
		var args struct{ From, Kind, To string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		if err := a.unlinkMemory(root, args.From, args.Kind, args.To); err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"unlinked": true}, false), nil
	case "memory_history":
		var args struct{ ID string }
		if !decode(&args) || strings.TrimSpace(args.ID) == "" {
			return mcpTextResult("error: id is required", true), nil
		}
		hist := a.memoryHistory(root, args.ID)
		if hist == nil {
			hist = []historyEntry{}
		}
		return mcpJSONResult(map[string]any{"id": args.ID, "history": hist}, false), nil
	case "memory_restore":
		var args struct {
			ID      string `json:"id"`
			Version int    `json:"version"`
		}
		if !decode(&args) || strings.TrimSpace(args.ID) == "" {
			return mcpTextResult("error: id is required", true), nil
		}
		if args.Version <= 0 {
			if err := a.restoreMemory(root, args.ID); err != nil {
				return a.mcpErr(err)
			}
			return mcpJSONResult(map[string]any{"restored": true, "id": args.ID, "from": "archive"}, false), nil
		}
		rec, err := a.restoreVersion(root, args.ID, args.Version)
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"restored": true, "id": args.ID, "version": args.Version, "record": rec}, false), nil
	case "memory_restore_record":
		var args struct{ ID string }
		if !decode(&args) || strings.TrimSpace(args.ID) == "" {
			return mcpTextResult("error: id is required", true), nil
		}
		if err := a.restoreMemory(root, args.ID); err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"restored": true, "id": args.ID}, false), nil
	case "memory_forget":
		var args struct{ ID string }
		if !decode(&args) || strings.TrimSpace(args.ID) == "" {
			return mcpTextResult("error: id is required", true), nil
		}
		if err := a.archiveMemory(root, args.ID); err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"archived": true, "id": args.ID}, false), nil
	case "memory_merge":
		var args struct {
			Keep, Other, Text string
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		rec, err := a.mergeMemory(root, args.Keep, args.Other, args.Text)
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"kept": rec.ID, "archived": args.Other, "record": rec}, false), nil
	case "memory_review":
		var args struct {
			Keep, Other, Action, Text string
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		if err := a.reviewConflict(root, args.Keep, args.Other, args.Action, args.Text); err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"reviewed": true, "keep": args.Keep, "other": args.Other, "action": args.Action}, false), nil
	case "memory_check_conflicts":
		var args struct {
			Persist *bool `json:"persist"`
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		persist := true
		if args.Persist != nil {
			persist = *args.Persist
		}
		findings, err := a.checkConflicts(root, persist)
		if err != nil {
			return a.mcpErr(err)
		}
		if findings == nil {
			findings = []conflictFinding{}
		}
		return mcpJSONResult(map[string]any{"count": len(findings), "findings": findings}, false), nil
	case "knowledge_topics":
		return mcpJSONResult(a.knowledgeTopics(root), false), nil
	case "handoff_list":
		var args struct{ Scope, Status string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		list := a.listHandoffs(root, args.Scope, args.Status)
		if list == nil {
			list = []handoff{}
		}
		return mcpJSONResult(map[string]any{"count": len(list), "handoffs": list}, false), nil
	case "handoff_get":
		var args struct{ ID, Format string }
		if !decode(&args) || strings.TrimSpace(args.ID) == "" {
			return mcpTextResult("error: id is required", true), nil
		}
		h, err := a.findHandoff(root, args.ID)
		if err != nil {
			return a.mcpErr(err)
		}
		switch strings.ToLower(args.Format) {
		case "json":
			return mcpJSONResult(h, false), nil
		case "prompt":
			return mcpTextResult(handoffPrompt(h), false), nil
		}
		return mcpTextResult(formatHandoff(h), false), nil
	case "handoff_create":
		var args struct{ Goal, Title, Scope, Owner string }
		if !decode(&args) || strings.TrimSpace(args.Goal) == "" {
			return mcpTextResult("error: goal is required", true), nil
		}
		h, err := a.createHandoff(root, args.Scope, args.Title, args.Goal, args.Owner)
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(h, false), nil
	case "handoff_claim":
		var args struct{ ID, Owner string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		h, err := a.setHandoffState(root, args.ID, "claimed", args.Owner)
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(h, false), nil
	case "handoff_update":
		var args struct{ ID, Section, Text string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		h, err := a.updateHandoff(root, args.ID, args.Section, args.Text)
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(h, false), nil
	case "handoff_close", "handoff_reopen":
		var args struct{ ID string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		status := "closed"
		if name == "handoff_reopen" {
			status = "open"
		}
		h, err := a.setHandoffState(root, args.ID, status, "")
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(h, false), nil
	case "stage_get":
		var args struct{ Stage string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		return a.mcpStageGet(root, args.Stage), nil
	case "stage_update":
		var args struct {
			Stage  string `json:"stage"`
			Text   string `json:"text"`
			DryRun bool   `json:"dry_run"`
		}
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
		return a.mcpStageUpdate(root, args.Stage, args.Text, args.DryRun)
	case "graph_update":
		_, _, err := a.runGraphUpdate(root, root, graphOptions{})
		if err != nil {
			return a.mcpErr(err)
		}
		return mcpJSONResult(map[string]any{"updated": true}, false), nil
	case "graph_explain", "graph_path", "graph_affected":
		return a.mcpGraphExtra(root, name, raw)
	case "session_brief":
		return a.mcpSessionBrief(root, raw)
	case "status":
		return a.mcpStatus(root), nil
	case "doctor_summary":
		text, _ := runMCPCapture(a, func(sub *app) int { return sub.cmdDoctor(root, "--json") })
		if text == "" || !json.Valid([]byte(text)) {
			return mcpTextResult("error: doctor did not return JSON: "+text, true), nil
		}
		return mcpTextResult(text, false), nil
	}
	return nil, &mcpError{Code: -32602, Message: "unknown tool: " + name}
}

func (a *app) mcpStageGet(root, stage string) any {
	type stageDoc struct {
		Stage   string `json:"stage"`
		Path    string `json:"path"`
		Content string `json:"content,omitempty"`
		Missing bool   `json:"missing,omitempty"`
	}
	var out []stageDoc
	for _, f := range icmFolders {
		if stage != "" && f.name != stage {
			continue
		}
		rel := filepath.Join("icm", f.name, "CONTEXT.md")
		data, err := a.fs.ReadFile(filepath.Join(root, rel))
		if err != nil {
			out = append(out, stageDoc{Stage: f.name, Path: rel, Missing: true})
			continue
		}
		out = append(out, stageDoc{Stage: f.name, Path: rel, Content: string(data)})
	}
	if stage != "" && len(out) == 0 {
		return mcpTextResult("error: unknown stage "+stage, true)
	}
	return mcpJSONResult(map[string]any{"stages": out}, false)
}

func (a *app) mcpStageUpdate(root, stage, text string, dryRun bool) (any, *mcpError) {
	valid := false
	for _, f := range icmFolders {
		if f.name == stage {
			valid = true
		}
	}
	if !valid {
		return mcpTextResult("error: unknown stage "+stage, true), nil
	}
	p := filepath.Join(root, "icm", stage, "CONTEXT.md")
	old := ""
	if data, err := a.fs.ReadFile(p); err == nil {
		old = string(data)
	}
	if dryRun {
		return mcpJSONResult(map[string]any{"dry_run": true, "stage": stage, "path": p, "before": len(old), "after": len(text), "changed": old != text}, false), nil
	}
	if old == text {
		return mcpJSONResult(map[string]any{"updated": false, "stage": stage, "reason": "content unchanged"}, false), nil
	}
	if err := a.writeFileAtomic(p, []byte(text), 0o644); err != nil {
		return a.mcpErr(err)
	}
	return mcpJSONResult(map[string]any{"updated": true, "stage": stage, "path": p}, false), nil
}

func (a *app) mcpGraphExtra(root, name string, raw json.RawMessage) (any, *mcpError) {
	switch name {
	case "graph_explain":
		var args struct{ Symbol string }
		if json.Unmarshal(raw, &args) != nil || strings.TrimSpace(args.Symbol) == "" {
			return mcpTextResult("error: symbol is required", true), nil
		}
		text, code := runMCPCapture(a, func(sub *app) int { return sub.cmdGraphExplain(root, []string{args.Symbol}) })
		return mcpTextResult(text, code != 0), nil
	case "graph_path":
		var args struct{ From, To string }
		if json.Unmarshal(raw, &args) != nil || args.From == "" || args.To == "" {
			return mcpTextResult("error: from and to are required", true), nil
		}
		text, code := runMCPCapture(a, func(sub *app) int { return sub.cmdGraphPath(root, []string{args.From, args.To}) })
		return mcpTextResult(text, code != 0), nil
	default:
		var args struct {
			Symbol string `json:"symbol"`
			Depth  int    `json:"depth"`
		}
		if json.Unmarshal(raw, &args) != nil || strings.TrimSpace(args.Symbol) == "" {
			return mcpTextResult("error: symbol is required", true), nil
		}
		argv := []string{args.Symbol}
		if args.Depth > 0 {
			argv = append(argv, "--depth", fmt.Sprint(args.Depth))
		}
		text, code := runMCPCapture(a, func(sub *app) int { return sub.cmdGraphAffected(root, argv) })
		return mcpTextResult(text, code != 0), nil
	}
}

func (a *app) mcpSessionBrief(root string, raw json.RawMessage) (any, *mcpError) {
	var args struct{ Query string }
	if len(raw) > 0 && json.Unmarshal(raw, &args) != nil {
		return mcpTextResult("error: arguments must be a JSON object", true), nil
	}
	type brief struct {
		Harness   string            `json:"harness"`
		RuleFile  string            `json:"rule_file"`
		Lessons   []memRecord       `json:"lessons"`
		Handoffs  []handoff         `json:"handoffs"`
		Conflicts []conflictFinding `json:"conflicts"`
	}
	b := brief{Harness: a.detectHarnessRuntime(), RuleFile: ruleFileFor(a.detectHarnessRuntime())}
	if strings.TrimSpace(args.Query) != "" {
		b.Lessons = a.listMemory(root, scopeAll, args.Query, "", "", "")
	} else {
		b.Lessons = a.listMemory(root, scopeAll, "", "", "", "")
	}
	if len(b.Lessons) > 20 {
		b.Lessons = b.Lessons[:20]
	}
	b.Handoffs = a.listHandoffs(root, scopeAll, "")
	var active []handoff
	for _, h := range b.Handoffs {
		if h.Status != "closed" {
			active = append(active, h)
		}
	}
	b.Handoffs = active
	findings, _ := a.checkConflicts(root, false)
	for _, f := range findings {
		if f.Type == "conflict" && !f.Resolved {
			b.Conflicts = append(b.Conflicts, f)
		}
	}
	if b.Conflicts == nil {
		b.Conflicts = []conflictFinding{}
	}
	if b.Lessons == nil {
		b.Lessons = []memRecord{}
	}
	if b.Handoffs == nil {
		b.Handoffs = []handoff{}
	}
	return mcpJSONResult(b, false), nil
}

func (a *app) mcpStatus(root string) any {
	project := a.readScopeLessons(scopeProject, root, false)
	global := a.readScopeLessons(scopeGlobal, root, false)
	out := map[string]any{
		"root":           root,
		"version":        effectiveVersion(),
		"project_memory": len(project),
		"global_memory":  len(global),
		"handoffs":       len(a.listHandoffs(root, scopeAll, "")),
		"global_library": a.globalMemoryRoot(),
		"graph_built":    false,
	}
	if _, err := a.fs.Stat(graphJSONPath(root)); err == nil {
		out["graph_built"] = true
	}
	return mcpJSONResult(out, false)
}

// mcpReadText is a small helper for tests and diagnostics.
func (a *app) mcpReadText(p string) string {
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(data)
}
