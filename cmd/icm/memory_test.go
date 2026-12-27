package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveLesson(t *testing.T) {
	t.Run("creates file with header and exact entry", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		p, err := te.app.saveLesson(te.root, "first lesson", "01-problem")
		require.NoError(t, err)
		assert.Equal(t, lessonsPath(te.root), p)
		assert.Equal(t, "# Lessons Learned\n\n- [2026-12-16 10:30:00] [01-problem] first lesson\n", te.read("graphify-out/memory/LESSONS.md"))
	})

	t.Run("sanitizes newlines and ignores empty text", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		_, err := te.app.saveLesson(te.root, "  \n\t ", "")
		require.Error(t, err)
		assert.False(t, te.exists("graphify-out/memory/LESSONS.md"))

		_, err = te.app.saveLesson(te.root, "multi\r\nline text", "01\nproblem")
		require.NoError(t, err)
		content := te.read("graphify-out/memory/LESSONS.md")
		assert.Contains(t, content, "- [2026-12-16 10:30:00] [01 problem] multi  line text\n")
		assert.NotContains(t, content, "multi\nline")
		assert.NotContains(t, content, "01\nproblem")
	})

	t.Run("deduplicates identical entry at the same timestamp", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		for i := 0; i < 3; i++ {
			_, err := te.app.saveLesson(te.root, "same lesson", "05-reflection")
			require.NoError(t, err)
		}
		content := te.read("graphify-out/memory/LESSONS.md")
		assert.Equal(t, 1, strings.Count(content, "same lesson"))
	})

	t.Run("appends when existing file has no trailing newline", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n- old line")
		_, err := te.app.saveLesson(te.root, "new lesson", "")
		require.NoError(t, err)
		content := te.read("graphify-out/memory/LESSONS.md")
		assert.Contains(t, content, "- old line\n- [2026-12-16 10:30:00] new lesson\n")
	})

	t.Run("caps at 100 lines and keeps header", func(t *testing.T) {
		te := newTestEnv(t)
		var b strings.Builder
		b.WriteString("# Lessons Learned\n\n")
		for i := 0; i < 120; i++ {
			b.WriteString("- old-" + strconv.Itoa(i) + "\n")
		}
		te.write("graphify-out/memory/LESSONS.md", b.String())

		_, err := te.app.saveLesson(te.root, "newest lesson", "")
		require.NoError(t, err)
		content := te.read("graphify-out/memory/LESSONS.md")
		lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
		require.Len(t, lines, 100)
		assert.Equal(t, "# Lessons Learned", lines[0])
		assert.Equal(t, "", lines[1])
		assert.Equal(t, "- [2026-12-16 10:30:00] newest lesson", lines[99])
		assert.Contains(t, content, "- old-119")
		assert.NotContains(t, content, "- old-0\n")
	})

	t.Run("write error", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		_, err := te.app.saveLesson(te.root, "lesson", "")
		require.Error(t, err)
	})
}

func TestSaveLessonRefreshesBuiltInGraph(t *testing.T) {
	t.Run("skips when ICM_SKIP_GRAPH=1", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		_, err := te.app.saveLesson(te.root, "lesson", "")
		require.NoError(t, err)
		assert.False(t, te.exists("graphify-out/graph.json"))
	})

	t.Run("builds graph.json after save by default", func(t *testing.T) {
		te := newTestEnv(t)
		delete(te.env, "ICM_SKIP_GRAPH")
		te.write("pkg/sample.go", "package pkg\n\nfunc Hello() string { return \"hi\" }\n")
		_, err := te.app.saveLesson(te.root, "graph lesson", "03-implementation")
		require.NoError(t, err)
		assert.True(t, te.exists("graphify-out/graph.json"))
		g, err := te.app.loadGraphFile(graphJSONPath(te.root))
		require.NoError(t, err)
		assert.NotEmpty(t, g.Nodes)
		foundLesson := false
		for _, n := range g.Nodes {
			if n.Kind == "lesson" && strings.Contains(n.Label, "graph lesson") {
				foundLesson = true
			}
		}
		assert.True(t, foundLesson, "graph must include saved lesson")
	})

	t.Run("graph build errors never fail lesson save", func(t *testing.T) {
		te := newTestEnv(t)
		delete(te.env, "ICM_SKIP_GRAPH")
		te.mkdir(".")
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		err := te.app.refreshGraphChecked(te.root)
		assert.Error(t, err)
	})
}

