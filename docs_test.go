package icmassets

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

var requiredDocs = []string{
	"docs/README.md",
	"docs/architecture.md",
	"docs/cli-reference.md",
	"docs/comparison.md",
	"docs/concepts.md",
	"docs/contributing.md",
	"docs/faq.md",
	"docs/getting-started.md",
	"docs/graphify.md",
	"docs/installation.md",
	"docs/operating-systems.md",
	"docs/security-privacy.md",
	"docs/troubleshooting.md",
	"docs/workflows.md",
	"docs/agents/README.md",
	"docs/agents/claude-code.md",
	"docs/agents/codex.md",
	"docs/agents/cursor.md",
	"docs/agents/gemini-cli.md",
	"docs/agents/vscode.md",
	"docs/agents/generic-agents.md",
}

func markdownFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	skipDirs := map[string]bool{
		"bin":          true,
		"dist":         true,
		"graphify-out": true,
		"node_modules": true,
		"vendor":       true,
	}
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			// Skip other hidden folders such as git metadata, but keep Cursor rules.
			if path != "." && ((strings.HasPrefix(name, ".") && name != ".cursor") || skipDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".md" || ext == ".mdc" {
			files = append(files, filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	return files
}

var (
	fenceRe      = regexp.MustCompile("(?s)```.*?```")
	inlineCodeRe = regexp.MustCompile("`[^`]*`")
	linkRe       = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	headingRe    = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+?)[ \t]*#*[ \t]*$`)
)

func stripCode(md string) string {
	md = fenceRe.ReplaceAllString(md, "")
	return inlineCodeRe.ReplaceAllString(md, "")
}

func slugify(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(heading)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_':
			b.WriteRune(r)
		}
	}
	return strings.ReplaceAll(b.String(), " ", "-")
}

func anchorsIn(md string) map[string]bool {
	anchors := map[string]bool{}
	// Remove fenced code blocks, but keep inline code in headings because
	// GitHub anchor slugs include its text (backticks are dropped by slugify).
	for _, m := range headingRe.FindAllStringSubmatch(fenceRe.ReplaceAllString(md, ""), -1) {
		anchors[slugify(m[1])] = true
	}
	return anchors
}

func TestDocsRequiredFilesExist(t *testing.T) {
	for _, rel := range requiredDocs {
		info, err := os.Stat(rel)
		if err != nil {
			t.Errorf("required doc missing: %s: %v", rel, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("required doc is empty: %s", rel)
		}
	}
}

func TestDocsIndexListsEveryDoc(t *testing.T) {
	indexData, err := os.ReadFile("docs/README.md")
	if err != nil {
		t.Fatal(err)
	}
	linked := map[string]bool{}
	for _, m := range linkRe.FindAllStringSubmatch(stripCode(string(indexData)), -1) {
		target := m[1]
		if strings.Contains(target, "://") || strings.HasPrefix(target, "#") {
			continue
		}
		pathPart, _, _ := strings.Cut(target, "#")
		if pathPart == "" {
			continue
		}
		linked[filepath.ToSlash(filepath.Clean(filepath.Join("docs", pathPart)))] = true
	}

	docs := markdownFiles(t)
	for _, f := range docs {
		if !strings.HasPrefix(f, "docs/") || f == "docs/README.md" {
			continue
		}
		if !linked[f] {
			t.Errorf("%s is not linked from docs/README.md", f)
		}
	}

	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "docs/README.md") {
		t.Error("README.md must link to docs/README.md")
	}
}

func TestDocsLinksResolve(t *testing.T) {
	anchorCache := map[string]map[string]bool{}
	for _, file := range markdownFiles(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		content := stripCode(string(data))
		for _, m := range linkRe.FindAllStringSubmatch(content, -1) {
			target := m[1]
			lower := strings.ToLower(target)
			if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
				strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") {
				continue
			}
			pathPart, anchor, hasAnchor := strings.Cut(target, "#")
			targetFile := file
			if pathPart != "" {
				targetFile = filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(file), filepath.FromSlash(pathPart))))
				if _, err := os.Stat(targetFile); err != nil {
					t.Errorf("%s: broken link %q (missing %s)", file, target, targetFile)
					continue
				}
			}
			if hasAnchor && anchor != "" && strings.HasSuffix(strings.ToLower(targetFile), ".md") {
				anchors, ok := anchorCache[targetFile]
				if !ok {
					targetData, err := os.ReadFile(targetFile)
					if err != nil {
						t.Errorf("%s: cannot read link target %s: %v", file, targetFile, err)
						continue
					}
					anchors = anchorsIn(string(targetData))
					anchorCache[targetFile] = anchors
				}
				if !anchors[anchor] {
					t.Errorf("%s: broken anchor %q in link %q", file, anchor, target)
				}
			}
		}
	}
}

