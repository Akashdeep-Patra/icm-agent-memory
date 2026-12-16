package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func lessonsPath(root string) string {
	return filepath.Join(root, "graphify-out", "memory", "LESSONS.md")
}

// saveLesson appends a lesson to graphify-out/memory/LESSONS.md.
// It keeps the header, avoids exact duplicates, and keeps the last 100 lines.
func (a *app) saveLesson(root, text, stage string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("lesson text is required")
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " ")
	stage = strings.TrimSpace(stage)
	stage = strings.ReplaceAll(strings.ReplaceAll(stage, "\r", " "), "\n", " ")

	p := lessonsPath(root)
	if err := a.fs.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if _, err := a.fs.Stat(p); os.IsNotExist(err) {
		if err := a.fs.WriteFile(p, []byte("# Lessons Learned\n\n"), 0o644); err != nil {
			return "", err
		}
	}

	data, err := a.fs.ReadFile(p)
	if err != nil {
		return "", err
	}
	content := string(data)

	timestamp := a.now().Format("2006-01-02 15:04:05")
	stageLabel := ""
	if stage != "" {
		stageLabel = " [" + stage + "]"
	}
	entry := fmt.Sprintf("- [%s]%s %s", timestamp, stageLabel, text)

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

	// Cap at the last 100 lines, keeping the two header lines.
	body := strings.TrimSuffix(content, "\n")
	if body != "" {
		lines := strings.Split(body, "\n")
		if len(lines) > 100 {
			lines = append(append([]string{}, lines[:2]...), lines[len(lines)-98:]...)
			content = strings.Join(lines, "\n") + "\n"
		}
	}

	if err := a.fs.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", err
	}

	a.refreshGraphify(root)
	return p, nil
}

func (a *app) refreshGraphify(root string) {
	if a.getenv("ICM_SKIP_GRAPHIFY") == "1" {
		return
	}
	if _, err := a.lookPath("graphify"); err != nil {
		return
	}
	_ = a.runCmd("graphify", "update", root, "--no-cluster")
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
