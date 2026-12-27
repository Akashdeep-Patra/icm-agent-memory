package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const hookMarker = "# icm-agent-memory post-commit cleanup"
const hookBegin = "# >>> icm-agent-memory managed block >>>"
const hookEnd = "# <<< icm-agent-memory managed block <<<"

var errForeignHook = errors.New("foreign hook")

func hookBlock(trigger string) string {
	return hookBegin + "\n" +
		hookMarker + "\n" +
		"(command -v icm >/dev/null 2>&1 && icm auto run --trigger " + trigger + " >/dev/null 2>&1) || true\n" +
		hookEnd + "\n"
}

var hookBody = "#!/bin/sh\n" + hookBlock("post-commit")

func (a *app) hookGitDir(root string) string {
	if override := a.getenv("ICM_GIT_DIR"); override != "" {
		return override
	}
	return filepath.Join(root, ".git")
}

func hookEventPath(gitDir, event string) string {
	return filepath.Join(gitDir, "hooks", event)
}

func configuredHookEvents(cfg autoConfig) []string {
	var events []string
	if cfg.Hooks.PostCommit {
		events = append(events, "post-commit")
	}
	if cfg.Hooks.PostMerge {
		events = append(events, "post-merge")
	}
	if cfg.Hooks.PrePush {
		events = append(events, "pre-push")
	}
	return events
}

// managedHookContent returns the updated hook content. It preserves content
// outside the managed block and rejects foreign hooks.
func managedHookContent(existing, trigger string) (string, error) {
	if existing == "" {
		return "#!/bin/sh\n" + hookBlock(trigger), nil
	}
	if !strings.Contains(existing, hookBegin) && !strings.Contains(existing, hookMarker) {
		return "", errForeignHook
	}
	if start := strings.Index(existing, hookBegin); start >= 0 {
		if endRel := strings.Index(existing[start:], hookEnd); endRel >= 0 {
			end := start + endRel + len(hookEnd)
			if end < len(existing) && existing[end] == '\n' {
				end++
			}
			return existing[:start] + hookBlock(trigger) + existing[end:], nil
		}
	}
	// Older managed hook format: replace the whole managed file.
	return "#!/bin/sh\n" + hookBlock(trigger), nil
}

func (a *app) installHook(root, event string) (bool, error) {
	gitDir := a.hookGitDir(root)
	hookFile := hookEventPath(gitDir, event)
	existing := ""
	exists := false
	if _, err := a.fs.Stat(hookFile); err == nil {
		exists = true
		data, err := a.fs.ReadFile(hookFile)
		if err != nil {
			return false, err
		}
		existing = string(data)
	}
	content, err := managedHookContent(existing, event)
	if err != nil {
		return false, err
	}
	if exists && existing == content {
		return false, nil
	}
	if err := a.writeFileAtomic(hookFile, []byte(content), 0o755); err != nil {
		return false, err
	}
	return true, nil
}

// uninstallHook removes the managed block. It returns removed=true when the
// hook file itself was deleted, and changed=true when any icm block was found.
func (a *app) uninstallHook(root, event string) (removed, changed bool, err error) {
	gitDir := a.hookGitDir(root)
	hookFile := hookEventPath(gitDir, event)
	data, err := a.fs.ReadFile(hookFile)
	if err != nil {
		if os.IsNotExist(err) {
			return false, false, nil
		}
		return false, false, err
	}
	existing := string(data)
	if !strings.Contains(existing, hookBegin) && !strings.Contains(existing, hookMarker) {
		return false, false, nil
	}
	if start := strings.Index(existing, hookBegin); start >= 0 {
		if endRel := strings.Index(existing[start:], hookEnd); endRel >= 0 {
			end := start + endRel + len(hookEnd)
			if end < len(existing) && existing[end] == '\n' {
				end++
			}
			remain := existing[:start] + existing[end:]
			trimmed := strings.TrimSpace(remain)
			if trimmed == "" || trimmed == "#!/bin/sh" {
				if err := a.fs.Remove(hookFile); err != nil {
					return false, false, err
				}
				return true, true, nil
			}
			if err := a.writeFileAtomic(hookFile, []byte(remain), 0o755); err != nil {
				return false, false, err
			}
			return false, true, nil
		}
	}
	if err := a.fs.Remove(hookFile); err != nil {
		return false, false, err
	}
	return true, true, nil
}

func (a *app) installHooksForInit(root string) (installed, skipped []string, err error) {
	gitDir := a.hookGitDir(root)
	if st, statErr := a.fs.Stat(gitDir); statErr != nil || !st.IsDir() {
		return nil, nil, nil
	}
	cfg, err := a.loadAutoConfig(root)
	if err != nil {
		return nil, nil, err
	}
	if !autoEnabled(a, cfg) {
		return nil, nil, nil
	}
	for _, event := range configuredHookEvents(cfg) {
		changed, err := a.installHook(root, event)
		if err != nil {
			if errors.Is(err, errForeignHook) {
				skipped = append(skipped, hookEventPath(gitDir, event))
				continue
			}
			return installed, skipped, err
		}
		if changed {
			installed = append(installed, hookEventPath(gitDir, event))
		}
	}
	return installed, skipped, nil
}

func (a *app) cmdHook(root string, args []string) int {
	gitDir := a.hookGitDir(root)
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}

	switch sub {
	case "install":
		if st, err := a.fs.Stat(gitDir); err != nil || !st.IsDir() {
			fmt.Fprintf(a.stderr, "error: %s is not a git repository\n", root)
			return 1
		}
		cfg, err := a.loadAutoConfig(root)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		events := configuredHookEvents(cfg)
		if len(events) == 0 {
			fmt.Fprintln(a.stdout, "no hooks enabled in config")
			return 0
		}
		for _, event := range events {
			changed, err := a.installHook(root, event)
			if err != nil {
				if errors.Is(err, errForeignHook) {
					hookFile := hookEventPath(gitDir, event)
					fmt.Fprintf(a.stderr, "error: %s already exists and is not managed by icm. Refusing to overwrite it.\n", hookFile)
					fmt.Fprintln(a.stderr, "       Add this line to it manually: icm auto run --trigger "+event+" >/dev/null 2>&1 || true")
					return 1
				}
				fmt.Fprintln(a.stderr, "error:", err)
				return 1
			}
			if changed {
				fmt.Fprintf(a.stdout, "installed: %s\n", hookEventPath(gitDir, event))
			} else {
				fmt.Fprintf(a.stdout, "up to date: %s\n", hookEventPath(gitDir, event))
			}
		}
		return 0
	case "uninstall":
		any := false
		for _, event := range []string{"post-commit", "post-merge", "pre-push"} {
			removed, changed, err := a.uninstallHook(root, event)
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 1
			}
			if changed {
				any = true
			}
			if removed {
				fmt.Fprintf(a.stdout, "removed: %s\n", hookEventPath(gitDir, event))
			}
		}
		if !any {
			fmt.Fprintln(a.stdout, "nothing to remove: no icm-agent-memory hook found")
		}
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

	if _, err := a.loadAutoConfig(root); err != nil {
		ok("auto config is valid", false)
	} else {
		ok("auto config is valid", true)
	}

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
