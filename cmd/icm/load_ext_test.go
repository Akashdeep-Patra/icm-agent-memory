package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Load tests run the memory store, conflict scan, proposals/audit, the UI HTTP
// API, and real CLI/MCP processes under contention. They check correctness with
// generous wall-clock bounds, not exact timings, so they stay stable on slow
// machines. Every test skips with -short.

func newLoadEnv(t *testing.T) *testEnv {
	t.Helper()
	te := newTestEnv(t, func(te *testEnv) {
		te.app.fs = aferoFS{afero.NewOsFs()}
	})
	require.NoError(t, os.MkdirAll(te.root, 0o755))
	require.NoError(t, os.MkdirAll(te.home, 0o755))
	fixed := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	te.app.now = func() time.Time { return fixed }
	return te
}

func readLoadFile(te *testEnv, rel string) string {
	te.t.Helper()
	data, err := te.app.fs.ReadFile(te.path(rel))
	require.NoError(te.t, err)
	return string(data)
}

func TestLoadMemoryStoreAndConflictScan(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping load test in short mode")
	}
	te := newLoadEnv(t)
	require.Equal(t, 0, te.run("init", "--harness", "agents"))

	// 5,000 lines in the lesson file.
	var b strings.Builder
	b.WriteString("# Lessons Learned\n\n")
	for i := 0; i < 5000; i++ {
		fmt.Fprintf(&b, "- [2026-12-15 10:00:00] [id:%06x] [kind:fact] [topic:caching] lesson number %05d about the caching layer\n", i+1, i)
	}
	te.write("graphify-out/memory/LESSONS.md", b.String())

	start := time.Now()
	got := te.app.listMemory(te.root, "project", "caching", "", "", "active")
	searchDur := time.Since(start)
	require.Len(t, got, 5000)
	t.Logf("listMemory: search 5000 records in %s", searchDur)
	assert.Less(t, searchDur, 10*time.Second)

	// 150 opposite pairs, saved through the store. Same fixed clock forces the
	// id-collision retry loop to work harder.
	start = time.Now()
	for i := 0; i < 150; i++ {
		_, created, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: fmt.Sprintf("Use queue number %03d for jobs", i), Kind: "decision", Topic: "queue"})
		require.NoError(t, err)
		require.True(t, created)
		_, created, err = te.app.saveMemory(te.root, saveMemoryOpts{Text: fmt.Sprintf("Do not use queue number %03d for jobs", i), Kind: "decision", Topic: "queue"})
		require.NoError(t, err)
		require.True(t, created)
	}
	saveDur := time.Since(start)
	t.Logf("saveMemory: 300 records in %s", saveDur)
	assert.Less(t, saveDur, 20*time.Second)

	// The default lesson cap keeps the newest 100 lines. Reset the file, raise
	// the cap, and save 50 opposite pairs with clear subjects.
	te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n")
	te.write("icm/auto.json", `{"memory":{"max_lines":500}}`)
	for i := 0; i < 50; i++ {
		subject := fmt.Sprintf("RedisCache%02d", i)
		_, created, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: fmt.Sprintf("Use %s in pkg/cache%d.go for session data", subject, i), Kind: "decision", Topic: "cache"})
		require.NoError(t, err)
		require.True(t, created)
		_, created, err = te.app.saveMemory(te.root, saveMemoryOpts{Text: fmt.Sprintf("Do not use %s in pkg/cache%d.go for session data", subject, i), Kind: "decision", Topic: "cache"})
		require.NoError(t, err)
		require.True(t, created)
	}
	start = time.Now()
	findings, err := te.app.checkConflicts(te.root, false)
	checkDur := time.Since(start)
	require.NoError(t, err)
	t.Logf("checkConflicts: %d records -> %d findings in %s", len(te.app.listMemory(te.root, "all", "", "", "", "active")), len(findings), checkDur)
	conflicts := 0
	for _, f := range findings {
		if f.Type == "conflict" {
			conflicts++
		}
	}
	assert.GreaterOrEqual(t, conflicts, 40)
	assert.Less(t, checkDur, 15*time.Second)

	// The persisted scan writes links once and does not duplicate them.
	_, err = te.app.checkConflicts(te.root, true)
	require.NoError(t, err)
	links, err := te.app.readLinks(te.root)
	require.NoError(t, err)
	firstLinks := len(links)
	_, err = te.app.checkConflicts(te.root, true)
	require.NoError(t, err)
	linksAgain, err := te.app.readLinks(te.root)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, firstLinks, 40)
	assert.Equal(t, firstLinks, len(linksAgain))
}

