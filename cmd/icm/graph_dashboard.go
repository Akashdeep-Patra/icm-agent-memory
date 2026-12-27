package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed graph_dashboard.html
var graphDashboardHTML string

//go:embed graph_dashboard.css
var graphDashboardCSS string

//go:embed graph_dashboard.js
var graphDashboardJS string

func renderGraphHTML(g *Graph) string {
	data, _ := json.Marshal(g)
	safe := strings.ReplaceAll(string(data), "</", "<\\/")
	// U+2028 and U+2029 are valid JSON but line terminators in older JavaScript
	// parsers. Keep them escaped inside the embedded JSON block.
	safe = strings.ReplaceAll(safe, "\u2028", `\u2028`)
	safe = strings.ReplaceAll(safe, "\u2029", `\u2029`)
	out := strings.Replace(graphDashboardHTML, "__GRAPH_CSS__", graphDashboardCSS, 1)
	out = strings.Replace(out, "__GRAPH_JS__", graphDashboardJS, 1)
	return strings.Replace(out, "__GRAPH_JSON__", safe, 1)
}

const graphDashboardCSP = "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'self'; frame-ancestors 'self' vscode-webview: vscode-file:; base-uri 'none'; form-action 'none'"

type graphDashboard struct {
	a            *app
	graphPath    string
	mu           *sync.Mutex
	allowedHosts map[string]bool
}

func newGraphDashboard(a *app, graphPath string) *graphDashboard {
	return &graphDashboard{a: a, graphPath: graphPath, mu: &sync.Mutex{}, allowedHosts: map[string]bool{}}
}

// normalizeHost strips an optional port and brackets from a Host header value.
func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.ToLower(host)
}

// isLoopbackHost reports whether a Host name points at this machine.
func isLoopbackHost(host string) bool {
	switch normalizeHost(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

// hostAllowed blocks DNS rebinding: a remote page that resolves its own name to
// 127.0.0.1 still sends its own Host header. Only loopback names and hosts the
// user explicitly allowed with --allow-host are accepted.
func (d *graphDashboard) hostAllowed(r *http.Request) bool {
	host := normalizeHost(r.Host)
	if isLoopbackHost(host) {
		return true
	}
	if host == "" {
		return false
	}
	return d.allowedHosts[host]
}

func (d *graphDashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !d.hostAllowed(r) {
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	switch r.URL.Path {
	case "/":
		d.mu.Lock()
		g, err := d.a.loadGraphFile(d.graphPath)
		d.mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", graphDashboardCSP)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>icm graph</title><style>:root{color-scheme:dark light;--paper:#161513;--ink:#ece7dd;--ink-2:#aca598;--line:rgba(236,231,221,.12)}@media (prefers-color-scheme: light){:root{--paper:#f6f4ef;--ink:#1f1d1a;--ink-2:#5b554b;--line:rgba(31,29,26,.12)}}body{margin:0;padding:48px 32px;font-family:var(--vscode-font-family,system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif);font-size:var(--vscode-font-size,14px);line-height:1.55;background:var(--paper);color:var(--ink)}h1{font-size:20px;font-weight:600;letter-spacing:-.01em;margin:0 0 8px}p{margin:0 0 10px;color:var(--ink-2);max-width:520px}code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:.92em;border:1px solid var(--line);border-radius:4px;padding:1px 5px}</style><body><h1>Graph not found</h1><p>Run <code>icm graph update .</code> first.</p></body>`)
			return
		}
		fmt.Fprint(w, renderGraphHTML(g))
	case "/api/graph":
		d.mu.Lock()
		data, err := d.a.fs.ReadFile(d.graphPath)
		d.mu.Unlock()
		if err != nil {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		if !json.Valid(data) {
			http.Error(w, "graph is being updated", http.StatusServiceUnavailable)
			return
		}
		h := fnv.New64a()
		_, _ = h.Write(data)
		etag := fmt.Sprintf(`W/"%x"`, h.Sum64())
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(data)
	case "/api/health":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		fmt.Fprint(w, `{"status":"ok"}`)
	default:
		http.NotFound(w, r)
	}
}

func (d *graphDashboard) watch(root, target string, interval time.Duration) {
	last := d.a.graphSnapshot(target)
	for {
		time.Sleep(interval)
		cur := d.a.graphSnapshot(target)
		if graphSnapshotsEqual(last, cur) {
			continue
		}
		last = cur
		d.mu.Lock()
		g, _, err := d.a.runGraphUpdate(root, target, graphOptions{})
		d.mu.Unlock()
		if err != nil {
			fmt.Fprintln(d.a.stderr, "watch error:", err)
			continue
		}
		fmt.Fprintf(d.a.stdout, "Graph updated: %d files, %d nodes, %d edges, %d communities\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges, g.Stats.Communities)
	}
}

func (a *app) cmdGraphServe(root string, args []string) int {
	portStr := ""
	intervalStr := ""
	watch := true
	var allowHosts []string
	pos, err := parseGraphFlags(args,
		map[string]*string{"port": &portStr, "interval": &intervalStr},
		map[string]*bool{"watch": &watch},
		map[string]*[]string{"allow-host": &allowHosts},
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) > 1 {
		fmt.Fprintln(a.stderr, "usage: icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false] [--allow-host HOST]")
		return 2
	}
	target := root
	if len(pos) == 1 {
		target = graphAbs(root, pos[0])
	}
	port := 8765
	if portStr != "" {
		port, err = strconv.Atoi(portStr)
		if err != nil || port < 0 || port > 65535 {
			fmt.Fprintln(a.stderr, "error: --port must be between 0 and 65535")
			return 2
		}
	}
	interval := 2 * time.Second
	if intervalStr != "" {
		interval, err = time.ParseDuration(intervalStr)
		if err != nil || interval <= 0 {
			fmt.Fprintln(a.stderr, "error: --interval must be a positive duration such as 2s")
			return 2
		}
	}
	graphPath := graphJSONPath(target)
	if !graphFileExists(a.fs, graphPath) {
		if _, _, err := a.runGraphUpdate(root, target, graphOptions{}); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
	}
	d := newGraphDashboard(a, graphPath)
	for _, raw := range allowHosts {
		host := normalizeHost(raw)
		if host == "" || strings.ContainsAny(host, "/\\ \t\r\n") {
			fmt.Fprintf(a.stderr, "error: invalid --allow-host value: %q\n", raw)
			return 2
		}
		d.allowedHosts[host] = true
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		fmt.Fprintf(a.stderr, "error: cannot listen on 127.0.0.1:%d: %v\n", port, err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Graph dashboard: http://%s\n", ln.Addr().String())
	if watch {
		fmt.Fprintln(a.stdout, "Watching for changes. Press Ctrl+C to stop.")
		go d.watch(root, target, interval)
	}
	srv := &http.Server{
		Handler:           d,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	return 0
}
