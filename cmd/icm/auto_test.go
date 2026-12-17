package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAutoConfigDefaultsAndOverrides(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")

	cfg, err := te.app.loadAutoConfig(te.root)
	require.NoError(t, err)
	assert.True(t, cfg.Enabled)
	assert.Equal(t, 1, cfg.Version)
	assert.Equal(t, []string{"commit_message"}, cfg.Memory.Sources)
	assert.Equal(t, 100, cfg.Memory.MaxLines)
	assert.True(t, cfg.Memory.RefreshGraph)
	assert.Equal(t, "05-reflection", cfg.Memory.DefaultStage)
	assert.Equal(t, []string{"*.pyc", "*.pyo", "*.bak", ".DS_Store"}, cfg.Cleanup.Patterns)
	assert.True(t, cfg.Cleanup.RemoveEmptyDirs)
	assert.True(t, cfg.Hooks.PostCommit)
	assert.False(t, cfg.Hooks.PostMerge)
	assert.Equal(t, "graphify-out/auto/audit.log", cfg.AuditLog)

	// Partial config keeps defaults for omitted fields.
	te.write("icm/auto.json", `{"enabled":false,"cleanup":{"min_age_minutes":5},"hooks":{"post_merge":true}}`)
	cfg, err = te.app.loadAutoConfig(te.root)
	require.NoError(t, err)
	assert.False(t, cfg.Enabled)
	assert.Equal(t, 5, cfg.Cleanup.MinAgeMinutes)
	assert.Equal(t, []string{"*.pyc", "*.pyo", "*.bak", ".DS_Store"}, cfg.Cleanup.Patterns)
	assert.True(t, cfg.Hooks.PostCommit)
	assert.True(t, cfg.Hooks.PostMerge)
}

func TestAutoConfigValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"bad json", `{"enabled":`, "invalid icm/auto.json"},
		{"bad version", `{"version":9}`, "unsupported auto config version"},
		{"unknown source", `{"memory":{"sources":["mystery"]}}`, "unknown memory source"},
		{"bad memory regex", `{"memory":{"patterns":["("]}}`, "invalid memory pattern"},
		{"bad cleanup pattern", `{"cleanup":{"patterns":["../*.bak"]}}`, "cleanup pattern"},
		{"bad cleanup glob", `{"cleanup":{"patterns":["["]}}`, "invalid cleanup pattern"},
		{"negative age", `{"cleanup":{"min_age_minutes":-1}}`, "min_age_minutes"},
		{"absolute exclude", `{"cleanup":{"exclude":["/tmp"]}}`, "cleanup exclude"},
		{"escaping audit log", `{"audit_log":"../escape.log"}`, "audit_log"},
		{"absolute audit log", `{"audit_log":"/tmp/audit.log"}`, "audit_log"},
		{"empty audit log", `{"audit_log":"  "}`, "audit_log path is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			te := newTestEnv(t)
			te.write("icm/auto.json", c.body)
			_, err := te.app.loadAutoConfig(te.root)
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestAutoConfigClampsMaxLines(t *testing.T) {
	te := newTestEnv(t)
	te.write("icm/auto.json", `{"memory":{"max_lines":500}}`)
	cfg, err := te.app.loadAutoConfig(te.root)
	require.NoError(t, err)
	assert.Equal(t, 100, cfg.Memory.MaxLines)

	te.write("icm/auto.json", `{"memory":{"max_lines":1}}`)
	cfg, err = te.app.loadAutoConfig(te.root)
	require.NoError(t, err)
	assert.Equal(t, 3, cfg.Memory.MaxLines)
}

func TestExtractLessonsAndStageMapping(t *testing.T) {
	cfg := defaultAutoConfig()

	msg := "Fix tests\r\n\r\nLesson: Run go test before commit\r\nlesson: keep implementation small\r\nLesson:   \r\nOther line\r\nLesson: Run go test before commit\r\n"
	lessons := extractLessons(cfg, msg)
	assert.Equal(t, []string{"Run go test before commit", "keep implementation small"}, lessons)

	assert.Equal(t, "04-testing", stageForLesson(cfg, "Run go test before commit"))
	assert.Equal(t, "03-implementation", stageForLesson(cfg, "keep implementation small"))
	assert.Equal(t, "05-reflection", stageForLesson(cfg, "something else"))

	cfg.Memory.StageMap = map[string]string{"cache": "01-problem"}
	cfg.Memory.Patterns = []string{`BUG:\s*(.+)`}
	assert.Equal(t, []string{"cache key collides"}, extractLessons(cfg, "BUG: cache key collides"))
	assert.Equal(t, "01-problem", stageForLesson(cfg, "cache key collides"))
}

func TestAutoRunSavesLessonsCleansAndAudits(t *testing.T) {
	te := newTestEnv(t)
	te.write("icm/01-problem/CONTEXT.md", "ctx")
	te.write(".git/COMMIT_EDITMSG", "Add feature\n\nLesson: Check planning stage decisions\nLesson: Keep implementation small\n")
	te.write("src/a.bak", "x")
	te.write("src/keep.go", "package src\n")
	te.write("src/__pycache__/a.pyc", "x")

	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run", "--trigger", "post-commit"}))
	out := te.stdout.String()
	assert.Contains(t, out, "lessons saved: 2")
	assert.Contains(t, out, "cleanup removed: 2")

	content := te.read("graphify-out/memory/LESSONS.md")
	assert.Contains(t, content, "[02-planning] Check planning stage decisions")
	assert.Contains(t, content, "[03-implementation] Keep implementation small")
	assert.False(t, te.exists("src/a.bak"))
	assert.False(t, te.exists("src/__pycache__"))
	assert.True(t, te.exists("src/keep.go"))
	assert.False(t, te.exists("graphify-out/auto.lock"))

	audit := te.read("graphify-out/auto/audit.log")
	lines := strings.Split(strings.TrimSpace(audit), "\n")
	require.Len(t, lines, 1)
	var entry autoAuditEntry
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &entry))
	assert.Equal(t, "post-commit", entry.Trigger)
	assert.Equal(t, []string{"Check planning stage decisions", "Keep implementation small"}, entry.Saved)
	assert.Len(t, entry.Removed, 2)
	assert.Contains(t, entry.Removed, te.path("src/a.bak"))

	// Rerun skips duplicates and writes a second audit line.
	te.clearOutput()
	te.write(".git/COMMIT_EDITMSG", "Same\n\nLesson: Keep implementation small\nLesson: New testing lesson\n")
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run"}))
	out = te.stdout.String()
	assert.Contains(t, out, "lessons saved: 1")
	assert.Contains(t, out, "lessons skipped: 1")
	assert.Contains(t, out, "duplicate")
	content = te.read("graphify-out/memory/LESSONS.md")
	assert.Equal(t, 1, strings.Count(content, "Keep implementation small"))
	assert.Contains(t, content, "New testing lesson")
	lines = strings.Split(strings.TrimSpace(te.read("graphify-out/auto/audit.log")), "\n")
	assert.Len(t, lines, 2)
}

