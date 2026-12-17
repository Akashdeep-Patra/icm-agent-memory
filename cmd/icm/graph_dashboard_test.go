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

func TestGraphDashboardServesHTMLAndJSON(t *testing.T) {
	te := newTestEnv(t)
	te.write("main.go", "package main\n\nfunc main() { helper() }\n\nfunc helper() {}\n")
	require.Equal(t, 0, te.run("graph", "update", "."))

	graphPath := graphJSONPath(te.root)
	d := newGraphDashboard(te.app, graphPath)

	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, rec.Body.String(), "icm graph")
	assert.Contains(t, rec.Body.String(), "graph-data")
	assert.NotContains(t, rec.Body.String(), "__GRAPH_")

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graph", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)
	var g Graph
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &g))
	assert.NotEmpty(t, g.Nodes)

	req := httptest.NewRequest(http.MethodGet, "/api/graph", nil)
	req.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotModified, rec.Code)

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"ok"`)

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/graph", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestGraphDashboardHandlesMissingAndPartialGraph(t *testing.T) {
	te := newTestEnv(t)
	graphPath := graphJSONPath(te.root)
	d := newGraphDashboard(te.app, graphPath)

	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "Graph not found")

	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graph", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	te.write("graphify-out/graph.json", "{")
	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/graph", nil))
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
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
