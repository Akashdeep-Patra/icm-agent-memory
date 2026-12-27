package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	healthStaleMemoryMinDays    = 7
	healthStaleMemoryMinCommits = 5
)

type doctorCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

type healthIssue struct {
	Severity string `json:"severity"` // warn or error
	Code     string `json:"code"`
	Message  string `json:"message"`
	Fix      string `json:"fix,omitempty"`
	AutoFix  bool   `json:"auto_fix,omitempty"`
}

type graphHealthInfo struct {
	Path           string   `json:"-"`
	Exists         bool     `json:"exists"`
	GeneratedAt    string   `json:"generated_at,omitempty"`
	Root           string   `json:"-"`
	RootMismatch   bool     `json:"root_mismatch"`
	Stale          bool     `json:"stale"`
	CommitsBehind  int      `json:"commits_behind"`
	Nodes          int      `json:"nodes"`
	Edges          int      `json:"edges"`
	Communities    int      `json:"communities"`
	IgnoredNodes   int      `json:"ignored_nodes"`
	IgnoredEdges   int      `json:"ignored_edges"`
	MissingOutputs []string `json:"missing_outputs,omitempty"`
	StaleOutputs   []string `json:"stale_outputs,omitempty"`
	Valid          bool     `json:"valid"`
}

type memoryHealthInfo struct {
	Path                     string `json:"-"`
	Exists                   bool   `json:"exists"`
	Lessons                  int    `json:"lessons"`
	Pinned                   int    `json:"pinned"`
	LowSignal                int    `json:"low_signal"`
	LatestAt                 string `json:"latest_at,omitempty"`
	DaysSinceLatest          int    `json:"days_since_latest"`
	CommitsSinceLatestLesson int    `json:"commits_since_latest_lesson"`
	Stale                    bool   `json:"stale"`
	StageFiles               int    `json:"stage_files"`
	StageTemplates           int    `json:"stage_templates"`
}

type healthReport struct {
	Status   string           `json:"status"`
	Warnings int              `json:"warnings"`
	Errors   int              `json:"errors"`
	Graph    graphHealthInfo  `json:"graph"`
	Memory   memoryHealthInfo `json:"memory"`
	Issues   []healthIssue    `json:"issues"`
}

func (a *app) gitHeadUnix(root string) (int64, bool) {
	out, err := a.runOutput("git", "-C", root, "log", "-1", "--format=%ct")
	if err != nil {
		return 0, false
	}
	var ts int64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &ts); err != nil || ts <= 0 {
		return 0, false
	}
	return ts, true
}

func (a *app) gitCountSince(root string, t time.Time) int {
	if t.IsZero() {
		return 0
	}
	out, err := a.runOutput("git", "-C", root, "rev-list", "--count", "--since="+t.UTC().Format(time.RFC3339), "HEAD")
	if err != nil {
		return 0
	}
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &n); err != nil {
		return 0
	}
	return n
}

// countGraphableCodeFiles is a quick skip-aware count used to distinguish a
// fresh empty project from a real repository with no graph.
func (a *app) countGraphableCodeFiles(root string) int {
	ignores := newGraphIgnoreMatcher(a.fs, root)
	count := 0
	_ = a.fs.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p != root && (shouldSkipGraphDir(d.Name()) || ignores.isIgnored(rel, true)) {
				return filepath.SkipDir
			}
			ignores.ensureDir(rel)
			return nil
		}
		if ignores.isIgnored(rel, false) {
			return nil
		}
		if _, kind, ok := graphLanguage(rel); ok && kind == "code" {
			count++
		}
		return nil
	})
	return count
}

