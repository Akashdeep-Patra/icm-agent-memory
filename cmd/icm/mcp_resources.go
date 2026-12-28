package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MCP resources expose read-only views of project files: open handoffs, the
// five stage files, and open conflicts. Clients that support resources can
// read these without a tool call.

type mcpResource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType"`
}

func (a *app) mcpResources(root string) []mcpResource {
	res := []mcpResource{
		{URI: "icm://handoffs/open", Name: "Open handoffs", Description: "Markdown handoffs that are open or claimed", MimeType: "application/json"},
		{URI: "icm://conflicts/open", Name: "Open conflicts", Description: "Conflicts not yet resolved", MimeType: "application/json"},
		{URI: "icm://sessions/recent", Name: "Recent session summaries", Description: "Newest AI or agent session summaries", MimeType: "application/json"},
		{URI: "icm://ai/proposals", Name: "Pending AI proposals", Description: "AI memory proposals waiting for approval", MimeType: "application/json"},
	}
	for _, f := range icmFolders {
		res = append(res, mcpResource{URI: "icm://stage/" + f.name, Name: f.name + " CONTEXT.md", Description: "Stage context file", MimeType: "text/markdown"})
	}
	return res
}

func (a *app) mcpReadResource(root string, raw json.RawMessage) (any, *mcpError) {
	var params struct {
		URI string `json:"uri"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &params) != nil {
		return nil, &mcpError{Code: -32602, Message: "invalid params"}
	}
	uri := strings.TrimSpace(params.URI)
	text := ""
	switch {
	case uri == "icm://handoffs/open":
		list := a.listHandoffs(root, scopeAll, "")
		var open []handoff
		for _, h := range list {
			if h.Status != "closed" {
				open = append(open, h)
			}
		}
		if open == nil {
			open = []handoff{}
		}
		text = memJSON(open)
	case uri == "icm://conflicts/open":
		findings, err := a.checkConflicts(root, false)
		if err != nil {
			return mcpTextResult("error: "+err.Error(), true), nil
		}
		var open []conflictFinding
		for _, f := range findings {
			if f.Type == "conflict" && !f.Resolved {
				open = append(open, f)
			}
		}
		if open == nil {
			open = []conflictFinding{}
		}
		text = memJSON(open)
	case uri == "icm://sessions/recent":
		list := a.listAISessions(root, false)
		if len(list) > 20 {
			list = list[:20]
		}
		if list == nil {
			list = []aiSessionInfo{}
		}
		text = memJSON(list)
	case uri == "icm://ai/proposals":
		var pending []aiProposal
		for _, p := range a.readProposals(root) {
			if p.Status == "pending" {
				pending = append(pending, p)
			}
		}
		if pending == nil {
			pending = []aiProposal{}
		}
		text = memJSON(pending)
	case strings.HasPrefix(uri, "icm://stage/"):
		stage := strings.TrimPrefix(uri, "icm://stage/")
		valid := false
		for _, f := range icmFolders {
			if f.name == stage {
				valid = true
			}
		}
		if !valid {
			return nil, &mcpError{Code: -32602, Message: "unknown resource: " + uri}
		}
		data, err := a.fs.ReadFile(stageContextPath(root, stage))
		if err != nil {
			text = "(missing: " + stage + "/CONTEXT.md)"
		} else {
			text = string(data)
		}
	default:
		return nil, &mcpError{Code: -32602, Message: "unknown resource: " + uri}
	}
	return map[string]any{
		"contents": []map[string]any{{"uri": uri, "mimeType": "text/plain", "text": text}},
	}, nil
}

func stageContextPath(root, stage string) string {
	return fmt.Sprintf("%s/icm/%s/CONTEXT.md", root, stage)
}
