package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Workspace UI routes for AI summaries and session summaries. All writes
// already pass the shared token and Origin checks in ServeHTTP. Settings
// writes never accept keys or provider programs; those belong to the CLI.

func (s *uiServer) routeAI(w http.ResponseWriter, r *http.Request, parts []string, write bool) {
	a, root := s.a, s.root
	if len(parts) == 0 {
		if r.Method != http.MethodGet {
			uiError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		uiJSON(w, http.StatusOK, a.aiStatusMap(root))
		return
	}
	switch parts[0] {
	case "status":
		uiJSON(w, http.StatusOK, a.aiStatusMap(root))
	case "settings":
		if r.Method == http.MethodGet {
			cfg := a.effectiveAIConfig(root)
			uiJSON(w, http.StatusOK, map[string]any{
				"mode": cfg.Mode, "provider": cfg.Provider, "model": cfg.Model,
				"daily_limit": cfg.DailyLimit, "key_present": cfg.KeyPresent, "key_env": aiKeyEnv(cfg.Provider),
			})
			return
		}
		if !write {
			uiError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if s.readOnly {
			uiError(w, http.StatusForbidden, "read-only mode")
			return
		}
		var body struct {
			Mode       string `json:"mode"`
			Provider   string `json:"provider"`
			Model      string `json:"model"`
			DailyLimit int    `json:"daily_limit"`
		}
		if err := uiDecode(r, &body); err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		cfg := a.readUserAIConfig()
		mode := strings.ToLower(strings.TrimSpace(body.Mode))
		if mode == "" {
			mode = aiModeOff
		}
		if aiModeRank(mode) < 0 {
			uiError(w, http.StatusBadRequest, "mode must be off, assist, or auto")
			return
		}
		provider := strings.ToLower(strings.TrimSpace(body.Provider))
		if provider != "" && !aiProviders[provider] {
			uiError(w, http.StatusBadRequest, "unknown provider")
			return
		}
		if provider == "" {
			provider = cfg.Provider
		}
		if mode != aiModeOff && (provider == "" || provider == "command") {
			uiError(w, http.StatusBadRequest, "pick a provider in the UI; the command provider must be set with: icm ai setup --provider command --command <program>")
			return
		}
		if body.DailyLimit < 0 || body.DailyLimit > 10000 {
			uiError(w, http.StatusBadRequest, "daily_limit must be between 1 and 10000")
			return
		}
		cfg.Mode = mode
		cfg.Provider = provider
		cfg.Model = strings.TrimSpace(body.Model)
		if body.DailyLimit > 0 {
			cfg.DailyLimit = body.DailyLimit
		}
		if err := a.writeUserAIConfig(cfg); err != nil {
			uiError(w, http.StatusInternalServerError, err.Error())
			return
		}
		uiJSON(w, http.StatusOK, a.aiStatusMap(root))
	case "test":
		if !write {
			uiError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if s.readOnly {
			uiError(w, http.StatusForbidden, "read-only mode")
			return
		}
		text, code := runMCPCapture(a, func(sub *app) int { return sub.cmdAITest(root) })
		if code != 0 {
			uiError(w, http.StatusBadRequest, strings.TrimSpace(text))
			return
		}
		uiJSON(w, http.StatusOK, map[string]any{"ok": true, "output": text})
	case "proposals":
		if len(parts) == 1 {
			var out []aiProposal
			for _, p := range a.readProposals(root) {
				out = append(out, p)
			}
			if out == nil {
				out = []aiProposal{}
			}
			uiJSON(w, http.StatusOK, map[string]any{"proposals": out})
			return
		}
		if len(parts) == 3 && write && (parts[2] == "approve" || parts[2] == "reject") {
			if s.readOnly {
				uiError(w, http.StatusForbidden, "read-only mode")
				return
			}
			if parts[2] == "approve" {
				rec, err := a.approveProposal(root, parts[1])
				if err != nil {
					uiError(w, http.StatusBadRequest, err.Error())
					return
				}
				uiJSON(w, http.StatusOK, map[string]any{"ok": true, "record": rec})
				return
			}
			if err := a.rejectProposal(root, parts[1]); err != nil {
				uiError(w, http.StatusBadRequest, err.Error())
				return
			}
			uiJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		uiError(w, http.StatusNotFound, "unknown ai action")
	case "undo":
		if len(parts) != 2 || !write {
			uiError(w, http.StatusNotFound, "unknown ai action")
			return
		}
		if s.readOnly {
			uiError(w, http.StatusForbidden, "read-only mode")
			return
		}
		n, err := a.undoAIBatch(root, parts[1])
		if err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		uiJSON(w, http.StatusOK, map[string]any{"ok": true, "archived": n})
	case "audit":
		data, _ := a.fs.ReadFile(a.aiAuditPath(root))
		lines := []map[string]any{}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var m map[string]any
			if json.Unmarshal([]byte(line), &m) == nil {
				lines = append(lines, m)
			}
		}
		uiJSON(w, http.StatusOK, map[string]any{"entries": lines})
	default:
		uiError(w, http.StatusNotFound, "unknown ai endpoint")
	}
}

func (s *uiServer) routeSessions(w http.ResponseWriter, r *http.Request, parts []string, write bool) {
	a, root := s.a, s.root
	if len(parts) == 0 {
		list := a.listAISessions(root, false)
		if list == nil {
			list = []aiSessionInfo{}
		}
		uiJSON(w, http.StatusOK, map[string]any{"sessions": list, "count": len(list)})
		return
	}
	if len(parts) == 1 {
		id := parts[0]
		for _, sInfo := range a.listAISessions(root, true) {
			if sInfo.ID == id || strings.HasSuffix(sInfo.ID, "-"+id) {
				uiJSON(w, http.StatusOK, sInfo)
				return
			}
		}
		uiError(w, http.StatusNotFound, "session not found")
		return
	}
	uiError(w, http.StatusNotFound, "unknown session action")
}