func TestLoadUIConcurrentRequests(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping load test in short mode")
	}
	te := newLoadEnv(t)
	require.Equal(t, 0, te.run("init", "--harness", "agents"))
	te.write("go.mod", "module example.com/load\n\ngo 1.24.0\n")
	te.write("main.go", "package main\n\nfunc main() { helper() }\n\nfunc helper() {}\n")
	require.Equal(t, 0, te.run("graph", "update", "."))
	_, _, err := te.app.saveMemory(te.root, saveMemoryOpts{Text: "Existing seed record", Kind: "fact", Scope: "project", Topic: "seed"})
	require.NoError(t, err)

	srv := &uiServer{a: te.app, root: te.root, token: "load-test-token"}
	do := func(method, path string, body any, token string) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			data, _ := json.Marshal(body)
			rdr = bytes.NewReader(data)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Host = "127.0.0.1:7331"
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("X-ICM-Token", token)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	reads := []string{"/", "/api/v1/status", "/api/v1/memory?scope=all", "/api/v1/conflicts", "/api/v1/handoffs",
		"/api/v1/stages", "/api/v1/skills", "/api/v1/knowledge", "/api/v1/graph", "/api/v1/sessions",
		"/api/v1/ai/status", "/api/v1/ai/proposals", "/api/v1/ai/audit"}
	const readers = 10
	const rounds = 12
	const writers = 4
	const writes = 5
	var wg sync.WaitGroup
	errs := make(chan error, readers*rounds+writers*writes+4)

	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func(r int) {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				path := reads[(r+i)%len(reads)]
				rec := do(http.MethodGet, path, nil, "")
				if rec.Code != http.StatusOK {
					errs <- fmt.Errorf("GET %s -> %d: %s", path, rec.Code, rec.Body.String())
					return
				}
				if strings.HasPrefix(path, "/api/v1/") && !jsonValidBytes(rec.Body.Bytes()) {
					errs <- fmt.Errorf("GET %s returned invalid JSON", path)
					return
				}
			}
		}(r)
	}
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < writes; i++ {
				text := fmt.Sprintf("Concurrent UI record writer %d item %d", w, i)
				rec := do(http.MethodPost, "/api/v1/memory", map[string]any{"text": text, "kind": "fact", "scope": "project", "topic": "load"}, "load-test-token")
				if rec.Code != http.StatusCreated {
					errs <- fmt.Errorf("POST memory -> %d: %s", rec.Code, rec.Body.String())
					return
				}
			}
		}(w)
	}
	for c := 0; c < 2; c++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := do(http.MethodPost, "/api/v1/conflicts/check", map[string]any{}, "load-test-token")
			if rec.Code != http.StatusOK {
				errs <- fmt.Errorf("POST conflicts/check -> %d: %s", rec.Code, rec.Body.String())
			}
		}()
	}
	start := time.Now()
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	t.Logf("UI API load: %d reads, %d writes, 2 scans in %s", readers*rounds, writers*writes, time.Since(start))

	recs := te.app.listMemory(te.root, "project", "", "", "", "active")
	assert.Equal(t, 1+writers*writes, len(recs))
	for w := 0; w < writers; w++ {
		for i := 0; i < writes; i++ {
			assert.Contains(t, readLoadFile(te, "graphify-out/memory/LESSONS.md"), fmt.Sprintf("Concurrent UI record writer %d item %d", w, i))
		}
	}
	// Conflict links and lesson file stay well-formed after concurrent writes.
	_, err = te.app.readLinks(te.root)
	require.NoError(t, err)
	assert.NotContains(t, readLoadFile(te, "graphify-out/memory/LESSONS.md"), "\x00")
}

