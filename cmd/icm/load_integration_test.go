package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLoadDashboardConcurrentReads serves the dashboard under concurrent load
// while the graph is rewritten, and checks every response stays consistent.
func TestLoadDashboardConcurrentReads(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping load test in short mode")
	}
	te := newTestEnv(t)
	var b strings.Builder
	b.WriteString("package main\n\n")
	for i := 0; i < 150; i++ {
		fmt.Fprintf(&b, "func fn%03d() { fn%03d() }\n", i, (i+1)%150)
	}
	te.write("main.go", b.String())
	require.Equal(t, 0, te.run("graph", "update", "."))

	graphPath := graphJSONPath(te.root)
	d := newGraphDashboard(te.app, graphPath)

	const readers = 16
	const rounds = 30
	var wg sync.WaitGroup
	errs := make(chan error, readers*rounds)
	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func(r int) {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				path := "/api/graph"
				switch r % 3 {
				case 1:
					path = "/"
				case 2:
					path = "/api/health"
				}
				rec := httptest.NewRecorder()
				d.ServeHTTP(rec, dashboardRequest(http.MethodGet, path))
				if rec.Code != http.StatusOK {
					errs <- fmt.Errorf("reader %d path %s got %d", r, path, rec.Code)
					return
				}
				if path == "/api/graph" && !jsonValidBytes(rec.Body.Bytes()) {
					errs <- fmt.Errorf("reader %d read invalid JSON", r)
					return
				}
			}
		}(r)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			g, _, err := te.app.runGraphUpdate(te.root, ".", graphOptions{NoViz: true})
			if err != nil {
				errs <- err
				return
			}
			if err := te.app.saveGraphFile(graphPath, g); err != nil {
				errs <- err
				return
			}
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
}

func jsonValidBytes(data []byte) bool {
	var v any
	return jsonUnmarshalForTest(string(data), &v) == nil
}

// TestLoadLargeLessonFile checks memory operations on a 20,000-line lesson
// file finish quickly and keep the right counts.
func TestLoadLargeLessonFile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping load test in short mode")
	}
	te := newTestEnv(t)
	te.mkdir(".")
	var b strings.Builder
	b.WriteString("# Lessons Learned\n\n")
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&b, "- [2026-12-15 10:00:00] [05-reflection] lesson number %05d about caching layer\n", i)
	}
	te.write("graphify-out/memory/LESSONS.md", b.String())

	start := time.Now()
	require.Equal(t, 0, te.run("recall", "caching"))
	elapsed := time.Since(start)
	assert.Contains(t, te.stdout.String(), "lesson number 00000")
	assert.Less(t, elapsed, 15*time.Second, "recall on 20k lessons took %s", elapsed)

	te.clearOutput()
	start = time.Now()
	_, saved, err := te.app.appendAutoLessonMax(te.root, "a brand new lesson", "01-problem", 100, 0)
	require.NoError(t, err)
	assert.True(t, saved)
	assert.Less(t, time.Since(start), 15*time.Second)
}

// TestIntegrationGraphServe runs the built binary as a real dashboard server on
// an OS-assigned port, reads the printed URL, and checks the HTTP surface.
func TestIntegrationGraphServe(t *testing.T) {
	c := newCLIRunner(t)
	require.NoError(t, writeFileForTest(c.repo, "main.go", "package main\n\nfunc main() { helper() }\n\nfunc helper() {}\n"))

	res := c.run(c.repo, nil, "graph", "update", ".", "--no-viz")
	require.Equal(t, 0, res.exitCode, res.stderr)

	cmd := exec.Command(testBinary, "graph", "serve", "--watch=false", "--port", "0")
	cmd.Dir = c.repo
	cmd.Env = append(os.Environ(), "HOME="+c.home, "USERPROFILE="+c.home)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Start())
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	lineCh := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Graph dashboard: ") {
				lineCh <- strings.TrimSpace(strings.TrimPrefix(line, "Graph dashboard: "))
				return
			}
		}
	}()

	var baseURL string
	select {
	case baseURL = <-lineCh:
	case <-time.After(15 * time.Second):
		t.Fatalf("dashboard did not print its URL; stderr: %s", stderr.String())
	}
	require.True(t, strings.HasPrefix(baseURL, "http://127.0.0.1:"), "unexpected URL %q", baseURL)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(baseURL + "/api/health")
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(body), `"status":"ok"`)
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))

	resp, err = client.Get(baseURL + "/api/graph")
	require.NoError(t, err)
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, jsonValidBytes(body), "graph response is not valid JSON")

	resp, err = client.Get(baseURL + "/")
	require.NoError(t, err)
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Security-Policy"), "default-src 'none'")
	assert.Contains(t, string(body), "graph-data")

	// A raw request with a foreign Host header is rejected (DNS rebinding).
	addr := strings.TrimPrefix(baseURL, "http://")
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	require.NoError(t, err)
	_, err = fmt.Fprintf(conn, "GET /api/graph HTTP/1.1\r\nHost: attacker.example:%s\r\nConnection: close\r\n\r\n", addr[strings.LastIndex(addr, ":")+1:])
	require.NoError(t, err)
	raw, _ := io.ReadAll(conn)
	_ = conn.Close()
	assert.Contains(t, string(raw), "403 Forbidden")
	assert.NotContains(t, string(raw), `"nodes"`)
}

func writeFileForTest(dir, rel, content string) error {
	return os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o644)
}
