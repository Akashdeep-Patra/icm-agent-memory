package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Local workspace UI. icm ui serves an embedded React single-page app and a
// JSON API on 127.0.0.1. Every read and write goes through the same Markdown
// store, handoff files, graph engine, and skills inventory as the CLI.

//go:embed uidist/index.html
var uiIndexHTML string

//go:embed uidist/app.js
var uiAppJS []byte

//go:embed uidist/app.css
var uiAppCSS []byte

const uiCSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'self' vscode-webview: vscode-file:; base-uri 'none'; form-action 'none'"

type uiServer struct {
	a        *app
	root     string
	token    string
	readOnly bool
	mu       sync.Mutex
}

func newUIToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func uiHostAllowed(host string) bool {
	h := normalizeHost(host)
	if isLoopbackHost(h) || h == "icm.localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	return false
}

func uiOriginAllowed(origin string) bool {
	if origin == "" {
		return true
	}
	if strings.HasPrefix(origin, "vscode-webview://") || strings.HasPrefix(origin, "vscode-file://") {
		return true
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(origin, "http://"), "https://")
	if idx := strings.Index(rest, "/"); idx >= 0 {
		rest = rest[:idx]
	}
	if h, _, err := net.SplitHostPort(rest); err == nil {
		rest = h
	}
	return uiHostAllowed(rest)
}

func (s *uiServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !uiHostAllowed(r.Host) {
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	path := r.URL.Path
	if path == "/" || path == "/index.html" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", uiCSP)
		page := strings.Replace(uiIndexHTML, "__ICM_TOKEN__", s.token, 1)
		page = strings.Replace(page, "__ICM_ROOT__", htmlEscape(s.root), 1)
		_, _ = w.Write([]byte(page))
		return
	}
	if path == "/assets/app.js" {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(uiAppJS)
		return
	}
	if path == "/assets/app.css" {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(uiAppCSS)
		return
	}
	if !strings.HasPrefix(path, "/api/v1/") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if !uiOriginAllowed(r.Header.Get("Origin")) {
			uiError(w, http.StatusForbidden, "forbidden origin")
			return
		}
		if r.Header.Get("X-ICM-Token") != s.token {
			uiError(w, http.StatusUnauthorized, "missing or wrong X-ICM-Token")
			return
		}
		if s.readOnly {
			uiError(w, http.StatusForbidden, "server is read-only")
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.route(w, r, strings.TrimPrefix(path, "/api/v1/"))
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func uiError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "message": msg}})
}

func uiJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func uiDecode(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2*1024*1024))
	if err := dec.Decode(v); err != nil && err.Error() != "EOF" {
		return fmt.Errorf("invalid JSON body")
	}
	return nil
}

func (s *uiServer) route(w http.ResponseWriter, r *http.Request, rest string) {
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		uiError(w, http.StatusNotFound, "unknown endpoint")
		return
	}
	a, root := s.a, s.root
	write := r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete
	switch parts[0] {
	case "status":
		status := map[string]any{
			"root": root, "version": effectiveVersion(), "scope": "project and global",
			"global_library": a.globalMemoryRoot(), "read_only": s.readOnly,
			"project_memory": len(a.listMemory(root, scopeProject, "", "", "", "")),
			"global_memory":  len(a.listMemory(root, scopeGlobal, "", "", "", "")),
			"handoffs":       len(a.listHandoffs(root, scopeAll, "")),
			"skills":         len(a.scanSkills(root)),
			"graph_built":    fileExists(a, graphJSONPath(root)),
		}
		uiJSON(w, http.StatusOK, status)
	case "memory":
		s.routeMemory(w, r, parts[1:], write)
	case "conflicts":
		s.routeConflicts(w, r, parts[1:], write)
	case "handoffs":
		s.routeHandoffs(w, r, parts[1:], write)
	case "stages":
		s.routeStages(w, r, parts[1:], write)
	case "skills":
		s.routeSkills(w, r, parts[1:])
	case "graph":
		s.routeGraph(w, r, parts[1:], write)
	case "knowledge":
		uiJSON(w, http.StatusOK, map[string]any{"topics": a.knowledgeTopics(root)})
	case "ai":
		s.routeAI(w, r, parts[1:], write)
	case "sessions":
		s.routeSessions(w, r, parts[1:], write)
	case "doctor":
		text, _ := runMCPCapture(a, func(sub *app) int { return sub.cmdDoctor(root, "--json") })
		if !json.Valid([]byte(text)) {
			uiJSON(w, http.StatusOK, map[string]any{"raw": text})
			return
		}
		uiJSON(w, http.StatusOK, json.RawMessage(text))
	case "events":
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		flusher, _ := w.(http.Flusher)
		fmt.Fprint(w, "event: ready\ndata: {}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		ctx := r.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
				fmt.Fprint(w, ": keep-alive\n\n")
				if flusher != nil {
					flusher.Flush()
				}
			}
		}
	default:
		uiError(w, http.StatusNotFound, "unknown endpoint")
	}
}

