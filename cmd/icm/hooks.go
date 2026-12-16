package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

const hookMarker = "# icm-agent-memory post-commit cleanup"

const hookBody = "#!/bin/sh\n" + hookMarker + "\n" +
	"(command -v icm >/dev/null 2>&1 && icm clean >/dev/null 2>&1) || true\n"

func (a *app) cmdHook(root string, args []string) int {
	hookFile := filepath.Join(root, ".git", "hooks", "post-commit")
	gitDir := filepath.Join(root, ".git")
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	// Allow overriding the .git dir for tests.
	if override := a.getenv("ICM_GIT_DIR"); override != "" {
		gitDir = override
		hookFile = filepath.Join(override, "hooks", "post-commit")
	}

	switch sub {
	case "install":
		if st, err := a.fs.Stat(gitDir); err != nil || !st.IsDir() {
			fmt.Fprintf(a.stderr, "error: %s is not a git repository\n", root)
			return 1
		}
		if existing, err := a.fs.ReadFile(hookFile); err == nil {
			if !strings.Contains(string(existing), hookMarker) {
				fmt.Fprintf(a.stderr, "error: %s already exists and is not managed by icm. Refusing to overwrite it.\n", hookFile)
				fmt.Fprintln(a.stderr, "       Add this line to it manually: icm clean >/dev/null 2>&1 || true")
				return 1
			}
		}
		if err := a.fs.MkdirAll(filepath.Dir(hookFile), 0o755); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if err := a.fs.WriteFile(hookFile, []byte(hookBody), 0o755); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "installed: %s\n", hookFile)
		return 0
	case "uninstall":
		existing, err := a.fs.ReadFile(hookFile)
		if err == nil && strings.Contains(string(existing), hookMarker) {
			if err := a.fs.Remove(hookFile); err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 1
			}
			fmt.Fprintf(a.stdout, "removed: %s\n", hookFile)
			return 0
		}
		fmt.Fprintln(a.stdout, "nothing to remove: no icm-agent-memory hook found")
		return 0
	default:
		fmt.Fprintln(a.stderr, "usage: icm hook install|uninstall")
		return 2
	}
}

func (a *app) cmdDoctor(root string) int {
	failed := false
	ok := func(label string, pass bool) {
		if pass {
			fmt.Fprintln(a.stdout, "ok   -", label)
		} else {
			fmt.Fprintln(a.stdout, "FAIL -", label)
			failed = true
		}
	}

	icmOK := true
	for _, f := range icmFolders {
		if _, err := a.fs.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err != nil {
			icmOK = false
		}
	}
	ok("ICM folders exist (run 'icm init' if missing)", icmOK)

	filesOK := true
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", cursorRulePath} {
		if _, err := a.fs.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			filesOK = false
		}
	}
	ok("harness rule files exist", filesOK)
	ok("cleanup refuses unsafe base path", !a.isSafeBase("/") && !a.isSafeBase(string(filepath.Separator)))
	if home, err := a.homeDir(); err == nil {
		ok("cleanup refuses home directory", !a.isSafeBase(home))
	}
	ok("harness detection runs", a.detectHarnessRuntime() != "")

	if _, err := a.fs.Stat(graphJSONPath(root)); err == nil {
		fmt.Fprintln(a.stdout, "info - graph engine: built-in Go (graph exists; run 'icm graph update' to refresh)")
	} else {
		fmt.Fprintln(a.stdout, "info - graph engine: built-in Go (run 'icm graph update' to build the graph)")
	}

	if failed {
		fmt.Fprintln(a.stdout, "doctor: some checks failed")
		return 1
	}
	fmt.Fprintln(a.stdout, "doctor: all checks passed")
	return 0
}
