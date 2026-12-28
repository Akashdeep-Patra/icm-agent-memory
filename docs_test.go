package icmassets

import (
	"encoding/json"
	"fmt"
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

var legacyPalette = []string{
	"#4338ca", "#1e1b4b", "#6366f1", "#7c3aed", "#8b5cf6", "#a78bfa", "#4f46e5", "#3730a3",
}

// brandTextFiles lists tracked-style text files that can hold colors, version
// strings, or asset references. Generated, hidden, and dependency folders are skipped.
func brandTextFiles(t *testing.T) []string {
	t.Helper()
	skipDirs := map[string]bool{
		"bin": true, "dist": true, "dist-vsix": true, "graphify-out": true,
		"node_modules": true, "vendor": true, "out": true,
	}
	exts := map[string]bool{
		".md": true, ".mdc": true, ".svg": true, ".css": true, ".html": true,
		".json": true, ".webmanifest": true, ".ts": true, ".tsx": true,
		".mjs": true, ".js": true, ".go": true, ".yml": true, ".yaml": true,
	}
	var files []string
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != "." && ((strings.HasPrefix(name, ".") && name != ".cursor" && name != ".github") || skipDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		if exts[strings.ToLower(filepath.Ext(path))] {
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

func TestDocsBrandAssetsUsePaperAndClay(t *testing.T) {
	required := []string{
		"docs/brand/banner.svg",
		"docs/brand/banner.png",
		"docs/brand/icon.svg",
		"docs/brand/icon-400.png",
		"editors/vscode/media/icon.png",
		"editors/vscode/media/activity.svg",
	}
	for _, rel := range required {
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Errorf("brand asset missing: %s: %v", rel, err)
			continue
		}
		if len(data) == 0 {
			t.Errorf("brand asset is empty: %s", rel)
			continue
		}
		if strings.HasSuffix(rel, ".png") && !strings.HasPrefix(string(data), "\x89PNG\r\n\x1a\n") {
			t.Errorf("%s is not a PNG file", rel)
		}
	}

	for rel, colors := range map[string][]string{
		"docs/brand/banner.svg": {"#f6f4ef", "#1f1d1a", "#b0563a"},
		"docs/brand/icon.svg":   {"#f6f4ef", "#1f1d1a", "#b0563a"},
	} {
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Errorf("read %s: %v", rel, err)
			continue
		}
		lower := strings.ToLower(string(data))
		for _, color := range colors {
			if !strings.Contains(lower, color) {
				t.Errorf("%s is missing Paper & Clay color %s", rel, color)
			}
		}
	}
	if activity, err := os.ReadFile("editors/vscode/media/activity.svg"); err == nil && !strings.Contains(string(activity), "currentColor") {
		t.Error("editors/vscode/media/activity.svg must use currentColor so it follows the editor theme")
	}

	var pkg struct {
		Icon          string `json:"icon"`
		GalleryBanner struct {
			Color string `json:"color"`
		} `json:"galleryBanner"`
		Contributes struct {
			ViewsContainers struct {
				Activitybar []struct {
					Icon string `json:"icon"`
				} `json:"activitybar"`
			} `json:"viewsContainers"`
		} `json:"contributes"`
	}
	pkgData, err := os.ReadFile("editors/vscode/package.json")
	if err != nil {
		t.Fatalf("read editors/vscode/package.json: %v", err)
	}
	if err := json.Unmarshal(pkgData, &pkg); err != nil {
		t.Fatalf("parse editors/vscode/package.json: %v", err)
	}
	if pkg.Icon != "media/icon.png" {
		t.Errorf("editors/vscode/package.json icon = %q, want media/icon.png", pkg.Icon)
	}
	if pkg.GalleryBanner.Color != "#1f1d1a" {
		t.Errorf("editors/vscode/package.json galleryBanner.color = %q, want #1f1d1a", pkg.GalleryBanner.Color)
	}
	if len(pkg.Contributes.ViewsContainers.Activitybar) == 0 || pkg.Contributes.ViewsContainers.Activitybar[0].Icon != "media/activity.svg" {
		t.Error("editors/vscode/package.json activity bar icon must be media/activity.svg")
	}

	for _, rel := range []string{"README.md", "editors/vscode/README.md"} {
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Errorf("read %s: %v", rel, err)
			continue
		}
		lower := strings.ToLower(string(data))
		for _, want := range []string{"labelcolor=1f1d1a", "color=b0563a"} {
			if !strings.Contains(lower, want) {
				t.Errorf("%s badges must use Paper & Clay colors (%s)", rel, want)
			}
		}
	}

	for _, file := range brandTextFiles(t) {
		if file == "docs_test.go" {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(data))
		for _, color := range legacyPalette {
			if strings.Contains(lower, color) {
				t.Errorf("%s contains legacy violet color %s; use Paper & Clay colors", file, color)
			}
		}
	}
}

func TestDocsVersionsMatchPackage(t *testing.T) {
	var pkg struct {
		Version string `json:"version"`
		Icm     struct {
			CliVersion string `json:"cliVersion"`
		} `json:"icm"`
	}
	data, err := os.ReadFile("editors/vscode/package.json")
	if err != nil {
		t.Fatalf("read editors/vscode/package.json: %v", err)
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		t.Fatalf("parse editors/vscode/package.json: %v", err)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(pkg.Version) {
		t.Fatalf("editors/vscode/package.json version %q is not plain x.y.z", pkg.Version)
	}
	if pkg.Icm.CliVersion == "" {
		t.Fatal("editors/vscode/package.json must declare icm.cliVersion")
	}

	var lock struct {
		Version  string `json:"version"`
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	lockData, err := os.ReadFile("editors/vscode/package-lock.json")
	if err != nil {
		t.Fatalf("read editors/vscode/package-lock.json: %v", err)
	}
	if err := json.Unmarshal(lockData, &lock); err != nil {
		t.Fatalf("parse editors/vscode/package-lock.json: %v", err)
	}
	if lock.Version != pkg.Version || lock.Packages[""].Version != pkg.Version {
		t.Errorf("editors/vscode/package-lock.json version (%q, %q) does not match package.json %s", lock.Version, lock.Packages[""].Version, pkg.Version)
	}

	changelog, err := os.ReadFile("editors/vscode/CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	firstHeading := regexp.MustCompile(`(?m)^##\s+(\S+)\s*$`).FindStringSubmatch(string(changelog))
	if firstHeading == nil || firstHeading[1] != pkg.Version {
		t.Errorf("editors/vscode/CHANGELOG.md top entry must be ## %s", pkg.Version)
	}

	wantSubstrings := map[string][]string{
		"README.md": {
			fmt.Sprintf("Extension `%s` is tested with CLI `v%s`", pkg.Version, pkg.Icm.CliVersion),
		},
		"editors/vscode/README.md": {
			fmt.Sprintf("Extension `%s` is tested with CLI `v%s`", pkg.Version, pkg.Icm.CliVersion),
		},
		"RELEASING.md": {
			fmt.Sprintf("extension `%s` (tested with CLI `v%s`", pkg.Version, pkg.Icm.CliVersion),
		},
		"docs/README.md": {
			fmt.Sprintf("The extension is `%s` (tested with CLI `v%s`", pkg.Version, pkg.Icm.CliVersion),
		},
		"docs/project-management.md": {
			fmt.Sprintf("| `%s` | `%s` (tested; `1.3.3`+ supported) |", pkg.Version, pkg.Icm.CliVersion),
			fmt.Sprintf("The extension is `%s` and the CLI is `v%s`.", pkg.Version, pkg.Icm.CliVersion),
		},
		"docs/distribution.md": {
			fmt.Sprintf("icm-agent-memory@%s", pkg.Version),
		},
	}
	for rel, wants := range wantSubstrings {
		body, err := os.ReadFile(rel)
		if err != nil {
			t.Errorf("read %s: %v", rel, err)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(string(body), want) {
				t.Errorf("%s must contain %q; update the version docs with package.json version %s", rel, want, pkg.Version)
			}
		}
	}
}

func TestDocsAssetsAreReferenced(t *testing.T) {
	var assets []string
	for _, dir := range []string{"docs/assets", "docs/brand", "editors/vscode/media"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				assets = append(assets, filepath.ToSlash(filepath.Join(dir, entry.Name())))
			}
		}
	}

	var corpus strings.Builder
	for _, file := range brandTextFiles(t) {
		if file == "docs_test.go" {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		corpus.Write(data)
		corpus.WriteByte('\n')
	}
	text := corpus.String()
	for _, asset := range assets {
		if !strings.Contains(text, filepath.Base(asset)) {
			t.Errorf("asset %s is not referenced by any doc, config, or source file; remove it or link it", asset)
		}
	}
}