func TestAutoRunJSONAndDryRun(t *testing.T) {
	te := newTestEnv(t)
	te.write(".git/COMMIT_EDITMSG", "Lesson: Dry run lesson\n")
	te.write("src/a.bak", "x")
	te.write("empty/deep/.keep", "")
	// Make an actually empty directory for dry-run prediction.
	te.mkdir("emptyreal")

	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run", "--trigger", "manual", "--dry-run", "--json"}))
	var res autoRunResult
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &res))
	assert.True(t, res.DryRun)
	assert.Equal(t, "manual", res.Trigger)
	assert.Equal(t, []string{"Dry run lesson"}, res.Saved)
	assert.Contains(t, res.Removed, te.path("src/a.bak"))
	assert.Contains(t, res.Removed, te.path("emptyreal")+" (empty)")

	// Nothing is changed, including lessons, files, lock, and audit log.
	assert.False(t, te.exists("graphify-out/memory/LESSONS.md"))
	assert.True(t, te.exists("src/a.bak"))
	assert.True(t, te.exists("emptyreal"))
	assert.False(t, te.exists("graphify-out/auto.lock"))
	assert.False(t, te.exists("graphify-out/auto/audit.log"))
}

func TestAutoRunDisabledAndEnvOverride(t *testing.T) {
	te := newTestEnv(t)
	te.write(".git/COMMIT_EDITMSG", "Lesson: Disabled lesson\n")
	te.write("src/a.bak", "x")

	te.env["ICM_AUTO"] = "0"
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run"}))
	assert.Contains(t, te.stdout.String(), "auto: disabled")
	assert.True(t, te.exists("src/a.bak"), "cleanup must not run when disabled")
	assert.False(t, te.exists("graphify-out/memory/LESSONS.md"))

	te.clearOutput()
	te.env["ICM_AUTO"] = "1"
	te.env["ICM_AUTO_DISABLE"] = "true"
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run", "--json"}))
	var res autoRunResult
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &res))
	assert.False(t, res.Enabled)
	assert.Empty(t, res.Saved)
	assert.True(t, te.exists("src/a.bak"))

	te.clearOutput()
	delete(te.env, "ICM_AUTO")
	delete(te.env, "ICM_AUTO_DISABLE")
	te.write("icm/auto.json", `{"enabled":false}`)
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run"}))
	assert.Contains(t, te.stdout.String(), "auto: disabled")
	assert.True(t, te.exists("src/a.bak"))
}