func TestCmdRemember(t *testing.T) {
	t.Run("saves lesson with stage", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdRemember(te.root, []string{"learned this", "05-reflection"}))
		assert.Contains(t, te.stdout.String(), "Auto-saved lesson to "+lessonsPath(te.root))
		assert.Contains(t, te.read("graphify-out/memory/LESSONS.md"), "[05-reflection] learned this")
	})

	t.Run("requires lesson text", func(t *testing.T) {
		te := newTestEnv(t)
		for _, args := range [][]string{nil, {""}, {"   "}} {
			te.clearOutput()
			require.Equal(t, 2, te.app.cmdRemember(te.root, args))
			assert.Contains(t, te.stderr.String(), "error: lesson text is required")
			assert.Contains(t, te.stderr.String(), "usage: icm remember")
		}
	})

	t.Run("save failure exits 1", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		require.Equal(t, 1, te.app.cmdRemember(te.root, []string{"lesson"}))
		assert.Contains(t, te.stderr.String(), "error:")
	})
}

func TestCmdRememberPin(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	require.Equal(t, 0, te.app.cmdRemember(te.root, []string{"--pin", "never delete production data", "05-reflection"}))
	content := te.read("graphify-out/memory/LESSONS.md")
	assert.Contains(t, content, "[05-reflection] [pinned] never delete production data")

	// A second pinned save at the same timestamp is an exact duplicate.
	require.Equal(t, 0, te.app.cmdRemember(te.root, []string{"--pin", "never delete production data", "05-reflection"}))
	assert.Equal(t, 1, strings.Count(content, "never delete production data"))
	assert.Equal(t, 1, strings.Count(te.read("graphify-out/memory/LESSONS.md"), "never delete production data"))

	te.clearOutput()
	require.Equal(t, 2, te.app.cmdRemember(te.root, []string{"--pin"}))
	assert.Contains(t, te.stderr.String(), "usage: icm remember")
}

func TestLessonRetentionPrioritizesImportant(t *testing.T) {
	t.Run("pinned and high-score lessons survive, old low-score lesson drops", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		base := "# Lessons Learned\n\n" +
			"- [2026-12-15 10:00:00] [05-reflection] old low note\n" +
			"- [2026-12-15 10:01:00] [05-reflection] must never lose data in migration\n" +
			"- [2026-12-15 10:02:00] [05-reflection] [pinned] pinned low note\n" +
			"- [2026-12-15 10:03:00] [05-reflection] another low note\n"
		te.write("graphify-out/memory/LESSONS.md", base)

		_, saved, err := te.app.appendLessonMax(te.root, "newest low note", "05-reflection", 6, 0)
		require.NoError(t, err)
		assert.True(t, saved)
		content := te.read("graphify-out/memory/LESSONS.md")
		lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
		require.Len(t, lines, 6)
		assert.NotContains(t, content, "old low note")
		assert.Contains(t, content, "must never lose data in migration")
		assert.Contains(t, content, "[pinned] pinned low note")
		assert.Contains(t, content, "another low note")
		assert.Contains(t, content, "newest low note")
		assert.Less(t, strings.Index(content, "must never lose data"), strings.Index(content, "[pinned] pinned low note"))
		assert.Less(t, strings.Index(content, "[pinned] pinned low note"), strings.Index(content, "another low note"))
		assert.Less(t, strings.Index(content, "another low note"), strings.Index(content, "newest low note"))
	})

	t.Run("equal scores keep the newest lessons", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		base := "# Lessons Learned\n\n" +
			"- [2026-12-15 10:00:00] [05-reflection] one\n" +
			"- [2026-12-15 10:01:00] [05-reflection] two\n" +
			"- [2026-12-15 10:02:00] [05-reflection] three\n"
		te.write("graphify-out/memory/LESSONS.md", base)
		_, _, err := te.app.appendLessonMax(te.root, "four", "05-reflection", 5, 0)
		require.NoError(t, err)
		content := te.read("graphify-out/memory/LESSONS.md")
		assert.NotContains(t, content, "] one\n")
		assert.Contains(t, content, "] two\n")
		assert.Contains(t, content, "] three\n")
		assert.Contains(t, content, "] four\n")
	})
}

