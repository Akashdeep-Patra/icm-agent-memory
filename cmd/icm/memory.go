package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func lessonsPath(root string) string {
	return filepath.Join(root, "graphify-out", "memory", "LESSONS.md")
}

// saveLesson appends a lesson to graphify-out/memory/LESSONS.md.
// It keeps the header, avoids exact duplicates, and keeps the last 100 lines.
func saveLesson(root, text, stage string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("lesson text is required")
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " ")

	p := lessonsPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(p); os.IsNotExist(err) {
		if err := os.WriteFile(p, []byte("# Lessons Learned\n\n"), 0o644); err != nil {
			return "", err
		}
	}

	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	content := string(data)

	timestamp := time.Now().Format("2006-01-02 15:04:05")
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

	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", err
	}

	refreshGraphify(root)
	return p, nil
}

func refreshGraphify(root string) {
	if os.Getenv("ICM_SKIP_GRAPHIFY") == "1" {
		return
	}
	if _, err := exec.LookPath("graphify"); err != nil {
		return
	}
	cmd := exec.Command("graphify", "update", root, "--no-cluster")
	_ = cmd.Run()
}

func cmdRemember(root string, args []string) int {
	if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
		fmt.Fprintln(os.Stderr, "error: lesson text is required")
		fmt.Fprintln(os.Stderr, "usage: icm remember \"lesson text\" [stage]")
		return 2
	}
	stage := ""
	if len(args) > 1 {
		stage = args[1]
	}
	p, err := saveLesson(root, args[0], stage)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Printf("Auto-saved lesson to %s\n", p)
	return 0
}

func cmdRecall(root string) int {
	data, err := os.ReadFile(lessonsPath(root))
	if err != nil {
		fmt.Println("(no lessons yet)")
		return 0
	}
	fmt.Print(string(data))
	return 0
}

func cmdGuide(root string) int {
	fmt.Println("=== ICM GUIDE: Normal workflow with auto-memory and auto-cleanup ===")
	fmt.Println()
	fmt.Println("[1] Reading ICM folders...")
	for _, f := range icmFolders {
		if _, err := os.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err == nil {
			fmt.Printf("  -> icm/%s/CONTEXT.md\n", f.name)
		}
	}
	fmt.Println()
	fmt.Println("[2] Auto-saving lesson for 01-problem stage...")
	if _, err := saveLesson(root, "Read ICM 01-problem: defined goal and constraints", "01-problem"); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Println()
	fmt.Println("[3] Auto-save lesson for 02-planning stage...")
	if _, err := saveLesson(root, "Read ICM 02-planning: chose numbered folder approach", "02-planning"); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Println()
	fmt.Println("[4] Auto-cleaning stale artifacts...")
	removed, err := cleanRoot(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if len(removed) == 0 {
		fmt.Println("Auto-cleanup: no stale artifacts found")
	} else {
		fmt.Printf("Auto-cleanup removed %d stale artifact(s):\n", len(removed))
		for _, r := range removed {
			fmt.Printf("  - %s\n", r)
		}
	}
	fmt.Println()
	fmt.Println("=== ICM GUIDE COMPLETE ===")
	return 0
}