func TestAutoRunLockFile(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.write("graphify-out/auto.lock", "pid=1\n")

	require.Equal(t, 1, te.app.cmdAuto(te.root, []string{"run"}))
	assert.Contains(t, te.stderr.String(), "in progress")
	assert.True(t, te.exists("graphify-out/auto.lock"), "existing lock is not removed")

	// Dry-run does not need the lock.
	te.clearOutput()
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run", "--dry-run"}))
}

func TestAutoRunUsageErrors(t *testing.T) {
	te := newTestEnv(t)
	for _, args := range [][]string{
		{},
		{"bogus"},
		{"run", "--trigger"},
		{"run", "--trigger", "bogus"},
		{"run", "--unknown"},
		{"status", "--unknown"},
	} {
		te.clearOutput()
		got := te.app.cmdAuto(te.root, args)
		assert.Equal(t, 2, got, "args=%v stderr=%s", args, te.stderr.String())
		assert.NotEmpty(t, te.stderr.String())
	}
}

func TestAutoRunConfigErrorsAndWriteErrors(t *testing.T) {
	te := newTestEnv(t)
	te.write("icm/auto.json", `{"memory":{"patterns":["("]}}`)
	require.Equal(t, 1, te.app.cmdAuto(te.root, []string{"run"}))
	assert.Contains(t, te.stderr.String(), "invalid icm/auto.json")

	// Write errors are reported and exit 1.
	te2 := newTestEnv(t)
	te2.write(".git/COMMIT_EDITMSG", "Lesson: cannot write\n")
	te2.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
	require.Equal(t, 1, te2.app.cmdAuto(te2.root, []string{"run"}))
	assert.NotEmpty(t, te2.stderr.String())
}

func TestAutoRunCleanupConfigAgeExclusionsAndProtection(t *testing.T) {
	mem := afero.NewMemMapFs()
	te := newTestEnv(t)
	te.app.fs = aferoFS{mem}
	now := te.app.now()
	write := func(rel, body string, age time.Duration) {
		p := te.path(rel)
		require.NoError(t, mem.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, afero.WriteFile(mem, p, []byte(body), 0o644))
		require.NoError(t, mem.Chtimes(p, now.Add(-age), now.Add(-age)))
	}
	write("src/old.bak", "x", 2*time.Hour)
	write("src/new.bak", "x", 1*time.Minute)
	write("src/skip.tmp", "x", 1*time.Minute)
	write("excluded/old.bak", "x", 2*time.Hour)
	write("tracked/old.bak", "x", 2*time.Hour)
	write("icm/01-problem/old.bak", "x", 2*time.Hour)
	write("graphify-out/memory/old.bak", "x", 2*time.Hour)
	write(".git/old.bak", "x", 2*time.Hour)
	write("src/keep.go", "package src\n", 2*time.Hour)

	te.write("icm/auto.json", `{
  "cleanup": {
    "patterns": ["*.bak", "*.tmp"],
    "min_age_minutes": 30,
    "exclude": ["excluded"],
    "remove_empty_dirs": false
  }
}`)
	te.app.runOutput = func(name string, args ...string) ([]byte, error) {
		if name == "git" {
			return []byte("tracked/old.bak\x00"), nil
		}
		return nil, os.ErrNotExist
	}

	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run"}))
	out := te.stdout.String()
	assert.Contains(t, out, "cleanup removed: 1")
	assert.Contains(t, out, te.path("src/old.bak"))
	for _, rel := range []string{"src/old.bak"} {
		assert.False(t, te.exists(rel), "%s should be removed", rel)
	}
	for _, rel := range []string{
		"src/new.bak", "src/skip.tmp", "excluded/old.bak", "tracked/old.bak",
		"icm/01-problem/old.bak", "graphify-out/memory/old.bak", ".git/old.bak", "src/keep.go",
	} {
		assert.True(t, te.exists(rel), "%s must be kept", rel)
	}
}

func TestAutoRunRefusesUnsafeCleanupBase(t *testing.T) {
	te := newTestEnv(t)
	te.app.homeDir = func() (string, error) { return te.root, nil }
	te.write("src/a.bak", "x")
	require.Equal(t, 1, te.app.cmdAuto(te.root, []string{"run"}))
	assert.Contains(t, te.stderr.String(), "refusing unsafe cleanup path")
	assert.True(t, te.exists("src/a.bak"))
}

