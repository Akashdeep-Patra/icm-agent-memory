package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var stalePatterns = []string{"*.pyc", "*.pyo", "*.bak", ".DS_Store", ".graphify_learning.json.bak"}

// isSafeBase refuses unsafe cleanup roots (filesystem root or home directory).
func isSafeBase(base string) bool {
	abs, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return false
	}
	vol := filepath.VolumeName(resolved)
	if resolved == vol+string(os.PathSeparator) || resolved == string(os.PathSeparator) {
		return false
	}
	if home, err := os.UserHomeDir(); err == nil {
		if h, err := filepath.EvalSymlinks(home); err == nil && resolved == h {
			return false
		}
	}
	st, err := os.Stat(resolved)
	return err == nil && st.IsDir()
}

func pathDepth(p string) int {
	return strings.Count(filepath.Clean(p), string(os.PathSeparator))
}

// cleanRoot removes stale artifacts under base. It skips .git and never
// touches files outside base.
func cleanRoot(base string) ([]string, error) {
	if !isSafeBase(base) {
		return nil, fmt.Errorf("refusing unsafe cleanup path: %s", base)
	}
	root, err := filepath.EvalSymlinks(base)
	if err != nil {
		return nil, err
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}

	var dirs, files []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == root {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			dirs = append(dirs, p)
			return nil
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		return nil, err
	}

	removed := []string{}

	// Remove __pycache__ directories and their contents.
	for _, d := range dirs {
		if filepath.Base(d) == "__pycache__" {
			if err := os.RemoveAll(d); err == nil {
				removed = append(removed, d)
			}
		}
	}

	// Remove stale files in one pass.
	for _, f := range files {
		name := filepath.Base(f)
		for _, pat := range stalePatterns {
			if ok, _ := filepath.Match(pat, name); ok {
				if err := os.Remove(f); err == nil {
					removed = append(removed, f)
				}
				break
			}
		}
	}

	// Remove empty directories, deepest first. Skip .git.
	sort.Slice(dirs, func(i, j int) bool {
		return pathDepth(dirs[i]) > pathDepth(dirs[j])
	})
	for _, d := range dirs {
		if filepath.Base(d) == ".git" {
			continue
		}
		entries, err := os.ReadDir(d)
		if err == nil && len(entries) == 0 {
			if err := os.Remove(d); err == nil {
				removed = append(removed, d+" (empty)")
			}
		}
	}

	sort.Strings(removed)
	return removed, nil
}

func cmdClean(root string) int {
	removed, err := cleanRoot(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if len(removed) == 0 {
		fmt.Println("Auto-cleanup: no stale artifacts found")
		return 0
	}
	fmt.Printf("Auto-cleanup removed %d stale artifact(s):\n", len(removed))
	for _, r := range removed {
		fmt.Printf("  - %s\n", r)
	}
	return 0
}
