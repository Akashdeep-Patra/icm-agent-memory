package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const hookMarker = "# icm-agent-memory post-commit cleanup"

const hookBody = "#!/bin/sh\n" + hookMarker + "\n" +
	"(command -v icm >/dev/null 2>&1 && icm clean >/dev/null 2>&1) || python3 graphify/auto_cleanup.py >/dev/null 2>&1 || true\n"

func cmdHook(root string, args []string) int {
	hookFile := filepath.Join(root, ".git", "hooks", "post-commit")
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	// Allow overriding the .git dir for tests.
	if override := os.Getenv("ICM_GIT_DIR"); override != "" {
		hookFile = filepath.Join(override, "hooks", "post-commit")
	}

	switch sub {
	case "install":
		gitDir := filepath.Join(root, ".git")
		if override := os.Getenv("ICM_GIT_DIR"); override != "" {
			gitDir = override
		}
		if st, err := os.Stat(gitDir); err != nil || !st.IsDir() {
			fmt.Fprintf(os.Stderr, "error: %s is not a git repository\n", root)
			return 1
		}
		if existing, err := os.ReadFile(hookFile); err == nil {
			if !strings.Contains(string(existing), hookMarker) {
				fmt.Fprintf(os.Stderr, "error: %s already exists and is not managed by icm. Refusing to overwrite it.\n", hookFile)
				fmt.Fprintln(os.Stderr, "       Add this line to it manually: icm clean >/dev/null 2>&1 || true")
				return 1
			}
		}
		if err := os.MkdirAll(filepath.Dir(hookFile), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if err := os.WriteFile(hookFile, []byte(hookBody), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Printf("installed: %s\n", hookFile)
		return 0
	case "uninstall":
		existing, err := os.ReadFile(hookFile)
		if err == nil && strings.Contains(string(existing), hookMarker) {
			if err := os.Remove(hookFile); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
			fmt.Printf("removed: %s\n", hookFile)
			return 0
		}
		fmt.Println("nothing to remove: no icm-agent-memory hook found")
		return 0
	default:
		fmt.Fprintln(os.Stderr, "usage: icm hook install|uninstall")
		return 2
	}
}

func cmdDoctor(root string) int {
	failed := false
	ok := func(label string, pass bool) {
		if pass {
			fmt.Println("ok   -", label)
		} else {
			fmt.Println("FAIL -", label)
			failed = true
		}
	}

	icmOK := true
	for _, f := range icmFolders {
		if _, err := os.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err != nil {
			icmOK = false
		}
	}
	ok("ICM folders exist (run 'icm init' if missing)", icmOK)

	filesOK := true
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", cursorRulePath} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			filesOK = false
		}
	}
	ok("harness rule files exist", filesOK)
	ok("cleanup refuses unsafe base path", !isSafeBase("/") && !isSafeBase(string(filepath.Separator)))
	if home, err := os.UserHomeDir(); err == nil {
		ok("cleanup refuses home directory", !isSafeBase(home))
	}
	ok("harness detection runs", detectHarnessRuntime() != "")

	if _, err := exec.LookPath("graphify"); err == nil {
		fmt.Println("info - graphify: installed")
	} else {
		fmt.Println("info - graphify: not installed (local fallback is active)")
	}

	if failed {
		fmt.Println("doctor: some checks failed")
		return 1
	}
	fmt.Println("doctor: all checks passed")
	return 0
}