func TestLoadConcurrentMemoryWritesAndAudit(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping load test in short mode")
	}
	te := newLoadEnv(t)
	require.Equal(t, 0, te.run("init", "--harness", "agents"))
	const writers = 8
	const perWriter = 10
	const auditWriters = 4
	const auditPerWriter = 15
	var wg sync.WaitGroup
	errs := make(chan error, writers*perWriter+auditWriters*auditPerWriter+2)

	// The lesson lock waits about one second before it reports busy. Under a
	// slow filesystem this test retries a busy operation like a user would.
	retryBusy := func(fn func() error) error {
		var err error
		for attempt := 0; attempt < 100; attempt++ {
			err = fn()
			if !errors.Is(err, errLockBusy) {
				return err
			}
			time.Sleep(20 * time.Millisecond)
		}
		return err
	}
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				text := fmt.Sprintf("Parallel lesson writer %02d item %02d", w, i)
				var rec memRecord
				var created bool
				if err := retryBusy(func() error {
					var err error
					rec, created, err = te.app.saveMemory(te.root, saveMemoryOpts{Text: text, Kind: "decision", Scope: "project", Topic: "parallel"})
					if err == nil && !created {
						err = fmt.Errorf("save %q was not created", text)
					}
					return err
				}); err != nil {
					errs <- fmt.Errorf("save %q: %w", text, err)
					return
				}
				if i%3 == 0 {
					if err := retryBusy(func() error {
						_, err := te.app.pinMemory(te.root, rec.ID, true)
						return err
					}); err != nil {
						errs <- fmt.Errorf("pin %s: %w", rec.ID, err)
						return
					}
				}
				if err := retryBusy(func() error {
					_, err := te.app.editMemory(te.root, rec.ID, text+" (edited)")
					return err
				}); err != nil {
					errs <- fmt.Errorf("edit %s: %w", rec.ID, err)
					return
				}
			}
		}(w)
	}
	for w := 0; w < auditWriters; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < auditPerWriter; i++ {
				e := aiAuditEntry{Job: "summary", Session: fmt.Sprintf("load-%d-%d", w, i), Provider: "command", Status: "ok", CharsSent: 42}
				// The repository mutation lock is non-blocking by design, so a
				// short retry loop models a caller that waits its turn.
				var err error
				for attempt := 0; attempt < 300; attempt++ {
					if err = te.app.appendAIAudit(te.root, e); err == nil {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				if err != nil {
					errs <- fmt.Errorf("audit %d/%d: %w", w, i, err)
					return
				}
			}
		}(w)
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := te.app.checkConflicts(te.root, true); err != nil {
			errs <- err
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := te.app.checkConflicts(te.root, true); err != nil {
			errs <- err
		}
	}()
	start := time.Now()
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	t.Logf("concurrent writes: %d memory saves + edits + pins, %d audit lines in %s", writers*perWriter, auditWriters*auditPerWriter, time.Since(start))

	recs := te.app.listMemory(te.root, "project", "", "", "", "active")
	require.Len(t, recs, writers*perWriter)
	seen := map[string]bool{}
	for _, r := range recs {
		seen[r.Text] = true
	}
	for w := 0; w < writers; w++ {
		for i := 0; i < perWriter; i++ {
			text := fmt.Sprintf("Parallel lesson writer %02d item %02d (edited)", w, i)
			assert.True(t, seen[text], "missing record %q", text)
		}
	}
	hist := te.app.memoryHistory(te.root, recs[0].ID)
	assert.NotEmpty(t, hist)
	auditData, err := os.ReadFile(te.app.aiAuditPath(te.root))
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(auditData)), "\n")
	require.Len(t, lines, auditWriters*auditPerWriter, "every concurrent audit append must survive")
	for _, line := range lines {
		var entry aiAuditEntry
		require.NoError(t, json.Unmarshal([]byte(line), &entry), "bad audit line: %s", line)
	}
	_, err = te.app.readLinks(te.root)
	require.NoError(t, err)
}

