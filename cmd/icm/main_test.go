package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectFromEnv(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"CLAUDECODE": "1"}, "claude"},
		{map[string]string{"CLAUDE_CODE_ENTRYPOINT": "cli"}, "claude"},
		{map[string]string{"CURSOR_TRACE_ID": "abc"}, "cursor"},
		{map[string]string{"TERM_PROGRAM": "cursor"}, "cursor"},
		{map[string]string{"CODEX_HOME": "/tmp/x"}, "codex"},
		{map[string]string{"GEMINI_CLI": "1"}, "gemini"},
		{map[string]string{}, ""},
	}
	for _, c := range cases {
		got := detectFromEnv(func(k string) string { return c.env[k] })
		if got != c.want {
			t.Errorf("detectFromEnv(%v) = %q, want %q", c.env, got, c.want)
		}
	}
}

func TestSaveLessonDedupAndCap(t *testing.T) {
	t.Setenv("ICM_SKIP_GRAPHIFY", "1")
	root := t.TempDir()

	p, err := saveLesson(root, "first lesson", "01-problem")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(data), "# Lessons Learned\n\n") {
		t.Fatalf("missing header: %q", string(data))
	}
	if !strings.Contains(string(data), "[01-problem] first lesson") {
		t.Fatalf("lesson not saved: %q", string(data))
	}

	// Saving the same lesson again must not add a duplicate line with newline injection.
	if _, err := saveLesson(root, "multi\nline text", ""); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(p)
	if strings.Contains(string(data), "multi\nline") {
		t.Fatalf("newline not sanitized: %q", string(data))
	}
	if !strings.Contains(string(data), "multi line text") {
		t.Fatalf("sanitized lesson missing: %q", string(data))
	}

	// Cap: after many entries the file keeps the 2 header lines + 98 entries.
	for i := 0; i < 120; i++ {
		if _, err := saveLesson(root, "bulk lesson", ""); err != nil {
			t.Fatal(err)
		}
	}
	data, _ = os.ReadFile(p)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) > 100 {
		t.Fatalf("expected <= 100 lines, got %d", len(lines))
	}
	if lines[0] != "# Lessons Learned" {
		t.Fatalf("header lost: %q", lines[0])
	}

	if _, err := saveLesson(root, "   ", ""); err == nil {
		t.Fatal("expected error for empty lesson text")
	}
}

func TestCleanGuardrailsAndBehavior(t *testing.T) {
	if isSafeBase("/") {
		t.Fatal("root must be unsafe")
	}
	home, err := os.UserHomeDir()
	if err == nil && isSafeBase(home) {
		t.Fatal("home must be unsafe")
	}
	if _, err := cleanRoot("/"); err == nil {
		t.Fatal("cleanRoot('/') must fail")
	}

	root := t.TempDir()
	mustWrite := func(rel, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("src/__pycache__/a.pyc", "x")
	mustWrite("src/b.pyc", "x")
	mustWrite("src/c.bak", "x")
	mustWrite("src/.DS_Store", "x")
	mustWrite("src/keep.py", "keep")
	mustWrite(".git/hooks/pre-commit", "keep")
	mustWrite("graphify-out/memory/LESSONS.md", "keep")

	removed, err := cleanRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) == 0 {
		t.Fatal("expected artifacts removed")
	}
	for _, rel := range []string{"src/__pycache__", "src/b.pyc", "src/c.bak", "src/.DS_Store"} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Errorf("%s should be removed", rel)
		}
	}
	for _, rel := range []string{"src/keep.py", ".git/hooks/pre-commit", "graphify-out/memory/LESSONS.md"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("%s should be kept: %v", rel, err)
		}
	}
}