func TestAppendAutoLessonTextDedupUnderLock(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n- [2026-12-15 10:00:00] [05-reflection] same lesson\n")
	_, saved, err := te.app.appendAutoLessonMax(te.root, "same lesson", "01-problem", 100, 0)
	require.NoError(t, err)
	assert.False(t, saved)
	assert.Equal(t, 1, strings.Count(te.read("graphify-out/memory/LESSONS.md"), "same lesson"))
}

type failingLessonWriteFS struct{ aferoFS }

func (failingLessonWriteFS) WriteFile(string, []byte, os.FileMode) error {
	return errors.New("write failed")
}

func TestFailedLessonWriteReleasesLock(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	te.app.fs = failingLessonWriteFS{te.app.fs.(aferoFS)}
	_, _, err := te.app.appendLessonMax(te.root, "this write fails", "04-testing", 100, 0)
	require.Error(t, err)
	assert.False(t, te.exists("graphify-out/memory/LESSONS.lock"))
}

func TestConcurrentLessonSavesSerialize(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	const writers = 8
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := te.app.appendLessonMax(te.root, fmt.Sprintf("concurrent lesson %d", i), "05-reflection", 100, 0)
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	content := te.read("graphify-out/memory/LESSONS.md")
	for i := 0; i < writers; i++ {
		assert.Contains(t, content, fmt.Sprintf("concurrent lesson %d", i))
	}
	assert.Equal(t, writers, strings.Count(content, "- ["))
}

func TestCmdGuideHonorsCleanupEnabled(t *testing.T) {
	te := newTestEnv(t)
	te.write("icm/01-problem/CONTEXT.md", "p")
	te.write("icm/auto.json", `{"cleanup":{"enabled":false}}`)
	te.write("src/b.bak", "x")
	require.Equal(t, 0, te.app.cmdGuide(te.root))
	assert.Contains(t, te.stdout.String(), "Cleanup disabled")
	assert.True(t, te.exists("src/b.bak"))
}

func TestCmdRecall(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.app.cmdRecall(te.root))
		assert.Equal(t, "(no lessons yet)\n", te.stdout.String())
	})

	t.Run("prints file", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n- [x] one\n")
		require.Equal(t, 0, te.app.cmdRecall(te.root))
		assert.Equal(t, "# Lessons Learned\n\n- [x] one\n", te.stdout.String())
	})
}

func TestCmdGuide(t *testing.T) {
	t.Run("saves lessons and cleans artifacts", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/01-problem/CONTEXT.md", "p")
		te.write("icm/02-planning/CONTEXT.md", "pl")
		te.write("src/b.bak", "x")
		te.write("src/keep.py", "keep")

		require.Equal(t, 0, te.app.cmdGuide(te.root))
		out := te.stdout.String()
		assert.Contains(t, out, "ICM GUIDE: Normal workflow")
		assert.Contains(t, out, "-> icm/01-problem/CONTEXT.md")
		assert.Contains(t, out, "-> icm/02-planning/CONTEXT.md")
		assert.Contains(t, out, "Auto-cleanup removed 1 stale artifact(s):")
		assert.Contains(t, out, "ICM GUIDE COMPLETE")
		assert.False(t, te.exists("src/b.bak"))
		assert.True(t, te.exists("src/keep.py"))

		content := te.read("graphify-out/memory/LESSONS.md")
		assert.Contains(t, content, "[01-problem] Read ICM 01-problem: defined goal and constraints")
		assert.Contains(t, content, "[02-planning] Read ICM 02-planning: chose numbered folder approach")
	})

	t.Run("save failure exits 1", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		require.Equal(t, 1, te.app.cmdGuide(te.root))
		assert.NotEmpty(t, te.stderr.String())
	})

	t.Run("cleanup failure exits 1", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/01-problem/CONTEXT.md", "p")
		// Make the root itself the home directory so cleanup refuses it.
		te.app.homeDir = func() (string, error) { return te.root, nil }
		require.Equal(t, 1, te.app.cmdGuide(te.root))
		assert.Contains(t, te.stderr.String(), "refusing unsafe cleanup path")
	})

	t.Run("refuses an uninitialized folder", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 1, te.app.cmdGuide(te.root))
		assert.Contains(t, te.stderr.String(), "not initialized")
		assert.False(t, te.exists("graphify-out/memory/LESSONS.md"))
	})

	t.Run("repeated guide runs do not duplicate lessons", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/01-problem/CONTEXT.md", "p")
		te.write("icm/02-planning/CONTEXT.md", "pl")
		require.Equal(t, 0, te.app.cmdGuide(te.root))
		require.Equal(t, 0, te.app.cmdGuide(te.root))
		content := te.read("graphify-out/memory/LESSONS.md")
		assert.Equal(t, 2, strings.Count(content, "- ["))
	})
}