func (a *app) inspectGraphHealth(root string) (graphHealthInfo, []healthIssue) {
	info := graphHealthInfo{Path: graphJSONPath(root)}
	var issues []healthIssue
	codeFiles := a.countGraphableCodeFiles(root)
	st, statErr := a.fs.Stat(info.Path)
	if statErr != nil {
		if codeFiles > 0 {
			issues = append(issues, healthIssue{
				Severity: "warn", Code: "graph_missing",
				Message: fmt.Sprintf("graph is missing for %d code files", codeFiles),
				Fix:     "icm graph update .", AutoFix: true,
			})
		}
		return info, issues
	}
	info.Exists = true
	g, err := a.loadGraphFile(info.Path)
	if err != nil {
		issues = append(issues, healthIssue{
			Severity: "error", Code: "graph_invalid",
			Message: "graph file cannot be read: " + err.Error(),
			Fix:     "icm graph update .", AutoFix: true,
		})
		return info, issues
	}
	info.Valid = true
	info.GeneratedAt = g.GeneratedAt
	info.Root = g.Root
	info.Nodes = len(g.Nodes)
	info.Edges = len(g.Edges)
	info.Communities = len(g.Communities)

	if g.Root != "" && filepath.Clean(filepath.FromSlash(g.Root)) != filepath.Clean(root) {
		info.RootMismatch = true
		issues = append(issues, healthIssue{
			Severity: "warn", Code: "graph_root_mismatch",
			Message: "graph was built for a different folder",
			Fix:     "icm graph update .", AutoFix: true,
		})
	}
	if codeFiles > 0 && len(g.Nodes) == 0 {
		issues = append(issues, healthIssue{
			Severity: "warn", Code: "graph_empty",
			Message: "graph is empty although code files exist",
			Fix:     "icm graph update .", AutoFix: true,
		})
	}

	// Find old graphs that included ignored or build-output files.
	ignores := newGraphIgnoreMatcher(a.fs, root)
	ignoredNodeIDs := map[string]bool{}
	for _, n := range g.Nodes {
		if n.File == "" || strings.HasPrefix(n.File, "graphify-out/memory/") {
			continue
		}
		if isGraphGeneratedPath(n.File) || ignores.isIgnored(n.File, false) {
			info.IgnoredNodes++
			ignoredNodeIDs[n.ID] = true
		}
	}
	for _, e := range g.Edges {
		if strings.HasPrefix(e.File, "graphify-out/memory/") {
			continue
		}
		if e.File != "" && (isGraphGeneratedPath(e.File) || ignores.isIgnored(e.File, false)) {
			info.IgnoredEdges++
			continue
		}
		if ignoredNodeIDs[e.Source] || ignoredNodeIDs[e.Target] {
			info.IgnoredEdges++
		}
	}
	if info.IgnoredNodes > 0 || info.IgnoredEdges > 0 {
		issues = append(issues, healthIssue{
			Severity: "warn", Code: "graph_ignored_files",
			Message: fmt.Sprintf("graph includes %d ignored/build nodes and %d related edges", info.IgnoredNodes, info.IgnoredEdges),
			Fix:     "icm graph update .", AutoFix: true,
		})
	}

	// Freshness against git history when git is available.
	if strings.TrimSpace(g.GeneratedAt) != "" {
		if gt, err := time.Parse(time.RFC3339, g.GeneratedAt); err == nil {
			if head, ok := a.gitHeadUnix(root); ok && head > gt.Unix()+2 {
				info.Stale = true
				info.CommitsBehind = a.gitCountSince(root, gt)
				if info.CommitsBehind <= 0 {
					info.CommitsBehind = 1
				}
				issues = append(issues, healthIssue{
					Severity: "warn", Code: "graph_stale",
					Message: fmt.Sprintf("graph is %d commit(s) behind HEAD", info.CommitsBehind),
					Fix:     "icm graph update .", AutoFix: true,
				})
			}
		}
	}

	reportPath := filepath.Join(filepath.Dir(info.Path), "GRAPH_REPORT.md")
	htmlPath := graphHTMLPath(root)
	for _, item := range []struct {
		path string
		name string
	}{{reportPath, "GRAPH_REPORT.md"}, {htmlPath, "graph.html"}} {
		outStat, err := a.fs.Stat(item.path)
		if err != nil {
			info.MissingOutputs = append(info.MissingOutputs, item.name)
			continue
		}
		if !outStat.ModTime().IsZero() && !st.ModTime().IsZero() && st.ModTime().After(outStat.ModTime().Add(2*time.Second)) {
			info.StaleOutputs = append(info.StaleOutputs, item.name)
		}
	}
	if len(info.MissingOutputs) > 0 || len(info.StaleOutputs) > 0 {
		var parts []string
		if len(info.MissingOutputs) > 0 {
			parts = append(parts, "missing "+strings.Join(info.MissingOutputs, ", "))
		}
		if len(info.StaleOutputs) > 0 {
			parts = append(parts, "older than graph.json: "+strings.Join(info.StaleOutputs, ", "))
		}
		issues = append(issues, healthIssue{
			Severity: "warn", Code: "graph_outputs_stale",
			Message: "graph outputs are stale (" + strings.Join(parts, "; ") + ")",
			Fix:     "icm graph update .", AutoFix: true,
		})
	}
	return info, issues
}

