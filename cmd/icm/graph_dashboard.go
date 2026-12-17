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
	out := strings.Replace(graphDashboardHTML, "__GRAPH_CSS__", graphDashboardCSS, 1)
	out = strings.Replace(out, "__GRAPH_JS__", graphDashboardJS, 1)
	return strings.Replace(out, "__GRAPH_JSON__", safe, 1)
}

type graphDashboard struct {
	a         *app
	graphPath string
	mu        *sync.Mutex
}

func newGraphDashboard(a *app, graphPath string) *graphDashboard {
	return &graphDashboard{a: a, graphPath: graphPath, mu: &sync.Mutex{}}
}

func (d *graphDashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><title>icm graph</title><body style="font-family:system-ui,sans-serif;background:#0b0e12;color:#e7ecf2;padding:32px"><h1>Graph not found</h1><p>Run <code>icm graph update .</code> first.</p></body>`)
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
	pos, err := parseGraphFlags(args,
		map[string]*string{"port": &portStr, "interval": &intervalStr},
		map[string]*bool{"watch": &watch},
		nil,
	)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if len(pos) > 1 {
		fmt.Fprintln(a.stderr, "usage: icm graph serve [path] [--port 8765] [--interval 2s] [--watch=false]")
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
	if err := http.Serve(ln, d); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	return 0
}
