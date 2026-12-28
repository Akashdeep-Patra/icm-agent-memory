package main

import (
	"encoding/json"
	"strings"
)

// MCP tools for opt-in AI summaries. ai_status never returns key values;
// session_save makes no provider call.

func mcpAITools() []mcpTool {
	return []mcpTool{
		{Name: "ai_status", Description: "AI summary mode, provider name, calls today, and pending proposals. Never returns key values.", InputSchema: schema(map[string]any{})},
		{Name: "session_save", Description: "Save an agent-written session summary and memory records without any provider call. Opens a session file and saves each memory with source session:<id>.", InputSchema: schema(map[string]any{
			"title":   sprop("string", "Short session title"),
			"summary": sprop("string", "One short paragraph"),
			"memories": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
				"text": sprop("string", "One-line memory text"), "kind": sprop("string", "decision, fact, preference, failed, question, or lesson"),
				"topic": sprop("string", "One topic word"), "scope": sprop("string", "project or global"), "evidence": sprop("string", "Optional short quote"),
			}, "required": []string{"text"}}},
			"open_questions": map[string]any{"type": "array", "items": sprop("string", "Question")},
		}, "summary")},
		{Name: "ai_summarize", Description: "Run the AI summary pipeline on a transcript path inside the workspace or an allowed agent session folder. Dry run builds the prompt without calling the provider.", InputSchema: schema(map[string]any{
			"transcript_path": sprop("string", "Path to a transcript file"), "dry_run": sprop("boolean", "When true, no provider call"), "keep_transcript": sprop("boolean", "Keep a scrubbed raw copy under ~/.icm/sessions/raw"),
			"client": sprop("string", "Client label, for example claude or codex"),
		}, "transcript_path")},
		{Name: "ai_proposals", Description: "List pending AI memory proposals waiting for approval (assist mode).", InputSchema: schema(map[string]any{"status": sprop("string", "pending (default), approved, rejected, or all")})},
		{Name: "ai_review_proposal", Description: "Approve or reject one pending AI proposal. Approve saves it through the normal Markdown store.", InputSchema: schema(map[string]any{"id": sprop("string", "Proposal id"), "action": sprop("string", "approve or reject")}, "id", "action")},
		{Name: "ai_undo", Description: "Archive every record saved by one AI batch.", InputSchema: schema(map[string]any{"batch": sprop("string", "Batch id, for example from ai_summarize")}, "batch")},
	}
}

func (a *app) mcpAICall(root, name string, raw json.RawMessage) (any, *mcpError, bool) {
	decode := func(v any) bool {
		if len(raw) == 0 || string(raw) == "null" {
			return true
		}
		return json.Unmarshal(raw, v) == nil
	}
	switch name {
	case "ai_status":
		return mcpJSONResult(a.aiStatusMap(root), false), nil, true
	case "session_save":
		var args struct {
			Title         string          `json:"title"`
			Summary       string          `json:"summary"`
			Memories      []aiMemoryDraft `json:"memories"`
			OpenQuestions []string        `json:"open_questions"`
		}
		if !decode(&args) || strings.TrimSpace(args.Summary) == "" {
			return mcpTextResult("error: summary is required", true), nil, true
		}
		if len(args.Memories) > aiMaxMemories {
			return mcpTextResult("error: too many memories (limit 12)", true), nil, true
		}
		res, err := a.sessionSaveDirect(root, args.Title, args.Summary, args.Memories, args.OpenQuestions)
		if err != nil {
			return mcpTextResult("error: "+err.Error(), true), nil, true
		}
		return mcpJSONResult(res, false), nil, true
	case "ai_summarize":
		var args struct {
			TranscriptPath string `json:"transcript_path"`
			DryRun         bool   `json:"dry_run"`
			KeepTranscript bool   `json:"keep_transcript"`
			Client         string `json:"client"`
		}
		if !decode(&args) || strings.TrimSpace(args.TranscriptPath) == "" {
			return mcpTextResult("error: transcript_path is required", true), nil, true
		}
		res, err := a.aiSummarize(root, aiSummarizeOpts{TranscriptPath: args.TranscriptPath, DryRun: args.DryRun, KeepTranscript: args.KeepTranscript, ClientLabel: args.Client})
		if err != nil {
			return mcpTextResult("error: "+err.Error(), true), nil, true
		}
		return mcpJSONResult(res, false), nil, true
	case "ai_proposals":
		var args struct{ Status string }
		if !decode(&args) {
			return mcpTextResult("error: arguments must be a JSON object", true), nil, true
		}
		filter := args.Status
		if filter == "" || filter == "pending" {
			filter = "pending"
		}
		var out []aiProposal
		for _, p := range a.readProposals(root) {
			if filter == "all" || p.Status == filter {
				out = append(out, p)
			}
		}
		if out == nil {
			out = []aiProposal{}
		}
		return mcpJSONResult(map[string]any{"count": len(out), "proposals": out}, false), nil, true
	case "ai_review_proposal":
		var args struct{ ID, Action string }
		if !decode(&args) || strings.TrimSpace(args.ID) == "" {
			return mcpTextResult("error: id and action are required", true), nil, true
		}
		switch strings.ToLower(args.Action) {
		case "approve", "approved":
			rec, err := a.approveProposal(root, args.ID)
			if err != nil {
				return mcpTextResult("error: "+err.Error(), true), nil, true
			}
			return mcpJSONResult(map[string]any{"approved": true, "proposal": args.ID, "record": rec}, false), nil, true
		case "reject", "rejected":
			if err := a.rejectProposal(root, args.ID); err != nil {
				return mcpTextResult("error: "+err.Error(), true), nil, true
			}
			return mcpJSONResult(map[string]any{"rejected": true, "proposal": args.ID}, false), nil, true
		}
		return mcpTextResult("error: action must be approve or reject", true), nil, true
	case "ai_undo":
		var args struct{ Batch string }
		if !decode(&args) || strings.TrimSpace(args.Batch) == "" {
			return mcpTextResult("error: batch is required", true), nil, true
		}
		n, err := a.undoAIBatch(root, args.Batch)
		if err != nil {
			return mcpTextResult("error: "+err.Error(), true), nil, true
		}
		return mcpJSONResult(map[string]any{"batch": args.Batch, "archived": n}, false), nil, true
	}
	return nil, nil, false
}

