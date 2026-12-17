package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func lessonsPath(root string) string {
	return filepath.Join(root, "graphify-out", "memory", "LESSONS.md")
}

// sanitizeLessonField trims outer space and replaces line breaks with spaces.
func sanitizeLessonField(s string) string {
	s = strings.TrimSpace(s)
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
}

func formatLessonEntry(ts time.Time, text, stage string) string {
	stageLabel := ""
	if stage != "" {
		stageLabel = " [" + stage + "]"
	}
	return fmt.Sprintf("- [%s]%s %s", ts.Format("2006-01-02 15:04:05"), stageLabel, text)
}

// parseLessonLine splits a lesson line into text and optional stage.
func parseLessonLine(line string) (text, stage string, ok bool) {
	if !strings.HasPrefix(line, "- [") {
		return "", "", false
	}
	idx := strings.Index(line, "] ")
	if idx < 0 {
		return "", "", false
	}
	rest := line[idx+2:]
	if strings.HasPrefix(rest, "[") {
		end := strings.Index(rest, "] ")
		if end < 0 {
			return "", "", false
		}
		stage = rest[1:end]
		rest = rest[end+2:]
	}
	return rest, stage, true
}

// appendLessonMax appends a lesson to graphify-out/memory/LESSONS.md and
// caps the file. It keeps the header, avoids exact duplicates, and returns
// whether a new entry was written. It does not refresh the graph.
func (a *app) appendLessonMax(root, text, stage string, maxLines int) (string, bool, error) {
	text = sanitizeLessonField(text)
	if text == "" {
		return "", false, fmt.Errorf("lesson text is required")
	}
	stage = sanitizeLessonField(stage)
	if maxLines <= 0 || maxLines > 100 {
		maxLines = 100
	}
	if maxLines < 3 {
		maxLines = 3
	}

	p := lessonsPath(root)
	content := "# Lessons Learned\n\n"
	if data, err := a.fs.ReadFile(p); err == nil {
		content = string(data)
	} else if !os.IsNotExist(err) {
		return "", false, err
	}

	entry := formatLessonEntry(a.now(), text, stage)
	existing := strings.Split(content, "\n")
	duplicate := false
	for _, line := range existing {
		if line == entry {
			duplicate = true
			break
		}
	}
	if !duplicate {
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += entry + "\n"
	}

	// Cap lines, keeping the two header lines.
	body := strings.TrimSuffix(content, "\n")
	if body != "" {
		lines := strings.Split(body, "\n")
		if len(lines) > maxLines {
			lines = append(append([]string{}, lines[:2]...), lines[len(lines)-(maxLines-2):]...)
			content = strings.Join(lines, "\n") + "\n"
		}
	}

	if err := a.writeFileAtomic(p, []byte(content), 0o644); err != nil {
		return "", false, err
	}
	return p, !duplicate, nil
}

// saveLesson appends a lesson to graphify-out/memory/LESSONS.md.
// It keeps the header, avoids exact duplicates, keeps the last 100 lines,
// and refreshes the graph best-effort.
func (a *app) saveLesson(root, text, stage string) (string, error) {
	p, _, err := a.appendLessonMax(root, text, stage, 100)
	if err != nil {
		return "", err
	}
	a.refreshGraph(root)
	return p, nil
}

func (a *app) cmdRemember(root string, args []string) int {
	if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
		fmt.Fprintln(a.stderr, "error: lesson text is required")
		fmt.Fprintln(a.stderr, "usage: icm remember \"lesson text\" [stage]")
		return 2
	}
	stage := ""
	if len(args) > 1 {
		stage = args[1]
	}
	p, err := a.saveLesson(root, args[0], stage)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Auto-saved lesson to %s\n", p)
	return 0
}

func (a *app) cmdRecall(root string) int {
	data, err := a.fs.ReadFile(lessonsPath(root))
	if err != nil {
		fmt.Fprintln(a.stdout, "(no lessons yet)")
		return 0
	}
	fmt.Fprint(a.stdout, string(data))
	return 0
}

func (a *app) cmdGuide(root string) int {
	fmt.Fprintln(a.stdout, "=== ICM GUIDE: Normal workflow with auto-memory and auto-cleanup ===")
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "[1] Reading ICM folders...")
	for _, f := range icmFolders {
		if _, err := a.fs.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err == nil {
			fmt.Fprintf(a.stdout, "  -> icm/%s/CONTEXT.md\n", f.name)
		}
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "[2] Auto-saving lesson for 01-problem stage...")
	if _, err := a.saveLesson(root, "Read ICM 01-problem: defined goal and constraints", "01-problem"); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "[3] Auto-save lesson for 02-planning stage...")
	if _, err := a.saveLesson(root, "Read ICM 02-planning: chose numbered folder approach", "02-planning"); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "[4] Auto-cleaning stale artifacts...")
	removed, err := a.cleanRoot(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if len(removed) == 0 {
		fmt.Fprintln(a.stdout, "Auto-cleanup: no stale artifacts found")
	} else {
		fmt.Fprintf(a.stdout, "Auto-cleanup removed %d stale artifact(s):\n", len(removed))
		for _, r := range removed {
			fmt.Fprintf(a.stdout, "  - %s\n", r)
		}
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "=== ICM GUIDE COMPLETE ===")
	return 0
}