func (a *app) inspectMemoryHealth(root string, graphExists bool) (memoryHealthInfo, []healthIssue) {
	info := memoryHealthInfo{Path: lessonsPath(root)}
	var issues []healthIssue
	now := a.now()
	data, err := a.fs.ReadFile(info.Path)
	if err != nil {
		if os.IsNotExist(err) && graphExists {
			issues = append(issues, healthIssue{
				Severity: "warn", Code: "memory_missing",
				Message: "lessons file is missing",
				Fix:     "icm init", AutoFix: true,
			})
		}
	} else {
		info.Exists = true
		records := parseLessonRecords(string(data))
		info.Lessons = len(records)
		var latest time.Time
		for _, rec := range records {
			if rec.pinned {
				info.Pinned++
			}
			if isLowSignalLesson(rec.text) {
				info.LowSignal++
			}
			if rec.hasTS && rec.ts.After(latest) {
				latest = rec.ts
			}
		}
		if !latest.IsZero() {
			info.LatestAt = latest.Format("2006-01-02 15:04:05")
			if now.After(latest) {
				info.DaysSinceLatest = int(now.Sub(latest).Hours() / 24)
			}
			info.CommitsSinceLatestLesson = a.gitCountSince(root, latest)
			if info.DaysSinceLatest >= healthStaleMemoryMinDays && info.CommitsSinceLatestLesson >= healthStaleMemoryMinCommits {
				info.Stale = true
				issues = append(issues, healthIssue{
					Severity: "warn", Code: "memory_stale",
					Message: fmt.Sprintf("latest lesson is %d days and %d commits old", info.DaysSinceLatest, info.CommitsSinceLatestLesson),
					Fix:     "add a 'Lesson: ...' commit line or run: icm remember \"lesson\" <stage>",
				})
			}
		}
		if info.LowSignal > 0 {
			issues = append(issues, healthIssue{
				Severity: "warn", Code: "memory_low_signal",
				Message: fmt.Sprintf("%d of %d lessons look like placeholders or test lessons", info.LowSignal, info.Lessons),
				Fix:     "review graphify-out/memory/LESSONS.md; edit out placeholder lines by hand",
			})
		}
	}
	for _, f := range icmFolders {
		p := filepath.Join(root, "icm", f.name, "CONTEXT.md")
		stat, err := a.fs.Stat(p)
		if err != nil || stat.IsDir() {
			continue
		}
		info.StageFiles++
		disk, err := a.fs.ReadFile(p)
		if err != nil {
			continue
		}
		tpl, err := embeddedAsset(f.asset)
		if err == nil && strings.TrimSpace(string(disk)) == strings.TrimSpace(string(tpl)) {
			info.StageTemplates++
		}
	}
	hasActivity := info.HasActivity(graphExists, a.gitHeadUnixExists(root))
	if hasActivity && info.StageFiles > 0 && info.StageTemplates == info.StageFiles {
		issues = append(issues, healthIssue{
			Severity: "warn", Code: "stage_contexts_template",
			Message: fmt.Sprintf("all %d stage CONTEXT.md files still match starter templates", info.StageFiles),
			Fix:     "write project facts into the stages that matter (edit icm/*/CONTEXT.md)",
		})
	}
	return info, issues
}

func (i memoryHealthInfo) HasActivity(graphExists, hasGit bool) bool {
	return graphExists || hasGit || i.Lessons > 0
}

func (a *app) gitHeadUnixExists(root string) bool {
	_, ok := a.gitHeadUnix(root)
	return ok
}