func fileExists(a *app, p string) bool {
	_, err := a.fs.Stat(p)
	return err == nil
}

func (s *uiServer) routeMemory(w http.ResponseWriter, r *http.Request, parts []string, write bool) {
	a, root := s.a, s.root
	if len(parts) == 0 {
		if !write {
			q := r.URL.Query()
			recs := a.listMemory(root, q.Get("scope"), q.Get("query"), q.Get("kind"), q.Get("topic"), q.Get("status"))
			links, _ := a.readLinks(root)
			type item struct {
				memRecord
				Links []memLink `json:"links,omitempty"`
			}
			out := make([]item, 0, len(recs))
			for _, rec := range recs {
				out = append(out, item{memRecord: rec, Links: linksFor(links, rec.ID)})
			}
			uiJSON(w, http.StatusOK, map[string]any{"count": len(out), "records": out})
			return
		}
		var body struct {
			Text   string     `json:"text"`
			Kind   string     `json:"kind"`
			Scope  string     `json:"scope"`
			Stage  string     `json:"stage"`
			Topic  string     `json:"topic"`
			Pin    bool       `json:"pin"`
			Source string     `json:"source"`
			Links  []linkSpec `json:"links"`
		}
		if err := uiDecode(r, &body); err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		rec, created, err := a.saveMemory(root, saveMemoryOpts{Text: body.Text, Kind: body.Kind, Scope: body.Scope, Stage: body.Stage, Topic: body.Topic, Pin: body.Pin, Source: body.Source, Links: body.Links})
		if err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		if rec.Scope == scopeProject {
			a.refreshGraph(root)
		}
		uiJSON(w, http.StatusCreated, map[string]any{"record": rec, "created": created})
		return
	}
	id := parts[0]
	if !reMemID.MatchString(id) {
		uiError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if len(parts) == 1 {
		rec, err := a.findMemory(root, id)
		if err != nil {
			uiError(w, http.StatusNotFound, err.Error())
			return
		}
		links, _ := a.readLinks(root)
		uiJSON(w, http.StatusOK, map[string]any{"record": rec, "links": linksFor(links, rec.ID), "history": a.memoryHistory(root, id)})
		return
	}
	if !write {
		uiError(w, http.StatusMethodNotAllowed, "use POST for this action")
		return
	}
	action := parts[1]
	var body struct {
		Text    string `json:"text"`
		Pin     *bool  `json:"pin"`
		Version int    `json:"version"`
		Note    string `json:"note"`
	}
	if err := uiDecode(r, &body); err != nil {
		uiError(w, http.StatusBadRequest, err.Error())
		return
	}
	var result any
	var err error
	switch action {
	case "edit":
		result, err = a.editMemory(root, id, body.Text)
	case "pin":
		pin := true
		if body.Pin != nil {
			pin = *body.Pin
		}
		result, err = a.pinMemory(root, id, pin)
	case "archive":
		err = a.archiveMemory(root, id)
		result = map[string]any{"archived": true, "id": id}
	case "restore":
		err = a.restoreMemory(root, id)
		result = map[string]any{"restored": true, "id": id}
	case "restore-version":
		result, err = a.restoreVersion(root, id, body.Version)
	case "history":
		result = a.memoryHistory(root, id)
	default:
		uiError(w, http.StatusNotFound, "unknown memory action")
		return
	}
	if err != nil {
		uiError(w, http.StatusBadRequest, err.Error())
		return
	}
	uiJSON(w, http.StatusOK, map[string]any{"ok": true, "result": result})
}

func (s *uiServer) routeConflicts(w http.ResponseWriter, r *http.Request, parts []string, write bool) {
	a, root := s.a, s.root
	if len(parts) > 0 && parts[0] == "check" && write {
		findings, err := a.checkConflicts(root, true)
		if err != nil {
			uiError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if findings == nil {
			findings = []conflictFinding{}
		}
		uiJSON(w, http.StatusOK, map[string]any{"count": len(findings), "findings": findings})
		return
	}
	if len(parts) > 0 && parts[0] == "review" && write {
		var body struct {
			Keep   string `json:"keep"`
			Other  string `json:"other"`
			Action string `json:"action"`
			Text   string `json:"text"`
		}
		if err := uiDecode(r, &body); err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.reviewConflict(root, body.Keep, body.Other, body.Action, body.Text); err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		uiJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	findings, err := a.checkConflicts(root, false)
	if err != nil {
		uiError(w, http.StatusInternalServerError, err.Error())
		return
	}
	links, _ := a.readLinks(root)
	items := make([]map[string]any, 0, len(findings))
	for _, f := range findings {
		item := map[string]any{"finding": f, "source": "rule"}
		for _, l := range links {
			if (l.From == f.A && l.To == f.B) || (l.From == f.B && l.To == f.A) {
				if strings.HasPrefix(l.Note, "ai:") {
					item["source"] = "ai"
				}
				if strings.HasPrefix(l.Note, "resolved:") {
					item["resolved"] = true
				}
			}
		}
		if rec, err := a.findMemory(root, f.A); err == nil {
			item["a"] = rec
		}
		if rec, err := a.findMemory(root, f.B); err == nil {
			item["b"] = rec
		}
		items = append(items, item)
	}
	uiJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items, "links": len(links)})
}

func (s *uiServer) routeHandoffs(w http.ResponseWriter, r *http.Request, parts []string, write bool) {
	a, root := s.a, s.root
	if len(parts) == 0 {
		if !write {
			q := r.URL.Query()
			list := a.listHandoffs(root, q.Get("scope"), q.Get("status"))
			if list == nil {
				list = []handoff{}
			}
			uiJSON(w, http.StatusOK, map[string]any{"count": len(list), "handoffs": list})
			return
		}
		var body struct{ Goal, Title, Scope, Owner string }
		if err := uiDecode(r, &body); err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		h, err := a.createHandoff(root, body.Scope, body.Title, body.Goal, body.Owner)
		if err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		uiJSON(w, http.StatusCreated, h)
		return
	}
	id := parts[0]
	if !reHandoffID.MatchString(id) {
		uiError(w, http.StatusBadRequest, "invalid handoff id")
		return
	}
	if len(parts) == 1 {
		h, err := a.findHandoff(root, id)
		if err != nil {
			uiError(w, http.StatusNotFound, err.Error())
			return
		}
		uiJSON(w, http.StatusOK, map[string]any{"handoff": h, "prompt": handoffPrompt(h)})
		return
	}
	if !write {
		uiError(w, http.StatusMethodNotAllowed, "use POST for this action")
		return
	}
	action := parts[1]
	var body struct{ Section, Text, Owner string }
	if err := uiDecode(r, &body); err != nil {
		uiError(w, http.StatusBadRequest, err.Error())
		return
	}
	var h handoff
	var err error
	switch action {
	case "claim":
		h, err = a.setHandoffState(root, id, "claimed", body.Owner)
	case "close":
		h, err = a.setHandoffState(root, id, "closed", "")
	case "reopen":
		h, err = a.setHandoffState(root, id, "open", "")
	case "update":
		h, err = a.updateHandoff(root, id, body.Section, body.Text)
	default:
		uiError(w, http.StatusNotFound, "unknown handoff action")
		return
	}
	if err != nil {
		uiError(w, http.StatusBadRequest, err.Error())
		return
	}
	uiJSON(w, http.StatusOK, h)
}

func (s *uiServer) routeStages(w http.ResponseWriter, r *http.Request, parts []string, write bool) {
	a, root := s.a, s.root
	type stageDoc struct {
		Stage   string `json:"stage"`
		Path    string `json:"path"`
		Content string `json:"content"`
		Missing bool   `json:"missing,omitempty"`
	}
	readAll := func() []stageDoc {
		var out []stageDoc
		for _, f := range icmFolders {
			rel := "icm/" + f.name + "/CONTEXT.md"
			doc := stageDoc{Stage: f.name, Path: rel}
			if data, err := a.fs.ReadFile(root + "/" + rel); err == nil {
				doc.Content = string(data)
			} else {
				doc.Missing = true
			}
			out = append(out, doc)
		}
		return out
	}
	if len(parts) == 0 {
		uiJSON(w, http.StatusOK, map[string]any{"stages": readAll()})
		return
	}
	stage := parts[0]
	valid := false
	for _, f := range icmFolders {
		if f.name == stage {
			valid = true
		}
	}
	if !valid {
		uiError(w, http.StatusNotFound, "unknown stage")
		return
	}
	if !write || r.Method != http.MethodPut && r.Method != http.MethodPost {
		for _, doc := range readAll() {
			if doc.Stage == stage {
				uiJSON(w, http.StatusOK, doc)
				return
			}
		}
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := uiDecode(r, &body); err != nil {
		uiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.writeFileAtomic(root+"/icm/"+stage+"/CONTEXT.md", []byte(body.Text), 0o644); err != nil {
		uiError(w, http.StatusInternalServerError, err.Error())
		return
	}
	uiJSON(w, http.StatusOK, map[string]any{"ok": true, "stage": stage})
}

func (s *uiServer) routeSkills(w http.ResponseWriter, r *http.Request, parts []string) {
	a, root := s.a, s.root
	if len(parts) == 0 {
		uiJSON(w, http.StatusOK, map[string]any{"skills": a.scanSkills(root)})
		return
	}
	copies, err := a.findSkill(root, parts[0])
	if err != nil {
		uiError(w, http.StatusNotFound, err.Error())
		return
	}
	content, cut, _ := a.readSkillContent(copies[0])
	uiJSON(w, http.StatusOK, map[string]any{"copies": copies, "content": content, "cut": cut})
}

func (s *uiServer) routeGraph(w http.ResponseWriter, r *http.Request, parts []string, write bool) {
	a, root := s.a, s.root
	if len(parts) == 0 {
		data, err := a.fs.ReadFile(graphJSONPath(root))
		if err != nil {
			uiError(w, http.StatusNotFound, "graph not built yet; run a graph update")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(data)
		return
	}
	if !write {
		uiError(w, http.StatusMethodNotAllowed, "use POST for graph actions")
		return
	}
	switch parts[0] {
	case "update":
		_, _, err := a.runGraphUpdate(root, root, graphOptions{})
		if err != nil {
			uiError(w, http.StatusInternalServerError, err.Error())
			return
		}
		uiJSON(w, http.StatusOK, map[string]any{"updated": true})
	case "query", "explain", "path", "affected":
		var body struct {
			Query  string `json:"query"`
			Symbol string `json:"symbol"`
			From   string `json:"from"`
			To     string `json:"to"`
			Budget int    `json:"budget"`
			Depth  int    `json:"depth"`
		}
		if err := uiDecode(r, &body); err != nil {
			uiError(w, http.StatusBadRequest, err.Error())
			return
		}
		var argv []string
		var fn func(*app) int
		switch parts[0] {
		case "query":
			if strings.TrimSpace(body.Query) == "" {
				uiError(w, http.StatusBadRequest, "query is required")
				return
			}
			argv = []string{body.Query}
			if body.Budget > 0 {
				argv = append(argv, "--budget", strconv.Itoa(body.Budget))
			}
			fn = func(sub *app) int { return sub.cmdGraphQuery(root, argv) }
		case "explain":
			argv = []string{body.Symbol}
			fn = func(sub *app) int { return sub.cmdGraphExplain(root, argv) }
		case "path":
			argv = []string{body.From, body.To}
			fn = func(sub *app) int { return sub.cmdGraphPath(root, argv) }
		default:
			argv = []string{body.Symbol}
			if body.Depth > 0 {
				argv = append(argv, "--depth", strconv.Itoa(body.Depth))
			}
			fn = func(sub *app) int { return sub.cmdGraphAffected(root, argv) }
		}
		text, code := runMCPCapture(a, fn)
		uiJSON(w, http.StatusOK, map[string]any{"ok": code == 0, "output": text})
	default:
		uiError(w, http.StatusNotFound, "unknown graph action")
	}
}

func (a *app) cmdUI(root string, args []string) int {
	port := 8765
	open := true
	srv := &uiServer{a: a, root: root, token: newUIToken()}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "help" || arg == "-h" || arg == "--help":
			fmt.Fprintln(a.stdout, "usage: icm ui [--port 8765] [--root PATH] [--read-only] [--no-open] [--token TOKEN]")
			fmt.Fprintln(a.stdout, "Start the local workspace UI on 127.0.0.1. Writes need the per-run token.")
			return 0
		case arg == "--no-open":
			open = false
		case arg == "--read-only":
			srv.readOnly = true
		case arg == "--port" || strings.HasPrefix(arg, "--port="):
			v, ni, _, err := flagValue(args, i, "port")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			p, e := strconv.Atoi(v)
			if e != nil || p < 0 || p > 65535 {
				fmt.Fprintln(a.stderr, "error: --port must be between 0 and 65535")
				return 2
			}
			port, i = p, ni
		case arg == "--token" || strings.HasPrefix(arg, "--token="):
			v, ni, _, err := flagValue(args, i, "token")
			if err != nil || len(v) < 8 {
				fmt.Fprintln(a.stderr, "error: --token must be at least 8 characters")
				return 2
			}
			srv.token, i = v, ni
		case arg == "--root" || strings.HasPrefix(arg, "--root="):
			v, ni, _, err := flagValue(args, i, "root")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			abs, err := a.resolveDir(v)
			if err != nil {
				fmt.Fprintln(a.stderr, "error: --root is not a directory:", v)
				return 2
			}
			srv.root, i = abs, ni
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			return 2
		}
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		fmt.Fprintf(a.stderr, "error: cannot listen on 127.0.0.1:%d: %v\n", port, err)
		return 1
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	meta, _ := json.Marshal(map[string]any{"event": "icm-ui", "url": url, "port": actualPort, "token": srv.token, "root": srv.root, "read_only": srv.readOnly})
	fmt.Fprintln(a.stdout, string(meta))
	fmt.Fprintf(a.stdout, "Workspace UI: %s  (local only, Ctrl+C to stop)\n", url)
	if open {
		go func() {
			switch a.goos {
			case "darwin":
				_ = a.runCmd("open", url)
			case "linux":
				_ = a.runCmd("xdg-open", url)
			}
		}()
	}
	httpSrv := &http.Server{Handler: srv, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	return 0
}

func (a *app) resolveDir(v string) (string, error) {
	st, err := a.fs.Stat(v)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("not a directory")
	}
	return v, nil
}
