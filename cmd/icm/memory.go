package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	pinnedLessonMarker       = "[pinned]"
	lessonsLockRelPath       = "graphify-out/memory/LESSONS.lock"
	lessonPinnedScore        = 1000
	lessonImportantTermScore = 10
)

var (
	reLessonPinned       = regexp.MustCompile(`(?i)\[pinned\]`)
	reLessonPinnedPrefix = regexp.MustCompile(`(?i)^\[pinned\]\s*`)
	reLessonImportant    = regexp.MustCompile(`(?i)\b(?:must|never|always|required|security|privacy|secret|password|token|breaking|migration|rollback|backup|production|crash|race|deadlock|corruption|constraint|decision|trade-?off|because|instead|data loss|do not|don't|root cause)\b`)
)

// lessonDedupText normalizes lesson text for duplicate checks. The [pinned]
// marker is stored inside the lesson text, so it is ignored here: an automatic
// capture must not duplicate a lesson that was saved with --pin.
func lessonDedupText(text string) string {
	return strings.TrimSpace(reLessonPinnedPrefix.ReplaceAllString(strings.TrimSpace(text), ""))
}

func lessonsPath(root string) string {
	return filepath.Join(root, "graphify-out", "memory", "LESSONS.md")
}

// sanitizeLessonField trims outer space and replaces line breaks with spaces.
func sanitizeLessonField(s string) string {
	s = strings.TrimSpace(s)
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
}

func formatLessonEntry(ts time.Time, text, stage string) string {
	stageLabel := ""
	if stage != "" {
		stageLabel = " [" + stage + "]"
	}
	return fmt.Sprintf("- [%s]%s %s", ts.Format("2006-01-02 15:04:05"), stageLabel, text)
}

// parseLessonLine splits a lesson line into text and optional stage.
func parseLessonLine(line string) (text, stage string, ok bool) {
	if !strings.HasPrefix(line, "- [") {
		return "", "", false
	}
	idx := strings.Index(line, "] ")
	if idx < 0 {
		return "", "", false
	}
	rest := line[idx+2:]
	if strings.HasPrefix(rest, "[") {
		end := strings.Index(rest, "] ")
		if end < 0 {
			return "", "", false
		}
		// Extended memory tags such as [id:ab12cd] can appear before any stage
		// (for example a global record without a stage slot). They are not a
		// stage; leave them in the text for the tag parser.
		if !reMemTagKey.MatchString(rest[1:end]) {
			stage = rest[1:end]
			rest = rest[end+2:]
		}
	}
	return rest, stage, true
}

func pinLessonText(text string) string {
	if reLessonPinned.MatchString(text) {
		return text
	}
	return pinnedLessonMarker + " " + strings.TrimSpace(text)
}

// lessonImportance is a deterministic, local score. Explicit pinning always
// wins; otherwise each distinct important phrase adds a small amount. There is
// no hidden model or semantic ranking. Lessons older than decay_days
// get a reduced effective score, so they drop first during trimming.
func lessonImportance(line string, decayDays int) int {
	score := 0
	if reLessonPinned.MatchString(line) {
		score += lessonPinnedScore
	}
	seen := map[string]bool{}
	for _, match := range reLessonImportant.FindAllString(strings.ToLower(line), -1) {
		if seen[match] {
			continue
		}
		seen[match] = true
		score += lessonImportantTermScore
	}
	// Apply decay: each decay day reduces effective score by 1, minimum 0
	if score > 0 && decayDays > 0 {
		if score > decayDays {
			score -= decayDays
		} else {
			score = 0
		}
	}
	return score
}

// trimLessonContent keeps the first two header lines and up to maxLines-2
// lesson lines. When the cap is exceeded, higher-importance lessons stay.
// Equal scores keep newer lessons. Selected lessons keep their original order.
func trimLessonContent(content string, maxLines int, decayDays int) string {
	body := strings.TrimSuffix(content, "\n")
	if body == "" {
		return content
	}
	lines := strings.Split(body, "\n")
	if len(lines) <= maxLines {
		return content
	}
	type lessonLine struct {
		line  string
		score int
		order int
	}
	header := append([]string{}, lines[:2]...)
	entries := make([]lessonLine, 0, len(lines)-2)
	for i := 2; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "- ") {
			continue
		}
		entries = append(entries, lessonLine{
			line:  lines[i],
			score: lessonImportance(lines[i], decayDays),
			order: i,
		})
	}
	capacity := maxLines - 2
	if len(entries) > capacity {
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].score != entries[j].score {
				return entries[i].score > entries[j].score
			}
			return entries[i].order > entries[j].order
		})
		entries = entries[:capacity]
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
	out := make([]string, 0, len(header)+len(entries))
	out = append(out, header...)
	for _, entry := range entries {
		out = append(out, entry.line)
	}
	return strings.Join(out, "\n") + "\n"
}