func (a *app) buildHealthReport(root string) healthReport {
	graph, graphIssues := a.inspectGraphHealth(root)
	mem, memIssues := a.inspectMemoryHealth(root, graph.Exists)
	issues := append([]healthIssue{}, graphIssues...)
	issues = append(issues, memIssues...)
	report := healthReport{Graph: graph, Memory: mem, Issues: issues, Status: "ok"}
	for _, issue := range issues {
		if issue.Severity == "error" {
			report.Errors++
		} else {
			report.Warnings++
		}
	}
	if report.Errors > 0 {
		report.Status = "error"
	} else if report.Warnings > 0 {
		report.Status = "warning"
	}
	return report
}

func (a *app) sessionHealthNotice(root string) string {
	report := a.buildHealthReport(root)
	if len(report.Issues) == 0 {
		return ""
	}
	return fmt.Sprintf("%d health warning(s); run 'icm doctor' or 'icm doctor --fix'", len(report.Issues))
}

func (a *app) coreDoctorChecks(root string) ([]doctorCheck, bool) {
	var checks []doctorCheck
	icmOK := true
	for _, f := range icmFolders {
		if _, err := a.fs.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err != nil {
			icmOK = false
		}
	}
	checks = append(checks, doctorCheck{Name: "ICM folders exist (run 'icm init' if missing)", OK: icmOK})

	filesOK := true
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"} {
		if _, err := a.fs.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			filesOK = false
		}
	}
	if !a.hasCursorRule(root) {
		filesOK = false
	}
	checks = append(checks, doctorCheck{Name: "harness rule files exist", OK: filesOK})
	checks = append(checks, doctorCheck{Name: "cleanup refuses unsafe base path", OK: !a.isSafeBase("/") && !a.isSafeBase(string(filepath.Separator))})
	if home, err := a.homeDir(); err == nil {
		checks = append(checks, doctorCheck{Name: "cleanup refuses home directory", OK: !a.isSafeBase(home)})
	}
	checks = append(checks, doctorCheck{Name: "harness detection runs", OK: a.detectHarnessRuntime() != ""})
	if _, err := a.loadAutoConfig(root); err != nil {
		checks = append(checks, doctorCheck{Name: "auto config is valid", OK: false})
	} else {
		checks = append(checks, doctorCheck{Name: "auto config is valid", OK: true})
	}
	failed := false
	for _, c := range checks {
		if !c.OK {
			failed = true
		}
	}
	return checks, failed
}

func (a *app) ensureBaseline(root string) ([]string, error) {
	var fixed []string
	for _, f := range icmFolders {
		data, err := embeddedAsset(f.asset)
		if err != nil {
			return fixed, err
		}
		rel := filepath.ToSlash(filepath.Join("icm", f.name, "CONTEXT.md"))
		ok, err := a.writeIfMissing(filepath.Join(root, filepath.FromSlash(rel)), data, 0o644)
		if err != nil {
			return fixed, err
		}
		if ok {
			fixed = append(fixed, rel)
		}
	}
	if ok, err := a.ensureAutoConfig(root); err != nil {
		return fixed, err
	} else if ok {
		fixed = append(fixed, autoConfigRelPath)
	}
	if ok, err := a.ensureLessonsFile(root); err != nil {
		return fixed, err
	} else if ok {
		fixed = append(fixed, "graphify-out/memory/LESSONS.md")
	}
	if rules, err := a.ensureRuleFiles(root); err != nil {
		return fixed, err
	} else if len(rules) > 0 {
		fixed = append(fixed, rules...)
	}
	return fixed, nil
}