func TestAutoRunGraphRefresh(t *testing.T) {
	te := newTestEnv(t)
	delete(te.env, "ICM_SKIP_GRAPH")
	te.write("pkg/sample.go", "package pkg\n\nfunc Hello() string { return \"hi\" }\n")
	te.write(".git/COMMIT_EDITMSG", "Lesson: graph refresh lesson\n")

	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run"}))
	assert.True(t, te.exists("graphify-out/graph.json"))

	// ICM_SKIP_GRAPH=1 skips the graph refresh.
	te2 := newTestEnv(t)
	te2.write("pkg/sample.go", "package pkg\n\nfunc Hello() string { return \"hi\" }\n")
	te2.write(".git/COMMIT_EDITMSG", "Lesson: skipped graph lesson\n")
	require.Equal(t, 0, te2.app.cmdAuto(te2.root, []string{"run"}))
	assert.False(t, te2.exists("graphify-out/graph.json"))
}

func TestAutoRunCapFromConfig(t *testing.T) {
	te := newTestEnv(t)
	var b strings.Builder
	b.WriteString("# Lessons Learned\n\n")
	for i := 0; i < 20; i++ {
		b.WriteString("- [2026-12-15 10:00:00] old-" + string(rune('a'+i)) + "\n")
	}
	te.write("graphify-out/memory/LESSONS.md", b.String())
	te.write("icm/auto.json", `{"memory":{"max_lines":5}}`)
	te.write(".git/COMMIT_EDITMSG", "Lesson: newest\n")

	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"run"}))
	lines := strings.Split(strings.TrimSuffix(te.read("graphify-out/memory/LESSONS.md"), "\n"), "\n")
	require.Len(t, lines, 5)
	assert.Equal(t, "# Lessons Learned", lines[0])
	assert.Contains(t, lines[4], "newest")
}

func TestAutoEnableDisableAndStatus(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")

	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"disable"}))
	assert.Contains(t, te.stdout.String(), "auto: disabled")
	cfg, err := te.app.loadAutoConfig(te.root)
	require.NoError(t, err)
	assert.False(t, cfg.Enabled)
	assert.Contains(t, te.read("icm/auto.json"), `"enabled": false`)

	te.clearOutput()
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"enable"}))
	assert.Contains(t, te.stdout.String(), "auto: enabled")
	cfg, err = te.app.loadAutoConfig(te.root)
	require.NoError(t, err)
	assert.True(t, cfg.Enabled)

	// Disabling a custom config preserves other settings.
	te.write("icm/auto.json", `{"cleanup":{"min_age_minutes":7},"hooks":{"pre_push":true}}`)
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"disable"}))
	cfg, err = te.app.loadAutoConfig(te.root)
	require.NoError(t, err)
	assert.False(t, cfg.Enabled)
	assert.Equal(t, 7, cfg.Cleanup.MinAgeMinutes)
	assert.True(t, cfg.Hooks.PrePush)

	te.clearOutput()
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"status"}))
	out := te.stdout.String()
	assert.Contains(t, out, "auto: disabled")
	assert.Contains(t, out, "memory: on")
	assert.Contains(t, out, "cleanup: on")
	assert.Contains(t, out, "hooks: post-commit=absent")
	assert.Contains(t, out, "audit log: graphify-out/auto/audit.log")

	te.clearOutput()
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"status", "--json"}))
	var status map[string]any
	require.NoError(t, json.Unmarshal(te.stdout.Bytes(), &status))
	assert.Equal(t, false, status["enabled"])
	assert.Equal(t, false, status["config_enabled"])

	te.clearOutput()
	te.write("icm/auto.json", `{"enabled":true}`)
	te.env["ICM_AUTO"] = "off"
	require.Equal(t, 0, te.app.cmdAuto(te.root, []string{"status"}))
	assert.Contains(t, te.stdout.String(), "env override")
}

func TestAutoStatusErrorAndHelp(t *testing.T) {
	te := newTestEnv(t)
	te.write("icm/auto.json", `{bad`)
	require.Equal(t, 1, te.app.cmdAuto(te.root, []string{"status"}))
	require.Equal(t, 1, te.app.cmdAuto(te.root, []string{"enable"}))

	te2 := newTestEnv(t)
	require.Equal(t, 0, te2.app.cmdAuto(te2.root, []string{"help"}))
	assert.Contains(t, te2.stdout.String(), "icm auto")

	te3 := newTestEnv(t)
	te3.write("icm/auto.json", `{bad`)
	require.Equal(t, 1, te3.app.cmdAuto(te3.root, []string{"run"}))
}