func TestDocsHaveNoInternalBrandNames(t *testing.T) {
	bad := []string{"free" + "buff", "code" + "buff"}
	for _, file := range markdownFiles(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(data))
		for _, word := range bad {
			if strings.Contains(lower, word) {
				t.Errorf("%s contains internal brand text %q", file, word)
			}
		}
	}
}

func TestNoLegacyRuntimeFiles(t *testing.T) {
	skipDirs := map[string]bool{
		".git":         true,
		"bin":          true,
		"dist":         true,
		"graphify-out": true,
		"node_modules": true,
		"vendor":       true,
		"tmp":          true,
	}
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != "." && (skipDirs[name] || (strings.HasPrefix(name, ".") && name != ".cursor" && name != ".github")) {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".py" || ext == ".pyc" || ext == ".pyo" || ext == ".sh" || ext == ".bash" || ext == ".zsh" {
			if filepath.ToSlash(path) == "install.sh" {
				return nil
			}
			t.Errorf("legacy runtime file must not exist: %s", filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadmeCoversBothProducts(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(data)
	}

	readme := read("README.md")
	for _, want := range []string{
		"https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory",
		"https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory",
		"editors/vscode/README.md",
		"editors/vscode/CHANGELOG.md",
		"code --install-extension AkashdeepPatra.icm-agent-memory",
		"filter=v%2A",
		"filter=extension-v%2A",
		"docs/project-management.md",
		"docs/assets/extension-stages.png",
		"docs/assets/extension-lessons.png",
		"docs/assets/extension-tools.png",
		"docs/assets/extension-mcp.png",
		"docs/assets/extension-graph.png",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("README.md is missing %q", want)
		}
	}
	if strings.Contains(readme, "/releases/latest") {
		t.Error("README.md must not use /releases/latest; it can point to an extension release")
	}

	index := read("docs/README.md")
	for _, want := range []string{
		"../editors/vscode/README.md",
		"../editors/vscode/CHANGELOG.md",
		"project-management.md",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("docs/README.md is missing %q", want)
		}
	}

	ext := read("editors/vscode/README.md")
	for _, want := range []string{
		"https://marketplace.visualstudio.com/items?itemName=AkashdeepPatra.icm-agent-memory",
		"https://open-vsx.org/extension/AkashdeepPatra/icm-agent-memory",
		"docs/assets/extension-stages.png",
		"docs/assets/extension-lessons.png",
		"docs/assets/extension-tools.png",
		"docs/assets/extension-mcp.png",
		"docs/assets/extension-graph.png",
		"docs/assets/extension-stages-light.png",
		"docs/assets/extension-lessons-light.png",
		"docs/assets/extension-graph-light.png",
		"## MCP",
	} {
		if !strings.Contains(ext, want) {
			t.Errorf("editors/vscode/README.md is missing %q", want)
		}
	}
}

func TestDocsHaveNoLegacyRuntimeReferences(t *testing.T) {
	bad := []string{
		"icm-memory.sh", "icm-guide.sh", "python3", "pip3", "graphifyy",
		"auto_memory", "auto_cleanup", "auto_trigger", "real_integration",
		"icm_skip_graphify", "graphify update", "graphify install", ".graphify_learning.json",
		"icm_agent_bg", "background loop", "local fallback", "legacy", "python",
	}
	for _, file := range markdownFiles(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(data))
		for _, word := range bad {
			if strings.Contains(lower, word) {
				t.Errorf("%s contains legacy runtime reference %q", file, word)
			}
		}
	}
}