func (a *app) cmdDoctor(root string, args ...string) int {
	fix := false
	jsonOut := false
	strict := false
	for _, arg := range args {
		switch arg {
		case "--fix":
			fix = true
		case "--json":
			jsonOut = true
		case "--strict":
			strict = true
		case "--help", "-h":
			fmt.Fprintln(a.stdout, "usage: icm doctor [--fix] [--json] [--strict]")
			return 0
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			fmt.Fprintln(a.stderr, "usage: icm doctor [--fix] [--json] [--strict]")
			return 2
		}
	}

	var fixed []string
	var repairErrs []string
	var report healthReport
	if fix {
		// Run safe repairs under the repository mutation lock. Existing lessons,
		// user-edited stage files, and tracked files are never overwritten.
		code := a.withRepoMutationLock(root, func() int {
			created, err := a.ensureBaseline(root)
			if err != nil {
				repairErrs = append(repairErrs, err.Error())
				return 1
			}
			for _, rel := range created {
				fixed = append(fixed, "created "+rel)
			}
			report = a.buildHealthReport(root)
			needsGraph := false
			for _, issue := range report.Issues {
				if issue.AutoFix && strings.HasPrefix(issue.Code, "graph_") {
					needsGraph = true
					break
				}
			}
			if needsGraph {
				g, _, err := a.runGraphUpdate(root, ".", graphOptions{})
				if err != nil {
					repairErrs = append(repairErrs, "graph rebuild failed: "+err.Error())
					return 1
				}
				fixed = append(fixed, fmt.Sprintf("rebuilt graph: %d files, %d nodes, %d edges, %d communities", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges, g.Stats.Communities))
			}
			return 0
		})
		if code != 0 && len(repairErrs) == 0 {
			repairErrs = append(repairErrs, "repair failed")
		}
		report = a.buildHealthReport(root)
	} else {
		report = a.buildHealthReport(root)
	}
	checks, coreFailed := a.coreDoctorChecks(root)

	if jsonOut {
		payload := map[string]any{
			"status":   report.Status,
			"core_ok":  !coreFailed,
			"checks":   checks,
			"warnings": report.Warnings,
			"errors":   report.Errors,
			"issues":   report.Issues,
			"graph":    report.Graph,
			"memory":   report.Memory,
		}
		if len(fixed) > 0 {
			payload["fixed"] = fixed
		}
		data, _ := json.MarshalIndent(payload, "", "  ")
		fmt.Fprintln(a.stdout, string(data))
		if coreFailed || report.Errors > 0 || len(repairErrs) > 0 || (strict && report.Warnings > 0) {
			return 1
		}
		return 0
	}

	for _, c := range checks {
		if c.OK {
			fmt.Fprintln(a.stdout, "ok   -", c.Name)
		} else {
			fmt.Fprintln(a.stdout, "FAIL -", c.Name)
		}
	}
	if report.Graph.Exists {
		fmt.Fprintln(a.stdout, "info - graph engine: built-in Go (graph exists; run 'icm graph update' to refresh)")
	} else {
		fmt.Fprintln(a.stdout, "info - graph engine: built-in Go (run 'icm graph update' to build the graph)")
	}
	if report.Graph.Exists && report.Graph.Valid {
		fmt.Fprintf(a.stdout, "info - graph health: %d nodes, %d edges, %d ignored nodes, %d ignored edges\n", report.Graph.Nodes, report.Graph.Edges, report.Graph.IgnoredNodes, report.Graph.IgnoredEdges)
	}
	if report.Memory.Exists {
		fmt.Fprintf(a.stdout, "info - memory health: %d lessons, %d low-signal, %d template stages\n", report.Memory.Lessons, report.Memory.LowSignal, report.Memory.StageTemplates)
	}
	if len(fixed) > 0 {
		fmt.Fprintln(a.stdout, "fixed:")
		for _, f := range fixed {
			fmt.Fprintln(a.stdout, "  -", f)
		}
	}
	for _, e := range repairErrs {
		fmt.Fprintln(a.stderr, "error:", e)
	}
	for _, issue := range report.Issues {
		label := "warn -"
		if issue.Severity == "error" {
			label = "FAIL -"
		}
		line := label + " " + issue.Message
		if issue.Fix != "" {
			line += " (fix: " + issue.Fix + ")"
		}
		fmt.Fprintln(a.stdout, line)
	}
	if len(report.Issues) > 0 {
		fmt.Fprintf(a.stdout, "health: %d warning(s), %d error(s)\n", report.Warnings, report.Errors)
		if report.Errors == 0 && !strict {
			fmt.Fprintln(a.stdout, "       run 'icm doctor --fix' to repair safe items, or 'icm doctor --strict' for CI")
		}
	}
	if coreFailed || report.Errors > 0 || len(repairErrs) > 0 {
		fmt.Fprintln(a.stdout, "doctor: some checks failed")
		return 1
	}
	if strict && report.Warnings > 0 {
		fmt.Fprintln(a.stdout, "doctor: health warnings remain")
		return 1
	}
	if report.Warnings > 0 {
		fmt.Fprintln(a.stdout, "doctor: core checks passed")
		return 0
	}
	fmt.Fprintln(a.stdout, "doctor: all checks passed")
	return 0
}
