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

// defaultCleanupPatterns is the single built-in pattern list. Patterns match
// simple file or directory names relative to the repository root.
var defaultCleanupPatterns = []string{"__pycache__", "*.pyc", "*.pyo", "*.bak", ".DS_Store"}

// resolveCleanupPatterns returns configured patterns, or the built-in defaults
// when no patterns are configured.
func resolveCleanupPatterns(patterns []string) []string {
	if len(patterns) == 0 {
		return append([]string{}, defaultCleanupPatterns...)
	}
	return append([]string{}, patterns...)
}

// customCleanupPatterns returns configured patterns that are not in the
// built-in default list. Custom patterns need explicit review before cleanup.
func customCleanupPatterns(patterns []string) []string {
	if len(patterns) == 0 {
		return nil
	}
	defaults := map[string]bool{}
	for _, p := range defaultCleanupPatterns {
		defaults[p] = true
	}
	var custom []string
	seen := map[string]bool{}
	for _, p := range patterns {
		if defaults[p] || seen[p] {
			continue
		}
		seen[p] = true
		custom = append(custom, p)
	}
	return custom
}

func cleanupReviewWarning(custom []string) string {
	return fmt.Sprintf("cleanup skipped: custom cleanup.patterns need review (%s). Review icm/auto.json, then run 'icm clean --yes' (or 'icm auto run --yes').", strings.Join(custom, ", "))
}

func matchesCleanupPattern(name string, patterns []string) bool {
	for _, pat := range patterns {
		if ok, _ := filepath.Match(pat, name); ok {
			return true
		}
	}
	return false
}

func pathStartsWith(rel, dirRel string) bool {
	return rel == dirRel || strings.HasPrefix(rel, dirRel+"/")
}

