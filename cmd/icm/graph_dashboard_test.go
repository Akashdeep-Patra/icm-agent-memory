package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dashboardRequest builds a request with a loopback Host header, which is what
// a real browser sends to the local dashboard.
func dashboardRequest(method, path string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	req.Host = "127.0.0.1:8765"
	return req
}

func TestGraphDashboardServesHTMLAndJSON(t *testing.T) {
	te := newTestEnv(t)
	te.write("main.go", "package main\n\nfunc main() { helper() }\n\nfunc helper() {}\n")
	require.Equal(t, 0, te.run("graph", "update", "."))

	graphPath := graphJSONPath(te.root)
	d := newGraphDashboard(te.app, graphPath)

	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodGet, "/"))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	csp := rec.Header().Get("Content-Security-Policy")
	assert.Contains(t, csp, "default-src 'none'")
	assert.Contains(t, csp, "frame-ancestors 'self' vscode-webview: vscode-file:")
	assert.NotContains(t, csp, "frame-ancestors 'none'")
	assert.Empty(t, rec.Header().Get("X-Frame-Options"))
	assert.Contains(t, rec.Body.String(), "icm graph")
	assert.Contains(t, rec.Body.String(), "Content-Security-Policy")
	assert.Contains(t, rec.Body.String(), "graph-data")
	assert.NotContains(t, rec.Body.String(), "__GRAPH_")

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodGet, "/api/graph"))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)
	var g Graph
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &g))
	assert.NotEmpty(t, g.Nodes)

	req := dashboardRequest(http.MethodGet, "/api/graph")
	req.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotModified, rec.Code)

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodGet, "/api/health"))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"ok"`)

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodPost, "/api/graph"))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodGet, "/missing"))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestGraphDashboardHandlesMissingAndPartialGraph(t *testing.T) {
	te := newTestEnv(t)
	graphPath := graphJSONPath(te.root)
	d := newGraphDashboard(te.app, graphPath)

	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodGet, "/"))
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "Graph not found")
	assert.Contains(t, rec.Body.String(), "prefers-color-scheme")

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodGet, "/api/graph"))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	te.write("graphify-out/graph.json", "{")
	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, dashboardRequest(http.MethodGet, "/api/graph"))
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestGraphDashboardBlocksUnknownHosts(t *testing.T) {
	te := newTestEnv(t)
	te.write("main.go", "package main\n\nfunc main() {}\n")
	require.Equal(t, 0, te.run("graph", "update", "."))
	d := newGraphDashboard(te.app, graphJSONPath(te.root))

	// DNS rebinding sends the attacker's host name in the Host header.
	for _, host := range []string{"evil.example", "evil.example:8765", "192.168.1.5:8765", ""} {
		for _, path := range []string{"/", "/api/graph", "/api/health"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = host
			rec := httptest.NewRecorder()
			d.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code, "host %q path %s", host, path)
			assert.NotContains(t, rec.Body.String(), "graph-data")
		}
	}

	for _, host := range []string{"127.0.0.1:8765", "localhost:8765", "[::1]:8765", "LOCALHOST"} {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		d.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code, "host %q", host)
	}

	// An explicitly allowed forwarded host is accepted.
	d.allowedHosts["demo-8765.app.github.dev"] = true
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = "demo-8765.app.github.dev"
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// The allow list is per-host, not a suffix match.
	req = httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Host = "evil.demo-8765.app.github.dev"
	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestGraphServeRejectsBadFlags(t *testing.T) {
	te := newTestEnv(t)
	require.Equal(t, 2, te.run("graph", "serve", "a", "b"))
	assert.Contains(t, te.stderr.String(), "usage: icm graph serve")
	te.clearOutput()
	require.Equal(t, 2, te.run("graph", "serve", "--port", "99999"))
	assert.Contains(t, te.stderr.String(), "--port")
	te.clearOutput()
	require.Equal(t, 2, te.run("graph", "serve", "--interval", "nope"))
	assert.Contains(t, te.stderr.String(), "--interval")
	te.clearOutput()
	require.Equal(t, 2, te.run("graph", "serve", "--allow-host", "bad host/path"))
	assert.Contains(t, te.stderr.String(), "invalid --allow-host")
}

func TestRenderGraphHTMLIsSelfContained(t *testing.T) {
	g := &Graph{
		Version: graphVersion,
		Nodes:   []GraphNode{{ID: "n1", Label: "Node One", Kind: "function"}},
		Edges:   []GraphEdge{},
	}
	html := renderGraphHTML(g)
	assert.True(t, strings.HasPrefix(html, "<!doctype html>"))
	assert.NotContains(t, html, "__GRAPH_")
	assert.Contains(t, html, "Node One")
	assert.NotContains(t, html, "https://cdn")
}

func TestRenderGraphHTMLEscapesScriptAndLineSeparators(t *testing.T) {
	g := &Graph{
		Version: graphVersion,
		Nodes: []GraphNode{{
			ID:    "n1",
			Label: "x</script><script>alert(1)</script>\u2028still\u2029here",
			Kind:  "function",
		}},
		Edges: []GraphEdge{},
	}
	html := renderGraphHTML(g)
	assert.NotContains(t, html, "</script><script>alert(1)")
	assert.NotContains(t, html, "\u2028")
	assert.NotContains(t, html, "\u2029")
	assert.Contains(t, html, `\u2028`)
	assert.Contains(t, html, `\u2029`)
}

func TestGraphDashboardThemeFollowsSystemAndEditor(t *testing.T) {
	g := &Graph{
		Version: graphVersion,
		Nodes:   []GraphNode{{ID: "n1", Label: "Node One", Kind: "function"}},
		Edges:   []GraphEdge{},
	}
	html := renderGraphHTML(g)

	// Theme tokens cover light and dark, and node dots come from CSS variables.
	assert.Contains(t, html, `html[data-theme="light"]`)
	assert.Contains(t, html, "--node-0")
	assert.Contains(t, html, "--edge-active")
	assert.Contains(t, html, "getComputedStyle")
	assert.NotContains(t, html, "Inter,")
	assert.NotContains(t, html, "ui-serif")
	assert.Contains(t, html, "system-ui")

	// Auto mode follows the system preference and reacts to changes.
	assert.Contains(t, html, "prefers-color-scheme: dark")
	assert.Contains(t, html, "addEventListener('change', onScheme)")
	assert.Contains(t, html, "data-theme-mode")

	// VS Code host themes win over saved choices, for live and snapshot views.
	assert.Contains(t, html, "vscode-light")
	assert.Contains(t, html, "vscode-dark")
	assert.Contains(t, html, "icm-theme")
	assert.Contains(t, html, "data-host")
}