func TestHookNoClobberAndUninstall(t *testing.T) {
	root := t.TempDir()
	gitDir := filepath.Join(root, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ICM_GIT_DIR", gitDir)

	// Foreign hook must not be overwritten.
	hooksDir := filepath.Join(gitDir, "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookFile := filepath.Join(hooksDir, "post-commit")
	if err := os.WriteFile(hookFile, []byte("#!/bin/sh\necho foreign\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := cmdHook(root, []string{"install"}); code == 0 {
		t.Fatal("install must refuse foreign hook")
	}
	existing, _ := os.ReadFile(hookFile)
	if !strings.Contains(string(existing), "foreign") {
		t.Fatal("foreign hook was modified")
	}

	if err := os.Remove(hookFile); err != nil {
		t.Fatal(err)
	}
	if code := cmdHook(root, []string{"install"}); code != 0 {
		t.Fatal("install failed")
	}
	data, _ := os.ReadFile(hookFile)
	if !strings.Contains(string(data), hookMarker) {
		t.Fatal("hook missing marker")
	}
	info, _ := os.Stat(hookFile)
	if info.Mode()&0o111 == 0 {
		t.Fatal("hook is not executable")
	}

	if code := cmdHook(root, []string{"uninstall"}); code != 0 {
		t.Fatal("uninstall failed")
	}
	if _, err := os.Stat(hookFile); !os.IsNotExist(err) {
		t.Fatal("hook not removed")
	}
}

func TestResolveRootFromSubfolder(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "icm", "01-problem"), 0o755); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "sub", "deep")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := resolveRoot(deep); got != root {
		t.Fatalf("resolveRoot(deep) = %q, want %q", got, root)
	}
	plain := t.TempDir()
	if got := resolveRoot(plain); got != plain {
		t.Fatalf("resolveRoot(plain) = %q, want %q", got, plain)
	}
}

func TestInitIdempotent(t *testing.T) {
	t.Setenv("ICM_SKIP_GRAPHIFY", "1")
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := t.TempDir()

	// Change cwd so relative paths resolve in the temp repo.
	oldwd, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldwd)

	if code := cmdInit(root, []string{"--harness", "agents"}); code != 0 {
		t.Fatal("init failed")
	}
	for _, rel := range []string{
		"icm/01-problem/CONTEXT.md",
		"icm/05-reflection/CONTEXT.md",
		"graphify-out/memory/LESSONS.md",
		"AGENTS.md",
		"CLAUDE.md",
		"GEMINI.md",
		"SKILL.md",
		"HARNESSES.md",
		cursorRulePath,
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	// No ~/.claude directory should be created by init.
	if _, err := os.Stat(filepath.Join(home, ".claude")); !os.IsNotExist(err) {
		t.Error("init must not create ~/.claude")
	}

	// Customize a file; running init again must not overwrite it.
	custom := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(custom, []byte("custom content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := cmdInit(root, []string{"--harness", "agents"}); code != 0 {
		t.Fatal("second init failed")
	}
	data, _ := os.ReadFile(custom)
	if string(data) != "custom content" {
		t.Fatal("init overwrote existing file")
	}
}

func TestConnectCreatesRuleFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := t.TempDir()

	for _, h := range []string{"cursor", "codex", "gemini", "agents"} {
		if code := cmdConnect(root, []string{h}, false); code != 0 {
			t.Fatalf("connect %s failed", h)
		}
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(cursorRulePath))); err != nil {
		t.Errorf("cursor rule missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Errorf("AGENTS.md missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "GEMINI.md")); err != nil {
		t.Errorf("GEMINI.md missing: %v", err)
	}

	if code := cmdConnect(root, []string{"claude"}, false); code != 0 {
		t.Fatal("connect claude failed")
	}
	skill := filepath.Join(home, ".claude", "skills", "icm-guide", "SKILL.md")
	if _, err := os.Stat(skill); err != nil {
		t.Errorf("claude skill missing: %v", err)
	}
	if code := cmdConnect(root, []string{"nope"}, false); code != 2 {
		t.Errorf("unknown harness exit = %d, want 2", code)
	}
}
