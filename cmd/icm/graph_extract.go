package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type extractedSymbol struct {
	id       string
	name     string
	kind     string
	line     int
	endLine  int
	receiver string
}

type extractedImport struct {
	path string
	line int
}

type extractedCall struct {
	fromID string
	target string
	line   int
}

type extractedNote struct {
	line    int
	text    string
	ownerID string
}

type extractedLink struct {
	line   int
	target string
}

type extractedFile struct {
	rel     string
	lang    string
	kind    string
	data    []byte
	deep    bool
	symbols []extractedSymbol
	imports []extractedImport
	calls   []extractedCall
	notes   []extractedNote
	links   []extractedLink
}

var (
	rePyDef        = regexp.MustCompile(`^\s*(?:async\s+)?def\s+([A-Za-z_]\w*)\s*\(`)
	rePyClass      = regexp.MustCompile(`^\s*class\s+([A-Za-z_]\w*)`)
	rePyImport     = regexp.MustCompile(`^\s*import\s+([A-Za-z_][\w.,\s]*)`)
	rePyFrom       = regexp.MustCompile(`^\s*from\s+([A-Za-z_][\w.]*)\s+import\b`)
	reJSFunc       = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)`)
	reJSClass      = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?class\s+([A-Za-z_$][\w$]*)`)
	reJSArrow      = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=\s*(?:async\s*)?(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*=>`)
	reJSFrom       = regexp.MustCompile(`\bfrom\s+['"]([^'"]+)['"]`)
	reJSRequire    = regexp.MustCompile(`\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	reShellFunc    = regexp.MustCompile(`^\s*(?:function\s+)?([A-Za-z_]\w*)\s*\(\)\s*\{?`)
	reSQLCreate    = regexp.MustCompile(`(?i)^\s*create\s+(?:or\s+replace\s+)?(table|view|function|procedure|index)\s+(?:if\s+not\s+exists\s+)?([A-Za-z_][\w.]*)`)
	reGenericDecl  = regexp.MustCompile(`(?i)^\s*(?:export\s+|public\s+|private\s+|protected\s+|static\s+|abstract\s+|final\s+|async\s+)*(class|struct|interface|enum|trait|protocol|record|type|func|fn|function|def|sub|proc)\s+([A-Za-z_]\w*)`)
	reGenericImp   = regexp.MustCompile(`^\s*(?:import|#include|use|source|\.)\s+["'<]?([^"'<>;\s]+)`)
	reCall         = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*\(`)
	reHeading      = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	reMarkdownLink = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	reNote         = regexp.MustCompile(`(?i)\b(?:NOTE|WHY)\s*:|\b(?:ADR|RFC)[-\s]?\d+`)
)

var graphSkipDirs = map[string]bool{
	".git": true, "graphify-out": true, "node_modules": true, "vendor": true,
	"dist": true, "bin": true, "build": true, "out": true, ".freebuff": true,
	".next": true, ".nuxt": true, ".output": true, ".turbo": true,
	".parcel-cache": true, ".svelte-kit": true, "target": true, "coverage": true,
	".venv": true, "venv": true, "env": true, ".cache": true,
	".pytest_cache": true, ".mypy_cache": true, ".tox": true,
	".idea": true, ".vscode": true,
}

func shouldSkipGraphDir(name string) bool {
	return graphSkipDirs[name] || matchesCleanupPattern(name, defaultCleanupPatterns)
}

var graphCallKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true,
	"return": true, "func": true, "function": true, "def": true, "class": true,
	"new": true, "make": true, "len": true, "cap": true, "append": true,
	"copy": true, "delete": true, "panic": true, "recover": true, "print": true,
	"println": true, "printf": true, "sprintf": true, "errorf": true,
	"import": true, "from": true, "require": true, "typeof": true, "sizeof": true,
	"super": true, "this": true, "self": true, "await": true, "async": true,
}

func graphLanguage(rel string) (lang, kind string, ok bool) {
	base := filepath.Base(rel)
	lowerBase := strings.ToLower(base)
	ext := strings.ToLower(filepath.Ext(rel))
	switch ext {
	case ".go":
		return "go", "code", true
	case ".py":
		return "python", "code", true
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript", "code", true
	case ".ts", ".tsx":
		return "typescript", "code", true
	case ".java":
		return "java", "code", true
	case ".c", ".h":
		return "c", "code", true
	case ".cc", ".cpp", ".cxx", ".hpp", ".hh":
		return "cpp", "code", true
	case ".cs":
		return "csharp", "code", true
	case ".rb":
		return "ruby", "code", true
	case ".rs":
		return "rust", "code", true
	case ".php":
		return "php", "code", true
	case ".swift":
		return "swift", "code", true
	case ".kt", ".kts":
		return "kotlin", "code", true
	case ".scala":
		return "scala", "code", true
	case ".sh", ".bash", ".zsh":
		return "shell", "code", true
	case ".sql":
		return "sql", "code", true
	case ".md", ".markdown", ".mdc":
		return "markdown", "doc", true
	case ".json":
		return "json", "config", true
	case ".yaml", ".yml":
		return "yaml", "config", true
	case ".toml":
		return "toml", "config", true
	case ".xml":
		return "xml", "config", true
	case ".html", ".htm":
		return "html", "code", true
	case ".css", ".scss":
		return "css", "code", true
	case ".vue":
		return "vue", "code", true
	case ".svelte":
		return "svelte", "code", true
	case ".proto":
		return "protobuf", "code", true
	case ".graphql", ".gql":
		return "graphql", "code", true
	case ".txt":
		return "text", "text", true
	}
	switch lowerBase {
	case "makefile", "dockerfile", "license", "readme", "go.mod", "go.sum":
		return "text", "text", true
	}
	return "", "", false
}

func (a *app) buildGraph(root string, opt graphOptions) (*Graph, error) {
	root = filepath.Clean(root)
	g := &Graph{
		Version:     graphVersion,
		GeneratedAt: a.graphNow().UTC().Format(time.RFC3339),
		Root:        filepath.ToSlash(root),
		Nodes:       []GraphNode{},
		Edges:       []GraphEdge{},
	}

	ignores := newGraphIgnoreMatcher(a.fs, root)
	var extracted []*extractedFile
	err := a.fs.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p != root && shouldSkipGraphDir(d.Name()) {
				return filepath.SkipDir
			}
			if p != root && ignores.isIgnored(rel, true) {
				return filepath.SkipDir
			}
			ignores.ensureDir(rel)
			return nil
		}
		if ignores.isIgnored(rel, false) {
			return nil
		}
		lang, kind, ok := graphLanguage(rel)
		if !ok {
			return nil
		}
		if opt.CodeOnly && kind != "code" {
			return nil
		}
		maxFileBytes := int64(2 * 1024 * 1024)
		if opt.Deep {
			maxFileBytes = 16 * 1024 * 1024
		}
		if info, err := d.Info(); err == nil && info.Size() > maxFileBytes {
			return nil
		}
		data, err := a.fs.ReadFile(p)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		ef := &extractedFile{rel: rel, lang: lang, kind: kind, data: data, deep: opt.Deep}
		switch {
		case lang == "go":
			extractGoFile(ef)
		case lang == "markdown":
			extractMarkdownFile(ef)
		default:
			extractGenericFile(ef)
		}
		extracted = append(extracted, ef)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(extracted, func(i, j int) bool { return extracted[i].rel < extracted[j].rel })

	seenNodes := map[string]bool{}
	addNode := func(n GraphNode) {
		if n.ID == "" || seenNodes[n.ID] {
			return
		}
		seenNodes[n.ID] = true
		g.Nodes = append(g.Nodes, n)
	}
	addEdge := func(e GraphEdge) {
		if e.Source == "" || e.Target == "" || e.Source == e.Target {
			return
		}
		g.Edges = append(g.Edges, e)
	}

	fileIDs := map[string]bool{}
	symbolsByName := map[string][]string{}
	for _, ef := range extracted {
		fileID := "file:" + ef.rel
		fileIDs[ef.rel] = true
		addNode(GraphNode{
			ID: fileID, Label: filepath.Base(ef.rel), Kind: "file",
			File: ef.rel, Line: 1, Language: ef.lang, Source: "EXTRACTED",
		})
		for _, s := range ef.symbols {
			addNode(GraphNode{
				ID: s.id, Label: s.name, Kind: s.kind, File: ef.rel, Line: s.line,
				Language: ef.lang, Source: "EXTRACTED", Summary: s.receiver,
			})
			symbolsByName[s.name] = append(symbolsByName[s.name], s.id)
			relation := "contains"
			context := "definition"
			if s.kind == "heading" {
				context = "doc"
			}
			addEdge(GraphEdge{
				Source: fileID, Target: s.id, Relation: relation, Context: context,
				Confidence: "EXTRACTED", File: ef.rel, Line: s.line,
			})
		}
		for _, imp := range ef.imports {
			modID := "module:" + imp.path
			addNode(GraphNode{
				ID: modID, Label: imp.path, Kind: "module", Language: "module", Source: "EXTRACTED",
			})
			addEdge(GraphEdge{
				Source: fileID, Target: modID, Relation: "imports", Context: "import",
				Confidence: "EXTRACTED", File: ef.rel, Line: imp.line,
			})
		}
		for _, note := range ef.notes {
			noteID := fmt.Sprintf("note:%s:%d", ef.rel, note.line)
			addNode(GraphNode{
				ID: noteID, Label: truncateLabel(note.text, 140), Kind: "note",
				File: ef.rel, Line: note.line, Language: ef.lang, Source: "EXTRACTED",
			})
			owner := note.ownerID
			if owner == "" {
				owner = fileID
			}
			addEdge(GraphEdge{
				Source: owner, Target: noteID, Relation: "rationale", Context: "note",
				Confidence: "EXTRACTED", File: ef.rel, Line: note.line,
			})
		}
	}

	// Resolve local documentation links after all file nodes exist.
	for _, ef := range extracted {
		fileID := "file:" + ef.rel
		for _, link := range ef.links {
			target := resolveDocLink(ef.rel, link.target)
			if target != "" && fileIDs[target] {
				addEdge(GraphEdge{
					Source: fileID, Target: "file:" + target, Relation: "references",
					Context: "doc", Confidence: "EXTRACTED", File: ef.rel, Line: link.line,
				})
			}
		}
	}

	// Resolve calls to known symbols across files.
	for _, ef := range extracted {
		for _, c := range ef.calls {
			targets := symbolsByName[c.target]
			for _, targetID := range targets {
				if targetID == c.fromID {
					continue
				}
				confidence := "EXTRACTED"
				if len(targets) > 1 {
					confidence = "INFERRED"
				}
				addEdge(GraphEdge{
					Source: c.fromID, Target: targetID, Relation: "calls", Context: "call",
					Confidence: confidence, File: ef.rel, Line: c.line,
				})
			}
		}
	}

	// Include saved lessons as memory nodes.
	if data, err := a.fs.ReadFile(lessonsPath(root)); err == nil {
		lessonsRel := "graphify-out/memory/LESSONS.md"
		lessonsFileID := "file:" + lessonsRel
		addNode(GraphNode{
			ID: lessonsFileID, Label: "LESSONS.md", Kind: "memory",
			File: lessonsRel, Line: 1, Language: "markdown", Source: "EXTRACTED",
		})
		for i, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(line, "- [") {
				continue
			}
			lineNo := i + 1
			lessonID := fmt.Sprintf("lesson:%d", lineNo)
			addNode(GraphNode{
				ID: lessonID, Label: truncateLabel(line, 160), Kind: "lesson",
				File: lessonsRel, Line: lineNo, Language: "markdown", Source: "EXTRACTED",
			})
			addEdge(GraphEdge{
				Source: lessonsFileID, Target: lessonID, Relation: "contains",
				Context: "memory", Confidence: "EXTRACTED", File: lessonsRel, Line: lineNo,
			})
			if stage := lessonStage(line); stage != "" {
				stageRel := "icm/" + stage + "/CONTEXT.md"
				if fileIDs[stageRel] {
					addEdge(GraphEdge{
						Source: lessonID, Target: "file:" + stageRel, Relation: "references",
						Context: "memory", Confidence: "EXTRACTED", File: lessonsRel, Line: lineNo,
					})
				}
			}
		}
	}

	normalizeGraph(g)
	return g, nil
}

func finalizeGraph(g *Graph, opt graphOptions) {
	normalizeGraph(g)
	if !opt.NoCluster {
		clusterGraph(g, opt.NoLabel)
	} else {
		g.Communities = nil
		for i := range g.Nodes {
			g.Nodes[i].Community = ""
		}
	}
	computeGraphStats(g)
}

func (a *app) writeGraphOutputs(root string, g *Graph, opt graphOptions) ([]string, error) {
	outDir := graphOutDir(root)
	if opt.OutDir != "" {
		outDir = graphAbs(root, opt.OutDir)
	}
	graphPath := filepath.Join(outDir, "graph.json")
	reportPath := filepath.Join(outDir, "GRAPH_REPORT.md")
	htmlPath := filepath.Join(outDir, "graph.html")
	if err := a.saveGraphFile(graphPath, g); err != nil {
		return nil, err
	}
	paths := []string{graphPath}
	if err := a.writeFileAtomic(reportPath, []byte(renderGraphReport(g)), 0o644); err != nil {
		return nil, err
	}
	paths = append(paths, reportPath)
	if !opt.NoViz {
		if err := a.writeFileAtomic(htmlPath, []byte(renderGraphHTML(g)), 0o644); err != nil {
			return nil, err
		}
		paths = append(paths, htmlPath)
	}
	return paths, nil
}

func (a *app) runGraphUpdate(root, target string, opt graphOptions) (*Graph, []string, error) {
	target = graphAbs(root, target)
	g, err := a.buildGraph(target, opt)
	if err != nil {
		return nil, nil, err
	}
	finalizeGraph(g, opt)
	paths, err := a.writeGraphOutputs(root, g, opt)
	if err != nil {
		return nil, nil, err
	}
	return g, paths, nil
}

// refreshGraph refreshes graph.json after a lesson is saved. It is best-effort
// and never blocks lesson saving.
func (a *app) refreshGraph(root string) {
	_ = a.refreshGraphChecked(root)
}

func (a *app) refreshGraphChecked(root string) error {
	if a.getenv("ICM_SKIP_GRAPH") == "1" {
		return nil
	}
	g, err := a.buildGraph(root, graphOptions{NoCluster: true, NoViz: true})
	if err != nil {
		return err
	}
	finalizeGraph(g, graphOptions{NoCluster: true})
	return a.saveGraphFile(graphJSONPath(root), g)
}

func extractGoFile(ef *extractedFile) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, ef.rel, ef.data, parser.ParseComments)
	if err != nil {
		extractGenericFile(ef)
		return
	}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path == "" {
			continue
		}
		ef.imports = append(ef.imports, extractedImport{path: path, line: fset.Position(imp.Pos()).Line})
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			kind := "function"
			recv := ""
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = "method"
				recv = goExprName(d.Recv.List[0].Type)
			}
			line := fset.Position(d.Pos()).Line
			endLine := fset.Position(d.End()).Line
			id := uniqueSymbolID(ef, kind, name, line)
			ef.symbols = append(ef.symbols, extractedSymbol{id: id, name: name, kind: kind, line: line, endLine: endLine, receiver: recv})
			if d.Body != nil {
				ast.Inspect(d.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					if target := goCallTarget(call.Fun); target != "" {
						ef.calls = append(ef.calls, extractedCall{fromID: id, target: target, line: fset.Position(call.Pos()).Line})
					}
					return true
				})
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					name := s.Name.Name
					line := fset.Position(s.Pos()).Line
					id := uniqueSymbolID(ef, "type", name, line)
					ef.symbols = append(ef.symbols, extractedSymbol{id: id, name: name, kind: "type", line: line, endLine: line})
				case *ast.ValueSpec:
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					for _, n := range s.Names {
						line := fset.Position(n.Pos()).Line
						id := uniqueSymbolID(ef, kind, n.Name, line)
						ef.symbols = append(ef.symbols, extractedSymbol{id: id, name: n.Name, kind: kind, line: line, endLine: line})
					}
				}
			}
		}
	}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			text := commentText(c.Text)
			if !containsNoteKeyword(text) {
				continue
			}
			line := fset.Position(c.Pos()).Line
			ef.notes = append(ef.notes, extractedNote{line: line, text: text, ownerID: ownerAtLine(ef.symbols, line)})
		}
	}
}

func extractGenericFile(ef *extractedFile) {
	lines := strings.Split(string(ef.data), "\n")
	currentID := ""
	currentName := ""
	callCount := 0
	callLimit := 250
	if ef.deep {
		callLimit = 1000
	}
	for i, raw := range lines {
		lineNo := i + 1
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if containsNoteKeyword(line) {
			owner := currentID
			if owner == "" {
				owner = "file:" + ef.rel
			}
			ef.notes = append(ef.notes, extractedNote{line: lineNo, text: line, ownerID: owner})
		}
		for _, imp := range detectGenericImports(ef.lang, line) {
			ef.imports = append(ef.imports, extractedImport{path: imp, line: lineNo})
		}
		if kind, name, ok := detectGenericSymbol(ef.lang, line); ok {
			id := uniqueSymbolID(ef, kind, name, lineNo)
			ef.symbols = append(ef.symbols, extractedSymbol{id: id, name: name, kind: kind, line: lineNo, endLine: lineNo})
			currentID = id
			currentName = name
		}
		if callCount < callLimit {
			for _, m := range reCall.FindAllStringSubmatch(line, -1) {
				target := m[1]
				if graphCallKeywords[strings.ToLower(target)] || target == currentName {
					continue
				}
				from := currentID
				if from == "" {
					from = "file:" + ef.rel
				}
				ef.calls = append(ef.calls, extractedCall{fromID: from, target: target, line: lineNo})
				callCount++
			}
		}
	}
}

func extractMarkdownFile(ef *extractedFile) {
	lines := strings.Split(string(ef.data), "\n")
	inFence := false
	currentID := ""
	for i, raw := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := reHeading.FindStringSubmatch(trimmed); m != nil {
			text := strings.TrimSpace(m[2])
			slug := graphSlug(text)
			id := fmt.Sprintf("doc:%s:%d:%s", ef.rel, lineNo, slug)
			ef.symbols = append(ef.symbols, extractedSymbol{id: id, name: text, kind: "heading", line: lineNo, endLine: lineNo})
			currentID = id
		}
		if containsNoteKeyword(trimmed) {
			owner := currentID
			if owner == "" {
				owner = "file:" + ef.rel
			}
			ef.notes = append(ef.notes, extractedNote{line: lineNo, text: trimmed, ownerID: owner})
		}
		for _, m := range reMarkdownLink.FindAllStringSubmatch(trimmed, -1) {
			target := m[1]
			lower := strings.ToLower(target)
			if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
				strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(target, "#") {
				continue
			}
			ef.links = append(ef.links, extractedLink{line: lineNo, target: target})
		}
	}
}

func detectGenericSymbol(lang, line string) (kind, name string, ok bool) {
	switch lang {
	case "python":
		if m := rePyDef.FindStringSubmatch(line); m != nil {
			return "function", m[1], true
		}
		if m := rePyClass.FindStringSubmatch(line); m != nil {
			return "class", m[1], true
		}
	case "javascript", "typescript":
		if m := reJSFunc.FindStringSubmatch(line); m != nil {
			return "function", m[1], true
		}
		if m := reJSClass.FindStringSubmatch(line); m != nil {
			return "class", m[1], true
		}
		if m := reJSArrow.FindStringSubmatch(line); m != nil {
			return "function", m[1], true
		}
	case "shell":
		if m := reShellFunc.FindStringSubmatch(line); m != nil {
			return "function", m[1], true
		}
	case "sql":
		if m := reSQLCreate.FindStringSubmatch(line); m != nil {
			return strings.ToLower(m[1]), m[2], true
		}
	default:
		if m := reGenericDecl.FindStringSubmatch(line); m != nil {
			return strings.ToLower(m[1]), m[2], true
		}
	}
	return "", "", false
}

func detectGenericImports(lang, line string) []string {
	switch lang {
	case "python":
		if m := rePyFrom.FindStringSubmatch(line); m != nil {
			return []string{m[1]}
		}
		if m := rePyImport.FindStringSubmatch(line); m != nil {
			var out []string
			for _, part := range strings.Split(m[1], ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					out = append(out, part)
				}
			}
			return out
		}
	case "javascript", "typescript":
		if m := reJSFrom.FindStringSubmatch(line); m != nil {
			return []string{m[1]}
		}
		if m := reJSRequire.FindStringSubmatch(line); m != nil {
			return []string{m[1]}
		}
	default:
		if m := reGenericImp.FindStringSubmatch(line); m != nil {
			return []string{m[1]}
		}
	}
	return nil
}

func uniqueSymbolID(ef *extractedFile, kind, name string, line int) string {
	base := fmt.Sprintf("symbol:%s:%s:%s", ef.rel, kind, name)
	for _, s := range ef.symbols {
		if s.id == base {
			return fmt.Sprintf("%s:%d", base, line)
		}
	}
	return base
}

func goExprName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return goExprName(e.X)
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.IndexExpr:
		return goExprName(e.X)
	}
	return ""
}

func goCallTarget(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.IndexExpr:
		return goCallTarget(e.X)
	case *ast.ParenExpr:
		return goCallTarget(e.X)
	}
	return ""
}

func commentText(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "//")
	text = strings.TrimPrefix(text, "/*")
	text = strings.TrimSuffix(text, "*/")
	return strings.TrimSpace(text)
}

func containsNoteKeyword(text string) bool {
	return reNote.MatchString(text)
}

func ownerAtLine(symbols []extractedSymbol, line int) string {
	owner := ""
	bestLine := -1
	for _, s := range symbols {
		end := s.endLine
		if end == 0 {
			end = s.line
		}
		if line >= s.line && line <= end && s.line >= bestLine {
			owner = s.id
			bestLine = s.line
		}
	}
	return owner
}

func resolveDocLink(fromRel, target string) string {
	target = strings.SplitN(target, "#", 2)[0]
	if target == "" {
		return ""
	}
	if strings.HasPrefix(target, "/") {
		target = strings.TrimPrefix(target, "/")
		return filepath.ToSlash(filepath.Clean(target))
	}
	dir := filepath.Dir(filepath.FromSlash(fromRel))
	joined := filepath.Join(dir, filepath.FromSlash(target))
	return filepath.ToSlash(filepath.Clean(joined))
}

func lessonStage(line string) string {
	idx := strings.Index(line, "] [")
	if idx < 0 {
		return ""
	}
	rest := line[idx+3:]
	end := strings.Index(rest, "]")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:end])
}

func graphSlug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "section"
	}
	return b.String()
}

func truncateLabel(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	if max <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}