func TestLoadConcurrentBinaryProcesses(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping load test in short mode")
	}
	c := newCLIRunner(t)
	require.Equal(t, 0, c.run(c.repo, nil, "init", "--harness", "agents").exitCode)

	const workers = 6
	const perWorker = 2
	var wg sync.WaitGroup
	errs := make(chan error, workers*perWorker*2)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				res := c.run(c.repo, nil, "remember", "--kind", "fact", "--topic", "procs", fmt.Sprintf("Process writer %d item %d", w, i))
				if res.exitCode != 0 {
					errs <- fmt.Errorf("remember %d/%d: %s", w, i, res.stderr)
					return
				}
				if r := c.run(c.repo, nil, "recall", "--scope", "all", "--json"); r.exitCode != 0 {
					errs <- fmt.Errorf("recall %d/%d: %s", w, i, r.stderr)
					return
				}
			}
		}(w)
	}
	start := time.Now()
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	elapsed := time.Since(start)
	t.Logf("binary load: %d remember + %d recall processes in %s", workers*perWorker, workers*perWorker, elapsed)
	assert.Less(t, elapsed, 60*time.Second)
	res := c.run(c.repo, nil, "recall", "--scope", "all", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var out struct {
		Count   int         `json:"count"`
		Records []memRecord `json:"records"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &out))
	assert.Equal(t, workers*perWorker, out.Count)
}

// --- Benchmarks ---

func newMemoryBenchEnv(b *testing.B, records int) (*app, string) {
	b.Helper()
	a := &app{
		fs:     aferoFS{afero.NewMemMapFs()},
		stdout: io.Discard,
		stderr: io.Discard,
		now:    func() time.Time { return time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) },
		homeDir: func() (string, error) {
			return "/home", nil
		},
		getenv: func(string) string { return "" },
	}
	root := "/repo"
	var sb strings.Builder
	sb.WriteString("# Lessons Learned\n\n")
	for i := 0; i < records; i++ {
		fmt.Fprintf(&sb, "- [2026-12-15 10:00:00] [id:%06x] [kind:decision] [topic:caching] lesson number %05d about caching layer\n", i+1, i)
	}
	if err := a.fs.MkdirAll("/repo/graphify-out/memory", 0o755); err != nil {
		b.Fatal(err)
	}
	if err := a.fs.WriteFile("/repo/graphify-out/memory/LESSONS.md", []byte(sb.String()), 0o644); err != nil {
		b.Fatal(err)
	}
	return a, root
}

func BenchmarkMemoryListSearch(b *testing.B) {
	a, root := newMemoryBenchEnv(b, 2000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := a.listMemory(root, "project", "caching", "", "", "active"); len(got) != 2000 {
			b.Fatalf("got %d", len(got))
		}
	}
}

func BenchmarkMemorySave(b *testing.B) {
	a, root := newMemoryBenchEnv(b, 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		text := fmt.Sprintf("benchmark saved decision %d", i)
		if _, created, err := a.saveMemory(root, saveMemoryOpts{Text: text, Kind: "decision", Scope: "project", Topic: "bench"}); err != nil || !created {
			b.Fatalf("save: created=%v err=%v", created, err)
		}
	}
}

func BenchmarkConflictCheck(b *testing.B) {
	a, root := newMemoryBenchEnv(b, 0)
	// The default cap keeps 100 lines, so seed 49 opposite pairs with unique
	// subjects and file references.
	for i := 0; i < 49; i++ {
		subject := fmt.Sprintf("RedisCache%02d", i)
		for _, text := range []string{
			fmt.Sprintf("Use %s in pkg/cache%d.go for session data", subject, i),
			fmt.Sprintf("Do not use %s in pkg/cache%d.go for session data", subject, i),
		} {
			if _, _, err := a.saveMemory(root, saveMemoryOpts{Text: text, Kind: "decision", Scope: "project", Topic: "cache"}); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		findings, err := a.checkConflicts(root, false)
		if err != nil {
			b.Fatal(err)
		}
		if len(findings) < 40 {
			b.Fatalf("got %d findings", len(findings))
		}
	}
}

func BenchmarkUIStatusEndpoint(b *testing.B) {
	a, root := newMemoryBenchEnv(b, 500)
	srv := &uiServer{a: a, root: root, token: "bench-token"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
		req.Host = "127.0.0.1:7331"
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
	}
}

func newHandoffBenchEnv(b *testing.B, seeded int) (*app, string) {
	b.Helper()
	a := &app{
		fs:      aferoFS{afero.NewMemMapFs()},
		stdout:  io.Discard,
		stderr:  io.Discard,
		now:     func() time.Time { return time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) },
		homeDir: func() (string, error) { return "/home", nil },
		getenv:  func(string) string { return "" },
	}
	root := "/repo"
	if err := a.fs.MkdirAll(filepath.Join(root, "icm", "handoffs"), 0o755); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < seeded; i++ {
		if _, err := a.createHandoff(root, "project", "bench", fmt.Sprintf("bench goal %d", i), ""); err != nil {
			b.Fatal(err)
		}
	}
	return a, root
}

func BenchmarkHandoffCreate(b *testing.B) {
	a, root := newHandoffBenchEnv(b, 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := a.createHandoff(root, "project", "bench", fmt.Sprintf("new goal %d", i), ""); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHandoffList(b *testing.B) {
	a, root := newHandoffBenchEnv(b, 50)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := a.listHandoffs(root, "project", "open"); len(got) != 50 {
			b.Fatalf("list returned %d", len(got))
		}
	}
}