func anyPathUnder(paths []string, dirRel string) bool {
	prefix := dirRel + "/"
	for _, p := range paths {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

var defaultAutoExclude = []string{"icm", "graphify-out/memory", ".git"}

type cleanupOptions struct {
	patterns        []string
	minAge          time.Duration
	exclude         []string
	removeEmptyDirs bool
	dryRun          bool
	now             time.Time
	tracked         map[string]bool
	trackedErr      string
	auditLog        string
}

func defaultCleanupOptions() cleanupOptions {
	return cleanupOptions{
		patterns:        resolveCleanupPatterns(nil),
		exclude:         append([]string{}, defaultAutoExclude...),
		removeEmptyDirs: true,
		auditLog:        autoAuditDefault,
	}
}

func (a *app) cleanupOptionsFromConfig(root string, cfg autoConfig, dryRun bool) cleanupOptions {
	opts := defaultCleanupOptions()
	opts.patterns = resolveCleanupPatterns(cfg.Cleanup.Patterns)
	opts.exclude = append([]string{}, cfg.Cleanup.Exclude...)
	opts.minAge = time.Duration(cfg.Cleanup.MinAgeMinutes) * time.Minute
	opts.removeEmptyDirs = cfg.Cleanup.RemoveEmptyDirs
	opts.dryRun = dryRun
	opts.now = a.now()
	opts.auditLog = cfg.AuditLog
	tracked, err := a.trackedFiles(root)
	opts.tracked = tracked
	if err != nil {
		opts.trackedErr = err.Error()
	}
	return opts
}

// inGitRepository reports whether root or any parent holds a .git entry.
func (a *app) inGitRepository(root string) (bool, error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return false, err
	}
	for {
		_, statErr := a.fs.Stat(filepath.Join(dir, ".git"))
		if statErr == nil {
			return true, nil
		}
		if !os.IsNotExist(statErr) {
			return false, statErr
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

// trackedFiles returns tracked paths relative to root. Outside a git repository
// it returns nil without error. Inside a repository, any failure to obtain the
// list is returned so cleanup never silently loses tracked-file protection.
func (a *app) trackedFiles(root string) (map[string]bool, error) {
	inRepo, err := a.inGitRepository(root)
	if err != nil {
		return nil, fmt.Errorf("tracked-file protection unavailable: cannot inspect .git: %w", err)
	}
	if !inRepo {
		return nil, nil
	}
	if a.runOutput == nil {
		return nil, fmt.Errorf("tracked-file protection unavailable: git ls-files could not run")
	}
	out, err := a.runOutput("git", "-C", root, "ls-files", "-z")
	if err != nil {
		return nil, fmt.Errorf("tracked-file protection unavailable: git ls-files failed: %w", err)
	}
	tracked := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		tracked[filepath.ToSlash(p)] = true
	}
	return tracked, nil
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
	for _, p := range []string{".git", "icm", "graphify-out/memory", "graphify-out/auto"} {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	if rel == autoLockRelPath || strings.HasPrefix(rel, autoLockRelPath+".stale.") {
		return true
	}
	return false
}

// auditProtected checks the configured audit log location as well as the
// default protected directory, including rotated backups.
func auditProtected(rel, auditLog string) bool {
	if auditLog == "" {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(auditLog)))
	clean = strings.TrimPrefix(clean, "./")
	dir := filepath.ToSlash(filepath.Dir(clean))
	if dir != "." && dir != "" {
		return rel == dir || strings.HasPrefix(rel, dir+"/")
	}
	return rel == clean || strings.HasPrefix(rel, clean+".")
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

// cleanRoot removes artifacts under base using icm/auto.json cleanup options.
// It returns no removals and no error when cleanup.enabled is false.
func (a *app) cleanRoot(base string) ([]string, []string, error) {
	cfg, err := a.loadAutoConfig(base)
	if err != nil {
		return nil, nil, err
	}
	if !cfg.Cleanup.Enabled {
		return []string{}, []string{}, nil
	}
	return a.cleanRootWithOptions(base, a.cleanupOptionsFromConfig(base, cfg, false))
}

type cleanDirEntry struct {
	path string
	rel  string
	mod  time.Time
}

// cleanRootWithOptions removes stale artifacts under base. It skips protected
// paths, excluded paths, tracked files, and files newer than minAge. Per-path
// failures are collected and returned alongside removed paths.
func (a *app) cleanRootWithOptions(base string, opts cleanupOptions) ([]string, []string, error) {
	if !a.isSafeBase(base) {
		return nil, nil, fmt.Errorf("refusing unsafe cleanup path: %s", base)
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return nil, nil, err
	}
	root := a.resolveExisting(abs)

	cleanupErrs := []string{}
	if opts.trackedErr != "" {
		cleanupErrs = append(cleanupErrs, opts.trackedErr)
	}
	addErr := func(path, action string, err error) {
		cleanupErrs = append(cleanupErrs, fmt.Sprintf("cleanup %s %s: %v", action, path, err))
	}

	var dirs, files []cleanDirEntry
	var keptPaths []string
	err = a.fs.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			addErr(p, "walk", walkErr)
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			addErr(p, "relative path", relErr)
			return nil
		}
		rel = filepath.ToSlash(rel)
		if isProtectedPath(rel) || auditProtected(rel, opts.auditLog) {
			keptPaths = append(keptPaths, rel)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if pathExcluded(rel, opts.exclude) {
			keptPaths = append(keptPaths, rel)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		var mod time.Time
		if info, infoErr := d.Info(); infoErr != nil {
			addErr(p, "stat", infoErr)
		} else {
			mod = info.ModTime()
		}
		entry := cleanDirEntry{path: p, rel: rel, mod: mod}
		if d.IsDir() {
			dirs = append(dirs, entry)
		} else {
			files = append(files, entry)
		}
		return nil
	})
	if err != nil {
		return nil, cleanupErrs, err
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

	// Remove directories selected by the configured patterns and their contents.
	for _, d := range dirs {
		if !matchesCleanupPattern(filepath.Base(d.path), opts.patterns) {
			continue
		}
		insideRemoved := false
		for dirRel := range removedDirs {
			if pathStartsWith(d.rel, dirRel) {
				insideRemoved = true
				break
			}
		}
		if insideRemoved || trackedUnder(opts.tracked, d.rel) || tooNew(d.mod) || anyPathUnder(keptPaths, d.rel) {
			continue
		}
		if !opts.dryRun {
			if err := a.fs.RemoveAll(d.path); err != nil {
				addErr(d.path, "remove directory", err)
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
			if pathStartsWith(f.rel, dirRel) {
				insideRemoved = true
				break
			}
		}
		if insideRemoved || opts.tracked[f.rel] || tooNew(f.mod) {
			continue
		}
		if matchesCleanupPattern(filepath.Base(f.path), opts.patterns) {
			if !opts.dryRun {
				if err := a.fs.Remove(f.path); err != nil {
					addErr(f.path, "remove", err)
					continue
				}
			}
			removed = append(removed, f.path)
			removedFiles[f.rel] = true
		}
	}

	// Remove empty directories, deepest first.
	if opts.removeEmptyDirs {
		sort.Slice(dirs, func(i, j int) bool {
			return pathDepth(dirs[i].path) > pathDepth(dirs[j].path)
		})
		for _, d := range dirs {
			insideRemoved := false
			for dirRel := range removedDirs {
				if d.rel == dirRel || strings.HasPrefix(d.rel, dirRel+"/") {
					insideRemoved = true
					break
				}
			}
			if insideRemoved || tooNew(d.mod) {
				continue
			}
			entries, err := a.fs.ReadDir(d.path)
			if err != nil {
				addErr(d.path, "read directory", err)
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
					addErr(d.path, "remove directory", err)
					continue
				}
			}
			removed = append(removed, d.path+" (empty)")
			removedDirs[d.rel] = true
		}
	}

	sort.Strings(removed)
	sort.Strings(cleanupErrs)
	return removed, cleanupErrs, nil
}

func (a *app) cmdClean(root string, args ...string) int {
	confirmed := false
	for _, arg := range args {
		switch arg {
		case "--yes":
			confirmed = true
		case "--help", "-h":
			fmt.Fprintln(a.stdout, "usage: icm clean [--yes]")
			return 0
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			fmt.Fprintln(a.stderr, "usage: icm clean [--yes]")
			return 2
		}
	}
	cfg, err := a.loadAutoConfig(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if !cfg.Cleanup.Enabled {
		fmt.Fprintln(a.stdout, "cleanup: disabled (cleanup.enabled=false)")
		return 0
	}
	patterns := resolveCleanupPatterns(cfg.Cleanup.Patterns)
	if custom := customCleanupPatterns(patterns); len(custom) > 0 && !confirmed {
		fmt.Fprintf(a.stderr, "warning: cleanup.patterns contains non-default patterns: %s\n", strings.Join(custom, ", "))
		fmt.Fprintln(a.stderr, "cleanup did not run. Review icm/auto.json, then re-run with: icm clean --yes")
		return 1
	}
	removed, cleanupErrs, err := a.cleanRootWithOptions(root, a.cleanupOptionsFromConfig(root, cfg, false))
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
	for _, e := range cleanupErrs {
		fmt.Fprintln(a.stderr, "error:", e)
	}
	if len(cleanupErrs) > 0 {
		return 1
	}
	return 0
}
