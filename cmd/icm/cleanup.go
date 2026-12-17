package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var stalePatterns = []string{"*.pyc", "*.pyo", "*.bak", ".DS_Store"}

var defaultAutoExclude = []string{"icm", "graphify-out/memory", ".git"}

type cleanupOptions struct {
	patterns        []string
	minAge          time.Duration
	exclude         []string
	removeEmptyDirs bool
	dryRun          bool
	now             time.Time
	tracked         map[string]bool
}

func defaultCleanupOptions() cleanupOptions {
	return cleanupOptions{
		patterns:        append([]string{}, stalePatterns...),
		exclude:         append([]string{}, defaultAutoExclude...),
		removeEmptyDirs: true,
	}
}

func (a *app) cleanupOptionsFromConfig(root string, cfg autoConfig, dryRun bool) cleanupOptions {
	opts := defaultCleanupOptions()
	opts.patterns = append([]string{}, cfg.Cleanup.Patterns...)
	opts.exclude = append([]string{}, cfg.Cleanup.Exclude...)
	opts.minAge = time.Duration(cfg.Cleanup.MinAgeMinutes) * time.Minute
	opts.removeEmptyDirs = cfg.Cleanup.RemoveEmptyDirs
	opts.dryRun = dryRun
	opts.now = a.now()
	opts.tracked = a.trackedFiles(root)
	return opts
}

// trackedFiles returns tracked paths relative to root. It is best-effort: if
// git is not available or the directory is not a repository, it returns nil.
func (a *app) trackedFiles(root string) map[string]bool {
	if a.runOutput == nil {
		return nil
	}
	out, err := a.runOutput("git", "-C", root, "ls-files", "-z")
	if err != nil || len(out) == 0 {
		return nil
	}
	tracked := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		tracked[filepath.ToSlash(p)] = true
	}
	return tracked
}

func trackedUnder(tracked map[string]bool, dirRel string) bool {
	if len(tracked) == 0 || dirRel == "" {
		return false
	}
	prefix := dirRel + "/"
	for p := range tracked {
		if p == dirRel || strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func pathExcluded(rel string, excludes []string) bool {
	rel = filepath.ToSlash(rel)
	base := filepath.Base(rel)
	for _, ex := range excludes {
		ex = strings.Trim(filepath.ToSlash(strings.TrimSpace(ex)), "/")
		if ex == "" {
			continue
		}
		if rel == ex || strings.HasPrefix(rel, ex+"/") {
			return true
		}
		if ok, _ := filepath.Match(ex, rel); ok {
			return true
		}
		if ok, _ := filepath.Match(ex, base); ok {
			return true
		}
	}
	return false
}

// isProtectedPath keeps repository memory and git metadata safe regardless of
// configured cleanup patterns or exclusions.
func isProtectedPath(rel string) bool {
	rel = filepath.ToSlash(rel)
	for _, p := range []string{".git", "icm", "graphify-out/memory"} {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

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

// cleanRoot removes stale artifacts under base with default options.
func (a *app) cleanRoot(base string) ([]string, error) {
	opts := defaultCleanupOptions()
	opts.now = a.now()
	opts.tracked = a.trackedFiles(base)
	return a.cleanRootWithOptions(base, opts)
}

type cleanDirEntry struct {
	path string
	rel  string
	mod  time.Time
}

// cleanRootWithOptions removes stale artifacts under base. It skips protected
// paths, excluded paths, tracked files, and files newer than minAge.
func (a *app) cleanRootWithOptions(base string, opts cleanupOptions) ([]string, error) {
	if !a.isSafeBase(base) {
		return nil, fmt.Errorf("refusing unsafe cleanup path: %s", base)
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return nil, err
	}
	root := a.resolveExisting(abs)

	var dirs, files []cleanDirEntry
	err = a.fs.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == root {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if isProtectedPath(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if pathExcluded(rel, opts.exclude) {
				return filepath.SkipDir
			}
			var mod time.Time
			if info, err := d.Info(); err == nil {
				mod = info.ModTime()
			}
			dirs = append(dirs, cleanDirEntry{path: p, rel: rel, mod: mod})
			return nil
		}
		if pathExcluded(rel, opts.exclude) {
			return nil
		}
		var mod time.Time
		if info, err := d.Info(); err == nil {
			mod = info.ModTime()
		}
		files = append(files, cleanDirEntry{path: p, rel: rel, mod: mod})
		return nil
	})
	if err != nil {
		return nil, err
	}

	removed := []string{}
	removedFiles := map[string]bool{}
	removedDirs := map[string]bool{}

	tooNew := func(mod time.Time) bool {
		if opts.minAge <= 0 || mod.IsZero() {
			return false
		}
		return opts.now.Sub(mod) < opts.minAge
	}

	// Remove __pycache__ directories and their contents.
	for _, d := range dirs {
		if filepath.Base(d.path) != "__pycache__" {
			continue
		}
		if trackedUnder(opts.tracked, d.rel) || tooNew(d.mod) {
			continue
		}
		if !opts.dryRun {
			if err := a.fs.RemoveAll(d.path); err != nil {
				continue
			}
		}
		removed = append(removed, d.path)
		removedDirs[d.rel] = true
	}

	// Remove stale files in one pass.
	for _, f := range files {
		insideRemoved := false
		for dirRel := range removedDirs {
			if strings.HasPrefix(f.rel, dirRel+"/") {
				insideRemoved = true
				break
			}
		}
		if insideRemoved || opts.tracked[f.rel] || tooNew(f.mod) {
			continue
		}
		name := filepath.Base(f.path)
		for _, pat := range opts.patterns {
			if ok, _ := filepath.Match(pat, name); ok {
				if !opts.dryRun {
					if err := a.fs.Remove(f.path); err != nil {
						break
					}
				}
				removed = append(removed, f.path)
				removedFiles[f.rel] = true
				break
			}
		}
	}

	// Remove empty directories, deepest first.
	if opts.removeEmptyDirs {
		sort.Slice(dirs, func(i, j int) bool {
			return pathDepth(dirs[i].path) > pathDepth(dirs[j].path)
		})
		for _, d := range dirs {
			if removedDirs[d.rel] || tooNew(d.mod) {
				continue
			}
			entries, err := a.fs.ReadDir(d.path)
			if err != nil {
				continue
			}
			remaining := 0
			for _, e := range entries {
				childRel := d.rel + "/" + e.Name()
				if removedFiles[childRel] {
					continue
				}
				if e.IsDir() && removedDirs[childRel] {
					continue
				}
				remaining++
			}
			if remaining != 0 {
				continue
			}
			if !opts.dryRun {
				if err := a.fs.Remove(d.path); err != nil {
					continue
				}
			}
			removed = append(removed, d.path+" (empty)")
			removedDirs[d.rel] = true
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