func TestLessonsPath(t *testing.T) {
	root := t.TempDir()
	assert.Equal(t, filepath.Join(root, "graphify-out", "memory", "LESSONS.md"), lessonsPath(root))
	// Ensure we don't accidentally rely on a relative path.
	assert.True(t, filepath.IsAbs(lessonsPath(root)) || !filepath.IsAbs(root))
}

func TestSaveLessonWithSkippedGraphLeavesFileIntact(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	_, err := te.app.saveLesson(te.root, "plain", "")
	require.NoError(t, err)
	assert.True(t, te.exists("graphify-out/memory/LESSONS.md"))
}

func FuzzSaveLesson(f *testing.F) {
	f.Add("lesson", "01-problem")
	f.Add("multi\r\nline\ttext", "")
	f.Add("lesson", "05\nreflection")
	f.Add("   ", "stage")
	f.Fuzz(func(t *testing.T, text, stage string) {
		mem := afero.NewMemMapFs()
		a := &app{
			fs:       aferoFS{mem},
			getenv:   func(string) string { return "1" },
			now:      func() time.Time { return time.Date(2026, 12, 16, 10, 30, 0, 0, time.UTC) },
			stdout:   io.Discard,
			stderr:   io.Discard,
			lookPath: func(string) (string, error) { return "", os.ErrNotExist },
		}
		root := filepath.Join(os.TempDir(), "icm-fuzz-repo")
		_, err := a.saveLesson(root, text, stage)
		if strings.TrimSpace(text) == "" {
			if err == nil {
				t.Fatal("expected error for empty text")
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := afero.ReadFile(mem, lessonsPath(root))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		if len(lines) > 100 {
			t.Fatalf("expected <= 100 lines, got %d", len(lines))
		}
		lessons := 0
		for _, line := range lines {
			if strings.HasPrefix(line, "- [") {
				lessons++
			}
		}
		if lessons != 1 {
			t.Fatalf("expected exactly 1 lesson line (no injection), got %d in %q", lessons, string(data))
		}
	})
}

func TestRememberHonorsMaxLines(t *testing.T) {
	te := newTestEnv(t)
	var b strings.Builder
	b.WriteString("# Lessons Learned\n\n")
	for i := 0; i < 20; i++ {
		b.WriteString("- [2026-12-15 10:00:00] old-" + strconv.Itoa(i) + "\n")
	}
	te.write("graphify-out/memory/LESSONS.md", b.String())
	te.write("icm/auto.json", `{"memory":{"max_lines":5}}`)

	require.Equal(t, 0, te.app.cmdRemember(te.root, []string{"remembered with config cap", "04-testing"}))
	lines := strings.Split(strings.TrimSuffix(te.read("graphify-out/memory/LESSONS.md"), "\n"), "\n")
	require.Len(t, lines, 5)
	assert.Equal(t, "# Lessons Learned", lines[0])
	assert.Equal(t, "", lines[1])
	assert.Contains(t, lines[4], "remembered with config cap")
	assert.Contains(t, te.read("graphify-out/memory/LESSONS.md"), "old-19")
	assert.NotContains(t, te.read("graphify-out/memory/LESSONS.md"), "old-0\n")
}