// appendLessonMax appends a lesson to graphify-out/memory/LESSONS.md and
// caps the file. It serializes writers with a lock, keeps the header, avoids
// exact duplicates, and returns whether a new entry was written. It does not
// refresh the graph.
func (a *app) appendLessonMax(root, text, stage string, maxLines int, decayDays int) (string, bool, error) {
	return a.appendLesson(root, text, stage, maxLines, decayDays, false)
}

// appendAutoLessonMax is the automatic-capture variant. It compares lesson
// text only, under the lesson lock, so a concurrent manual write cannot slip in
// a duplicate between the caller's snapshot and the append.
func (a *app) appendAutoLessonMax(root, text, stage string, maxLines int, decayDays int) (string, bool, error) {
	return a.appendLesson(root, text, stage, maxLines, decayDays, true)
}

func (a *app) appendLesson(root, text, stage string, maxLines int, decayDays int, textDedup bool) (string, bool, error) {
	text = sanitizeLessonField(text)
	if text == "" {
		return "", false, fmt.Errorf("lesson text is required")
	}
	stage = sanitizeLessonField(stage)
	if maxLines <= 0 || maxLines > 100 {
		maxLines = 100
	}
	if maxLines < 3 {
		maxLines = 3
	}

	lock, err := a.acquireLessonLock(root)
	if err != nil {
		return "", false, err
	}
	defer a.releaseAutoLock(lock)

	p := lessonsPath(root)
	content := "# Lessons Learned\n\n"
	if data, err := a.fs.ReadFile(p); err == nil {
		content = string(data)
	} else if !os.IsNotExist(err) {
		return "", false, err
	}

	entry := formatLessonEntry(a.now(), text, stage)
	existing := strings.Split(content, "\n")
	duplicate := false
	for _, line := range existing {
		if line == entry {
			duplicate = true
			break
		}
		if textDedup {
			existingText, _, ok := parseLessonLine(line)
			if ok && (existingText == text || lessonDedupText(existingText) == lessonDedupText(text)) {
				duplicate = true
				break
			}
		}
	}
	if !duplicate {
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += entry + "\n"
	}
	content = trimLessonContent(content, maxLines, decayDays)

	if err := a.writeFileAtomic(p, []byte(content), 0o644); err != nil {
		return "", false, err
	}
	return p, !duplicate, nil
}

// saveLesson appends a lesson to graphify-out/memory/LESSONS.md.
// It keeps the header, avoids exact duplicates, honors memory.max_lines from
// icm/auto.json, and refreshes the graph best-effort.
// ensureLessonsFile creates the initial placeholder under the lesson lock so
// init cannot race with a save on a fresh repository.
func (a *app) ensureLessonsFile(root string) (bool, error) {
	lock, err := a.acquireLessonLock(root)
	if err != nil {
		return false, err
	}
	defer a.releaseAutoLock(lock)
	return a.writeIfMissing(lessonsPath(root), []byte("# Lessons Learned\n\nAuto-created by icm init. Agent saves lessons here automatically.\n"), 0o644)
}

func (a *app) saveLesson(root, text, stage string) (string, error) {
	return a.saveLessonWithDedup(root, text, stage, false)
}

// saveLessonUnique skips lessons whose text already exists. The guide uses it so
// repeated runs do not append the same placeholder lesson again.
func (a *app) saveLessonUnique(root, text, stage string) (string, error) {
	return a.saveLessonWithDedup(root, text, stage, true)
}

func (a *app) saveLessonWithDedup(root, text, stage string, textDedup bool) (string, error) {
	cfg, err := a.loadAutoConfig(root)
	if err != nil {
		return "", err
	}
	// Serialize the lesson append and best-effort graph refresh with graph
	// updates, rule/config writes, and other lesson writers. The inner lesson
	// lock keeps append and trimming atomic against direct writers.
	lock, err := a.acquireRepoMutationLock(root)
	if err != nil {
		return "", err
	}
	defer a.releaseAutoLock(lock)
	var p string
	if textDedup {
		p, _, err = a.appendAutoLessonMax(root, text, stage, cfg.Memory.MaxLines, cfg.Memory.DecayDays)
	} else {
		p, _, err = a.appendLessonMax(root, text, stage, cfg.Memory.MaxLines, cfg.Memory.DecayDays)
	}
	if err != nil {
		return "", err
	}
	a.refreshGraph(root)
	return p, nil
}