// sessionSaveDirect saves an agent-written summary without any provider call.
func (a *app) sessionSaveDirect(root, title, summary string, memories []aiMemoryDraft, openQuestions []string) (aiSummarizeResult, error) {
	if strings.TrimSpace(summary) == "" {
		return aiSummarizeResult{}, errText("summary is required")
	}
	now := a.now()
	cfg := a.effectiveAIConfig(root)
	answer := aiSummaryAnswer{Title: sanitizeLessonField(title), Summary: strings.TrimSpace(scrubAISecrets(summary)), OpenQuestions: openQuestions}
	seen := map[string]bool{}
	skippedInCall := 0
	for _, m := range memories {
		text := sanitizeLessonField(scrubAISecrets(m.Text))
		if text == "" {
			return aiSummarizeResult{}, errText("memory text is required")
		}
		if len([]rune(text)) > aiMaxMemoryText {
			return aiSummarizeResult{}, errText("memory text is longer than 240 characters")
		}
		kind := strings.ToLower(strings.TrimSpace(m.Kind))
		if kind == "" {
			kind = "lesson"
		}
		if !memKinds[kind] || kind == "handoff" {
			return aiSummarizeResult{}, errText("unknown memory kind: " + kind)
		}
		scope := normalizeScope(m.Scope)
		if scope == "" || scope == scopeAll {
			return aiSummarizeResult{}, errText("scope must be project or global")
		}
		if seen[text] {
			skippedInCall++
			continue
		}
		seen[text] = true
		answer.Memories = append(answer.Memories, aiMemoryDraft{Text: text, Kind: kind, Topic: sanitizeLessonField(m.Topic), Scope: scope, Evidence: sanitizeLessonField(m.Evidence)})
	}
	sessionID := "s" + memHash(now.Format("2006-01-02T15:04:05") + "|" + summary)[:8]
	batchID := "b" + memHash(sessionID)[:6]
	res := aiSummarizeResult{Mode: cfg.Mode, SessionID: sessionID, BatchID: batchID, Title: answer.Title, Summary: answer.Summary, OpenQuestions: answer.OpenQuestions, CallsToday: a.aiCallsToday(root), DailyLimit: cfg.DailyLimit, SkippedDup: skippedInCall}
	var records []aiBatchRecord
	existing := map[string]bool{}
	for _, r := range a.listMemory(root, scopeAll, "", "", "", "") {
		existing[strings.ToLower(strings.TrimSpace(r.Text))] = true
	}
	for _, m := range answer.Memories {
		if existing[strings.ToLower(strings.TrimSpace(m.Text))] {
			res.SkippedDup++
			continue
		}
		existing[strings.ToLower(strings.TrimSpace(m.Text))] = true
		rec, _, err := a.saveMemory(root, saveMemoryOpts{Text: m.Text, Kind: m.Kind, Topic: m.Topic, Scope: m.Scope, Source: "session:" + sessionID})
		if err != nil {
			return res, err
		}
		res.Saved = append(res.Saved, rec)
		records = append(records, aiBatchRecord{ID: rec.ID, Scope: rec.Scope})
	}
	if len(records) > 0 {
		batches := a.readBatches(root)
		batches[batchID] = aiBatch{ID: batchID, SessionID: sessionID, Created: now.Format("2006-01-02 15:04:05"), Records: records}
		if err := a.writeBatches(root, batches); err != nil {
			return res, err
		}
	}
	file, err := a.writeAISession(root, sessionID, batchID, "mcp", cfg, answer, res.Saved, nil, summary)
	if err != nil {
		return res, err
	}
	res.SessionFile = file
	return res, nil
}
