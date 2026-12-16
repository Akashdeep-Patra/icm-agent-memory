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

// resolveExisting returns the symlink-resolved path when it exists in the
// active filesystem, otherwise the cleaned absolute path.
func (a *app) resolveExisting(abs string) string {
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		if _, statErr := a.fs.Stat(r); statErr == nil {
			return r
		}
	}
	return abs
}

func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

// isSafeBase refuses unsafe cleanup roots (filesystem root or home directory).
func (a *app) isSafeBase(base string) bool {
	abs, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	resolved := a.resolveExisting(abs)
	vol := filepath.VolumeName(resolved)
	if resolved == vol+string(os.PathSeparator) || resolved == string(os.PathSeparator) {
		return false
	}
	if home, err := a.homeDir(); err == nil && home != "" {
		h := a.resolveExisting(home)
		if samePath(resolved, h) || samePath(abs, home) {
			return false
		}
	}
	st, err := a.fs.Stat(resolved)
	return err == nil && st.IsDir()
}

func pathDepth(p string) int {
	return strings.Count(filepath.Clean(p), string(os.PathSeparator))
}

// cleanRoot removes stale artifacts under base. It skips .git and never
// touches files outside base.
func (a *app) cleanRoot(base string) ([]string, error) {
	if !a.isSafeBase(base) {
		return nil, fmt.Errorf("refusing unsafe cleanup path: %s", base)
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return nil, err
	}
	root := a.resolveExisting(abs)

	var dirs, files []string
	err = a.fs.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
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
			if err := a.fs.RemoveAll(d); err == nil {
				removed = append(removed, d)
			}
		}
	}

	// Remove stale files in one pass.
	for _, f := range files {
		name := filepath.Base(f)
		for _, pat := range stalePatterns {
			if ok, _ := filepath.Match(pat, name); ok {
				if err := a.fs.Remove(f); err == nil {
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
		entries, err := a.fs.ReadDir(d)
		if err == nil && len(entries) == 0 {
			if err := a.fs.Remove(d); err == nil {
				removed = append(removed, d+" (empty)")
			}
		}
	}

	sort.Strings(removed)
	return removed, nil
}

func (a *app) cmdClean(root string) int {
	removed, err := a.cleanRoot(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if len(removed) == 0 {
		fmt.Fprintln(a.stdout, "Auto-cleanup: no stale artifacts found")
		return 0
	}
	fmt.Fprintf(a.stdout, "Auto-cleanup removed %d stale artifact(s):\n", len(removed))
	for _, r := range removed {
		fmt.Fprintf(a.stdout, "  - %s\n", r)
	}
	return 0
}