func (a *app) cmdRemember(root string, args []string) int {
	pin := false
	useExt := false
	kind, topic, source, scope := "", "", "", scopeProject
	pos := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--pin" {
			pin = true
			continue
		}
		if arg == "--global" {
			scope, useExt = scopeGlobal, true
			continue
		}
		handled := true
		if v, ni, ok, err := flagValue(args, i, "kind"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			kind, i, useExt = v, ni, true
		} else if v, ni, ok, err := flagValue(args, i, "topic"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			topic, i, useExt = v, ni, true
		} else if v, ni, ok, err := flagValue(args, i, "source"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			source, i, useExt = v, ni, true
		} else {
			handled = false
		}
		if !handled {
			pos = append(pos, arg)
		}
	}
	if len(pos) < 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(a.stderr, "error: lesson text is required")
		fmt.Fprintln(a.stderr, "usage: icm remember [--pin] [--global] [--kind K] [--topic T] [--source S] \"lesson text\" [stage]")
		return 2
	}
	text := pos[0]
	stage := ""
	if len(pos) > 1 {
		stage = pos[1]
	}
	if useExt {
		rec, _, err := a.saveMemory(root, saveMemoryOpts{Text: text, Stage: stage, Kind: kind, Topic: topic, Source: source, Scope: scope, Pin: pin})
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		p := scopeLessonsPath(a, rec.Scope, root)
		if rec.Scope == scopeProject {
			a.refreshGraph(root)
		}
		a.recordCommand(root, "remember")
		a.recordRememberMetric(root, "manual")
		fmt.Fprintf(a.stdout, "Auto-saved lesson to %s\n", p)
		return 0
	}
	if pin {
		text = pinLessonText(text)
	}
	p, err := a.saveLesson(root, text, stage)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	a.recordCommand(root, "remember")
	a.recordRememberMetric(root, "manual")
	fmt.Fprintf(a.stdout, "Auto-saved lesson to %s\n", p)
	return 0
}

func (a *app) cmdRecall(root string, args ...string) int {
	// Extended flags: --scope, --kind, --json. With none of them, the classic
	// recall path below runs unchanged.
	scope, kind, wantJSON, ext := "", "", false, false
	var classic []string
	for i := 0; i < len(args); i++ {
		if v, ni, ok, err := flagValue(args, i, "scope"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			scope, i, ext = v, ni, true
			continue
		}
		if v, ni, ok, err := flagValue(args, i, "kind"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			kind, i, ext = v, ni, true
			continue
		}
		if args[i] == "--json" {
			wantJSON, ext = true, true
			continue
		}
		classic = append(classic, args[i])
	}
	if ext {
		return a.cmdRecallExt(root, classic, scope, kind, wantJSON)
	}
	query, limit, budget, err := parseRecallArgs(args)
	if err != nil {
		if err.Error() == "help" {
			fmt.Fprintln(a.stdout, "usage: icm recall [\"query words\" | --query \"words\"] [--limit N] [--budget N]")
			return 0
		}
		fmt.Fprintln(a.stderr, "error:", err)
		fmt.Fprintln(a.stderr, "usage: icm recall [\"query words\" | --query \"words\"] [--limit N] [--budget N]")
		return 2
	}
	out, count, tokens := a.selectLessonsText(root, query, limit, budget)
	fmt.Fprint(a.stdout, out)
	a.recordCommand(root, "recall")
	a.recordRecallMetric(root, count, tokens, strings.TrimSpace(query) != "")
	return 0
}

func (a *app) cmdGuide(root string) int {
	if a.findInitializedRoot(root) == "" {
		fmt.Fprintln(a.stderr, "error: not initialized (run 'icm init' first)")
		return 1
	}
	fmt.Fprintln(a.stdout, "=== ICM GUIDE: Normal workflow with auto-memory and auto-cleanup ===")
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "[1] Reading ICM folders...")
	for _, f := range icmFolders {
		if _, err := a.fs.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err == nil {
			fmt.Fprintf(a.stdout, "  -> icm/%s/CONTEXT.md\n", f.name)
		}
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "[2] Auto-saving lesson for 01-problem stage...")
	if _, err := a.saveLessonUnique(root, "Read ICM 01-problem: defined goal and constraints", "01-problem"); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "[3] Auto-save lesson for 02-planning stage...")
	if _, err := a.saveLessonUnique(root, "Read ICM 02-planning: chose numbered folder approach", "02-planning"); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintln(a.stdout)
	cfg, err := a.loadAutoConfig(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if !cfg.Cleanup.Enabled {
		fmt.Fprintln(a.stdout, "[4] Cleanup disabled (cleanup.enabled=false)")
	} else if custom := customCleanupPatterns(resolveCleanupPatterns(cfg.Cleanup.Patterns)); len(custom) > 0 {
		fmt.Fprintf(a.stdout, "[4] Cleanup skipped: custom cleanup.patterns need review (%s); run 'icm clean --yes' after review\n", strings.Join(custom, ", "))
	} else {
		fmt.Fprintln(a.stdout, "[4] Auto-cleaning stale artifacts...")
		opts := a.cleanupOptionsFromConfig(root, cfg, false)
		removed, cleanupErrs, err := a.cleanRootWithOptions(root, opts)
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
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "=== ICM GUIDE COMPLETE ===")
	return 0
}
