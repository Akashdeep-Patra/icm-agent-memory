package main

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// gitignoreRule is one parsed line from a .gitignore file.
type gitignoreRule struct {
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

// graphIgnoreMatcher applies root and nested .gitignore files to graph paths.
// It is deliberately small and deterministic: it covers the ignore forms that
// build outputs use in practice (directories, globs, *, ?, **, and ! negation).
type graphIgnoreMatcher struct {
	fs     fileSystem
	root   string
	loaded map[string]bool
	rules  map[string][]gitignoreRule
}

func newGraphIgnoreMatcher(fs fileSystem, root string) *graphIgnoreMatcher {
	return &graphIgnoreMatcher{
		fs:     fs,
		root:   filepath.Clean(root),
		loaded: map[string]bool{},
		rules:  map[string][]gitignoreRule{},
	}
}

// ensureDir loads the .gitignore in one directory, relative to the repo root.
func (m *graphIgnoreMatcher) ensureDir(dirRel string) {
	dirRel = strings.TrimPrefix(path.Clean("/"+filepath.ToSlash(dirRel)), "/")
	if dirRel == "." {
		dirRel = ""
	}
	if m.loaded[dirRel] {
		return
	}
	m.loaded[dirRel] = true
	dir := m.root
	if dirRel != "" {
		dir = filepath.Join(m.root, filepath.FromSlash(dirRel))
	}
	data, err := m.fs.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return
	}
	if rules := parseGitignoreRules(string(data)); len(rules) > 0 {
		m.rules[dirRel] = rules
	}
}

// ensureAncestors loads .gitignore files for every directory above rel, in
// root-to-leaf order.
func (m *graphIgnoreMatcher) ensureAncestors(rel string) {
	rel = filepath.ToSlash(rel)
	m.ensureDir("")
	parts := strings.Split(rel, "/")
	// The last part is the file or directory name, not a parent directory.
	for i := 1; i < len(parts); i++ {
		m.ensureDir(strings.Join(parts[:i], "/"))
	}
}

// isIgnored reports whether rel is ignored. Ancestor directories are checked
// too so directory rules such as "out/" also cover all paths below them.
func (m *graphIgnoreMatcher) isIgnored(rel string, isDir bool) bool {
	rel = filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	rel = strings.TrimPrefix(rel, "./")
	if rel == "." || rel == "" || strings.HasPrefix(rel, "../") {
		return false
	}
	m.ensureAncestors(rel)
	parts := strings.Split(rel, "/")
	// Candidate paths: each ancestor directory, then the path itself.
	candidates := make([]string, 0, len(parts))
	for i := 1; i < len(parts); i++ {
		candidates = append(candidates, strings.Join(parts[:i], "/"))
	}
	candidates = append(candidates, rel)
	ignored := false
	for _, dirRel := range m.ancestorRuleDirs(rel) {
		rules := m.rules[dirRel]
		if len(rules) == 0 {
			continue
		}
		for _, candidate := range candidates {
			scoped := candidate
			if dirRel != "" {
				prefix := dirRel + "/"
				if !strings.HasPrefix(candidate, prefix) {
					continue
				}
				scoped = strings.TrimPrefix(candidate, prefix)
			}
			candidateIsDir := candidate != rel || isDir
			for _, rule := range rules {
				if rule.dirOnly && !candidateIsDir {
					continue
				}
				if rule.re.MatchString(scoped) {
					ignored = !rule.negate
				}
			}
		}
	}
	return ignored
}

func (m *graphIgnoreMatcher) ancestorRuleDirs(rel string) []string {
	var dirs []string
	dirs = append(dirs, "")
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		dirs = append(dirs, strings.Join(parts[:i], "/"))
	}
	return dirs
}

func parseGitignoreRules(content string) []gitignoreRule {
	var rules []gitignoreRule
	for _, raw := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		negate := false
		if strings.HasPrefix(line, "!") {
			negate = true
			line = strings.TrimPrefix(line, "!")
		} else if strings.HasPrefix(line, `\#`) || strings.HasPrefix(line, `\!`) {
			line = line[1:]
		}
		if line == "" {
			continue
		}
		dirOnly := strings.HasSuffix(line, "/")
		line = strings.TrimSuffix(line, "/")
		if line == "" {
			continue
		}
		anchored := strings.HasPrefix(line, "/") || strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		re, err := compileGitignorePattern(line, anchored)
		if err != nil {
			continue
		}
		rules = append(rules, gitignoreRule{re: re, negate: negate, dirOnly: dirOnly})
	}
	return rules
}

// isGraphTestPath reports whether a file is a test source file. Tests are
// still indexed, but query ranking keeps them below production code.
func isGraphTestPath(file string) bool {
	file = strings.ToLower(filepath.ToSlash(file))
	if file == "" {
		return false
	}
	base := path.Base(file)
	if strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") {
		return true
	}
	return strings.Contains(file, "/test/") || strings.HasPrefix(file, "test/") ||
		strings.Contains(file, "/tests/") || strings.HasPrefix(file, "tests/") ||
		strings.Contains(file, "/__tests__/")
}

// isGraphGeneratedPath reports whether a path is a build output or cache path.
// Extraction skips these directories; the same list lets health checks find
// old graphs that indexed them.
func isGraphGeneratedPath(file string) bool {
	file = strings.ToLower(filepath.ToSlash(file))
	if file == "" || strings.HasPrefix(file, "graphify-out/memory/") {
		return false
	}
	for _, part := range strings.Split(file, "/") {
		if graphSkipDirs[part] {
			return true
		}
		if matchesCleanupPattern(part, defaultCleanupPatterns) {
			return true
		}
	}
	base := path.Base(file)
	return strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".min.css") || strings.HasSuffix(base, ".map")
}

func compileGitignorePattern(pattern string, anchored bool) (*regexp.Regexp, error) {
	var b strings.Builder
	if anchored {
		b.WriteString("^")
	} else {
		b.WriteString("(?:^|.*/)")
	}
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				// Collapse ** and optional following slash.
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
				continue
			}
			b.WriteString("[^/]*")
		case '?':
			b.WriteString("[^/]")
		case '[':
			// Keep simple character classes such as [0-9].
			end := strings.IndexByte(pattern[i+1:], ']')
			if end < 0 {
				b.WriteString(`\[`)
				continue
			}
			class := pattern[i+1 : i+1+end]
			class = strings.ReplaceAll(class, `\`, `\\`)
			b.WriteString("[" + class + "]")
			i += end + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}
