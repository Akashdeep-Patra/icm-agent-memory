package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Extended Markdown memory store. Markdown files stay the only storage:
//
//	graphify-out/memory/LESSONS.md   project memory (same lines as before, optional tags)
//	graphify-out/memory/LINKS.md     links between records
//	graphify-out/memory/HISTORY.md   append-only change log
//	graphify-out/memory/ARCHIVE.md   archived records
//
// The global scope uses the same layout under $ICM_HOME (default ~/.icm).

const (
	scopeProject = "project"
	scopeGlobal  = "global"
	scopeAll     = "all"
	globalStage  = "global"
	globalMemDir = "memory"
)

var memKinds = map[string]bool{
	"lesson": true, "decision": true, "fact": true, "preference": true,
	"failed": true, "question": true, "handoff": true,
}

var memLinkKinds = map[string]bool{
	"related": true, "supersedes": true, "derived_from": true,
	"conflicts_with": true, "depends_on": true, "supports": true,
}

var reMemTag = regexp.MustCompile(`^\[(id|kind|topic|source):([^\]]*)\]\s*`)
var reMemID = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,64}$`)
var reMemTagKey = regexp.MustCompile(`^(id|kind|topic|source):`)
var reVersionNum = regexp.MustCompile(`\bv?(\d+\.\d+(?:\.\d+)?)\b`)
var reNegation = regexp.MustCompile(`(?i)\b(do not|don't|dont|never|avoid|stop using|must not)\b`)
var reSetting = regexp.MustCompile(`(?i)\b([a-z][a-z0-9_-]{2,})\s*(?:=|:|is|should be|set to)\s*([a-z0-9][a-z0-9._-]*)`)

// memRecord is one parsed memory line.
type memRecord struct {
	ID       string    `json:"id"`
	Text     string    `json:"text"`
	Stage    string    `json:"stage,omitempty"`
	Kind     string    `json:"kind"`
	Topic    string    `json:"topic,omitempty"`
	Source   string    `json:"source,omitempty"`
	Pinned   bool      `json:"pinned"`
	Scope    string    `json:"scope"`
	Archived bool      `json:"archived,omitempty"`
	TS       time.Time `json:"-"`
	HasTS    bool      `json:"-"`
	Time     string    `json:"time,omitempty"`
	Line     string    `json:"-"`
	Order    int       `json:"-"`
}

// memLink is one row in LINKS.md.
type memLink struct {
	From      string `json:"from"`
	Kind      string `json:"kind"`
	To        string `json:"to"`
	Note      string `json:"note,omitempty"`
	Added     string `json:"added,omitempty"`
	FileScope string `json:"-"`
}

// historyEntry is one appended line in HISTORY.md.
type historyEntry struct {
	Time   string `json:"time"`
	Action string `json:"action"`
	ID     string `json:"id"`
	Scope  string `json:"scope"`
	Old    string `json:"old,omitempty"`
	New    string `json:"new,omitempty"`
	Note   string `json:"note,omitempty"`
}

type saveMemoryOpts struct {
	Text   string
	Stage  string
	Kind   string
	Topic  string
	Source string
	Scope  string
	Pin    bool
	Links  []linkSpec
}

type linkSpec struct {
	Kind string `json:"kind"`
	To   string `json:"to"`
	Note string `json:"note,omitempty"`
}

func normalizeScope(scope string) string {
	s := strings.ToLower(strings.TrimSpace(scope))
	switch s {
	case "", scopeProject, "repo", "local":
		return scopeProject
	case scopeGlobal, "user":
		return scopeGlobal
	case scopeAll:
		return scopeAll
	}
	return ""
}

func (a *app) globalMemoryRoot() string {
	if v := strings.TrimSpace(a.getenv("ICM_HOME")); v != "" {
		return filepath.Clean(v)
	}
	home, err := a.homeDir()
	if err != nil || home == "" {
		home = "."
	}
	return filepath.Join(home, ".icm")
}

// memoryBase returns the folder that holds the Markdown memory files.
func (a *app) memoryBase(scope, projectRoot string) string {
	if scope == scopeGlobal {
		return filepath.Join(a.globalMemoryRoot(), globalMemDir)
	}
	return filepath.Join(projectRoot, "graphify-out", "memory")
}

func (a *app) memoryLockRoot(scope, projectRoot string) string {
	if scope == scopeGlobal {
		return a.globalMemoryRoot()
	}
	return projectRoot
}

func (a *app) memoryLockRel(scope string) string {
	if scope == scopeGlobal {
		return globalMemDir + "/LESSONS.lock"
	}
	return lessonsLockRelPath
}

// withMemoryLock takes the same lock the classic lesson writer uses for the
// selected scope and runs fn while holding it.
func (a *app) withMemoryLock(scope, projectRoot string, fn func() error) error {
	var lastErr error
	lockRoot := a.memoryLockRoot(scope, projectRoot)
	rel := a.memoryLockRel(scope)
	for attempt := 0; attempt < lessonLockRetryAttempts; attempt++ {
		lock, err := a.acquireLock(lockRoot, rel, autoLockMaxAge)
		if err == nil {
			defer a.releaseAutoLock(lock)
			return fn()
		}
		lastErr = err
		if attempt+1 < lessonLockRetryAttempts {
			time.Sleep(lessonLockRetryWait)
		}
	}
	return lastErr
}

func scopeLessonsPath(a *app, scope, root string) string {
	return filepath.Join(a.memoryBase(scope, root), "LESSONS.md")
}
func scopeLinksPath(a *app, scope, root string) string {
	return filepath.Join(a.memoryBase(scope, root), "LINKS.md")
}
func scopeHistoryPath(a *app, scope, root string) string {
	return filepath.Join(a.memoryBase(scope, root), "HISTORY.md")
}
func scopeArchivePath(a *app, scope, root string) string {
	return filepath.Join(a.memoryBase(scope, root), "ARCHIVE.md")
}

func memHash(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func deriveMemID(line string) string {
	return memHash(strings.TrimPrefix(line, "- "))[:6]
}

// parseMemLine parses a lesson line, old or tagged, and returns the record and
// the plain lesson text used by the classic recall path.
func parseMemLine(line, scope string, order int, archived bool) (memRecord, bool) {
	text, stage, ok := parseLessonLine(line)
	if !ok {
		return memRecord{}, false
	}
	rec := memRecord{Stage: stage, Kind: "lesson", Scope: scope, Archived: archived, Order: order, Line: line}
	rec.Pinned = reLessonPinned.MatchString(text)
	for {
		m := reMemTag.FindStringSubmatch(text)
		if m == nil {
			break
		}
		switch m[1] {
		case "id":
			rec.ID = strings.TrimSpace(m[2])
		case "kind":
			if memKinds[strings.ToLower(strings.TrimSpace(m[2]))] {
				rec.Kind = strings.ToLower(strings.TrimSpace(m[2]))
			}
		case "topic":
			rec.Topic = strings.TrimSpace(m[2])
		case "source":
			rec.Source = strings.TrimSpace(m[2])
		}
		text = text[len(m[0]):]
	}
	rec.Text = strings.TrimSpace(text)
	if rec.Stage == globalStage && scope == scopeGlobal {
		rec.Stage = ""
	}
	if len(line) >= 23 && strings.HasPrefix(line, "- [") {
		if ts, err := time.ParseInLocation("2006-01-02 15:04:05", line[3:22], time.Local); err == nil {
			rec.TS = ts
			rec.HasTS = true
			rec.Time = line[3:22]
		}
	}
	if rec.ID == "" {
		rec.ID = deriveMemID(line)
	}
	return rec, true
}

func parseMemContent(content, scope string, archived bool) []memRecord {
	var out []memRecord
	for i, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "- [") {
			continue
		}
		if rec, ok := parseMemLine(line, scope, i, archived); ok {
			out = append(out, rec)
		}
	}
	return out
}

// formatMemLine builds the Markdown line for a record. When the record has no
// new tags (kind lesson, no topic or source) and no explicit id, the output
// matches the original format exactly.
func formatMemLine(ts time.Time, rec memRecord, includeID bool) string {
	stage := sanitizeLessonField(rec.Stage)
	if rec.Scope == scopeGlobal {
		stage = globalStage
	}
	stageLabel := ""
	if stage != "" {
		stageLabel = " [" + stage + "]"
	}
	var tags strings.Builder
	if includeID && rec.ID != "" {
		tags.WriteString(" [id:" + rec.ID + "]")
	}
	if rec.Kind != "" && rec.Kind != "lesson" {
		tags.WriteString(" [kind:" + rec.Kind + "]")
	}
	if rec.Topic != "" {
		tags.WriteString(" [topic:" + sanitizeLessonField(rec.Topic) + "]")
	}
	if rec.Source != "" {
		tags.WriteString(" [source:" + sanitizeLessonField(rec.Source) + "]")
	}
	return fmt.Sprintf("- [%s]%s%s %s", ts.Format("2006-01-02 15:04:05"), stageLabel, tags.String(), sanitizeLessonField(rec.Text))
}

func (a *app) readScopeLessons(scope, root string, archived bool) []memRecord {
	p := scopeLessonsPath(a, scope, root)
	if archived {
		p = scopeArchivePath(a, scope, root)
	}
	data, err := a.fs.ReadFile(p)
	if err != nil {
		return nil
	}
	return parseMemContent(string(data), scope, archived)
}

// listMemory returns records for the selected scope, with optional filters.
func (a *app) listMemory(root, scope, query, kind, topic, status string) []memRecord {
	scope = normalizeScope(scope)
	if scope == "" {
		scope = scopeProject
	}
	scopes := []string{scopeProject, scopeGlobal}
	if scope != scopeAll {
		scopes = []string{scope}
	}
	var out []memRecord
	filterKind := strings.ToLower(strings.TrimSpace(kind))
	filterTopic := strings.ToLower(strings.TrimSpace(topic))
	filterStatus := strings.ToLower(strings.TrimSpace(status))
	for _, sc := range scopes {
		if filterStatus != "archived" {
			for _, r := range a.readScopeLessons(sc, root, false) {
				out = append(out, r)
			}
		}
		if filterStatus == "archived" || filterStatus == "all" || filterStatus == "" {
			if filterStatus != "" {
				for _, r := range a.readScopeLessons(sc, root, true) {
					out = append(out, r)
				}
			}
		}
	}
	var filtered []memRecord
	for _, r := range out {
		if filterKind != "" && r.Kind != filterKind {
			continue
		}
		if filterTopic != "" && strings.ToLower(r.Topic) != filterTopic {
			continue
		}
		if filterStatus == "pinned" && !r.Pinned {
			continue
		}
		filtered = append(filtered, r)
	}
	q := strings.TrimSpace(query)
	if q == "" {
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].HasTS != filtered[j].HasTS {
				return filtered[i].HasTS
			}
			if !filtered[i].TS.Equal(filtered[j].TS) {
				return filtered[i].TS.After(filtered[j].TS)
			}
			// project records first on equal time
			if filtered[i].Scope != filtered[j].Scope {
				return filtered[i].Scope == scopeProject
			}
			return filtered[i].Order < filtered[j].Order
		})
		return filtered
	}
	return rankMemRecords(filtered, q)
}

// rankMemRecords is the local deterministic ranking for the memory search.
// Pinned records get a small boost, failed approaches get a boost when the
// query matches their subject, and exact phrase hits win.
func rankMemRecords(records []memRecord, query string) []memRecord {
	tokens := lessonQueryTokens(query)
	if len(tokens) == 0 {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	type scored struct {
		rec   memRecord
		score float64
	}
	var hits []scored
	for _, r := range records {
		hay := strings.ToLower(r.Text + " " + r.Topic + " " + r.Kind)
		overlap := 0
		for _, t := range tokens {
			if strings.Contains(hay, t) {
				overlap++
			}
		}
		if overlap == 0 {
			continue
		}
		score := float64(overlap) * 10
		if strings.Contains(hay, q) {
			score += 8
		}
		if r.Pinned {
			score += 1.5
		}
		if r.Kind == "failed" {
			score += 4
		}
		hits = append(hits, scored{r, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if !hits[i].rec.TS.Equal(hits[j].rec.TS) {
			return hits[i].rec.TS.After(hits[j].rec.TS)
		}
		return hits[i].rec.ID < hits[j].rec.ID
	})
	out := make([]memRecord, len(hits))
	for i, h := range hits {
		out[i] = h.rec
	}
	return out
}

// findMemory locates a record by id in lessons or archive of either scope.
func (a *app) findMemory(root, id string) (memRecord, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return memRecord{}, fmt.Errorf("id is required")
	}
	for _, sc := range []string{scopeProject, scopeGlobal} {
		for _, arch := range []bool{false, true} {
			for _, r := range a.readScopeLessons(sc, root, arch) {
				if r.ID == id {
					return r, nil
				}
			}
		}
	}
	return memRecord{}, fmt.Errorf("memory not found: %s", id)
}

func (a *app) scopeOfRecord(root, id string) (string, error) {
	for _, sc := range []string{scopeProject, scopeGlobal} {
		for _, arch := range []bool{false, true} {
			for _, r := range a.readScopeLessons(sc, root, arch) {
				if r.ID == id {
					return sc, nil
				}
			}
		}
	}
	return "", fmt.Errorf("memory not found: %s", id)
}

func sanitizeHistField(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
	return strings.TrimSpace(s)
}

func formatHistoryEntry(e historyEntry) string {
	line := fmt.Sprintf("- [%s] %s id=%s scope=%s", e.Time, e.Action, e.ID, e.Scope)
	if e.Old != "" {
		line += " | old: " + sanitizeHistField(e.Old)
	}
	if e.New != "" {
		line += " | new: " + sanitizeHistField(e.New)
	}
	if e.Note != "" {
		line += " | note: " + sanitizeHistField(e.Note)
	}
	return line + "\n"
}

func parseHistory(content string) []historyEntry {
	var out []historyEntry
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "- [") {
			continue
		}
		idx := strings.Index(line, "] ")
		if idx < 0 || len(line) < 4 {
			continue
		}
		e := historyEntry{Time: line[3:idx]}
		fields := strings.Split(line[idx+2:], " | ")
		head := strings.Split(fields[0], " ")
		if len(head) >= 2 {
			e.Action = head[0]
			for _, f := range head[1:] {
				if strings.HasPrefix(f, "id=") {
					e.ID = strings.TrimPrefix(f, "id=")
				} else if strings.HasPrefix(f, "scope=") {
					e.Scope = strings.TrimPrefix(f, "scope=")
				}
			}
		}
		for _, f := range fields[1:] {
			switch {
			case strings.HasPrefix(f, "old: "):
				e.Old = strings.TrimPrefix(f, "old: ")
			case strings.HasPrefix(f, "new: "):
				e.New = strings.TrimPrefix(f, "new: ")
			case strings.HasPrefix(f, "note: "):
				e.Note = strings.TrimPrefix(f, "note: ")
			}
		}
		out = append(out, e)
	}
	return out
}

// appendHistoryLocked appends one entry to the scope's HISTORY.md. Callers must
// hold the scope lock.
func (a *app) appendHistoryLocked(scope, root string, e historyEntry) error {
	p := scopeHistoryPath(a, scope, root)
	var content string
	if data, err := a.fs.ReadFile(p); err == nil {
		content = string(data)
	} else if !os.IsNotExist(err) {
		return err
	}
	if content == "" {
		content = "# Memory history\n\n"
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += formatHistoryEntry(e)
	return a.writeFileAtomic(p, []byte(content), 0o644)
}

func (a *app) writeScopeLessonsLocked(scope, root, content string) error {
	p := scopeLessonsPath(a, scope, root)
	if content == "" {
		content = "# Lessons Learned\n\n"
	}
	return a.writeFileAtomic(p, []byte(content), 0o644)
}

func (a *app) appendArchiveLocked(scope, root string, rec memRecord) error {
	p := scopeArchivePath(a, scope, root)
	var content string
	if data, err := a.fs.ReadFile(p); err == nil {
		content = string(data)
	} else if !os.IsNotExist(err) {
		return err
	}
	if content == "" {
		content = "# Archived memory\n\n"
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	ts := rec.TS
	if !rec.HasTS {
		ts = a.now()
	}
	content += formatMemLine(ts, rec, true) + "\n"
	return a.writeFileAtomic(p, []byte(content), 0o644)
}

// saveMemory saves a record in the selected scope and appends history.
func (a *app) saveMemory(root string, o saveMemoryOpts) (memRecord, bool, error) {
	text := sanitizeLessonField(o.Text)
	if text == "" {
		return memRecord{}, false, fmt.Errorf("lesson text is required")
	}
	scope := normalizeScope(o.Scope)
	if scope == "" || scope == scopeAll {
		return memRecord{}, false, fmt.Errorf("scope must be project or global")
	}
	kind := strings.ToLower(strings.TrimSpace(o.Kind))
	if kind == "" {
		kind = "lesson"
	}
	if !memKinds[kind] {
		return memRecord{}, false, fmt.Errorf("unknown kind %q (use lesson, decision, fact, preference, failed, question, handoff)", o.Kind)
	}
	for _, l := range o.Links {
		if !memLinkKinds[l.Kind] {
			return memRecord{}, false, fmt.Errorf("unknown link kind %q", l.Kind)
		}
		if strings.TrimSpace(l.To) == "" {
			return memRecord{}, false, fmt.Errorf("link target is required")
		}
	}
	stage := sanitizeLessonField(o.Stage)
	if scope == scopeGlobal {
		stage = ""
	}
	if o.Pin && !reLessonPinned.MatchString(text) {
		text = pinLessonText(text)
	}
	rec := memRecord{Text: text, Stage: stage, Kind: kind, Topic: sanitizeLessonField(o.Topic), Source: sanitizeLessonField(o.Source), Scope: scope, Pinned: o.Pin}
	now := a.now()
	rec.TS, rec.HasTS, rec.Time = now, true, now.Format("2006-01-02 15:04:05")

	var saved memRecord
	created := false
	err := a.withMemoryLock(scope, root, func() error {
		// Build an id that is unique across both scopes.
		for attempt := 0; attempt < 5; attempt++ {
			rec.ID = memHash(fmt.Sprintf("%s|%s|%s|%d", now.Format(time.RFC3339Nano), stage, text, attempt))[:6]
			exists := false
			for _, sc := range []string{scopeProject, scopeGlobal} {
				for _, arch := range []bool{false, true} {
					for _, r := range a.readScopeLessons(sc, root, arch) {
						if r.ID == rec.ID {
							exists = true
						}
					}
				}
			}
			if !exists {
				break
			}
		}
		line := formatMemLine(now, rec, true)
		p := scopeLessonsPath(a, scope, root)
		var content string
		if data, err := a.fs.ReadFile(p); err == nil {
			content = string(data)
		} else if !os.IsNotExist(err) {
			return err
		}
		if content == "" {
			content = "# Lessons Learned\n\n"
		}
		// Duplicate check: same text, stage, kind, topic and scope.
		for _, existing := range parseMemContent(content, scope, false) {
			if existing.Text == text && existing.Stage == stage && existing.Kind == kind && existing.Topic == rec.Topic {
				saved = existing
				return nil
			}
		}
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += line + "\n"
		maxLines, decayDays := 100, 0
		if scope == scopeProject {
			if cfg, err := a.loadAutoConfig(root); err == nil {
				maxLines, decayDays = cfg.Memory.MaxLines, cfg.Memory.DecayDays
			}
		}
		content = trimLessonContent(content, maxLines, decayDays)
		if err := a.writeFileAtomic(p, []byte(content), 0o644); err != nil {
			return err
		}
		if err := a.appendHistoryLocked(scope, root, historyEntry{Time: rec.Time, Action: "add", ID: rec.ID, Scope: scope, New: text, Note: kind}); err != nil {
			return err
		}
		for _, l := range o.Links {
			if err := a.addLinkLocked(scope, root, memLink{From: rec.ID, Kind: l.Kind, To: l.To, Note: l.Note, Added: rec.Time}); err != nil {
				return err
			}
		}
		saved = rec
		created = true
		return nil
	})
	return saved, created, err
}

// readLinks returns links from both scope files.
func (a *app) readLinks(root string) ([]memLink, error) {
	var out []memLink
	for _, sc := range []string{scopeProject, scopeGlobal} {
		data, err := a.fs.ReadFile(scopeLinksPath(a, sc, root))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
				continue
			}
			cells := strings.Split(strings.Trim(line, "|"), "|")
			if len(cells) != 5 {
				continue
			}
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			if cells[0] == "From" || strings.HasPrefix(cells[0], "---") {
				continue
			}
			out = append(out, memLink{From: cells[0], Kind: cells[1], To: cells[2], Note: cells[3], Added: cells[4], FileScope: sc})
		}
	}
	return out, nil
}

func (a *app) writeLinksFileLocked(scope, root string, links []memLink) error {
	var b strings.Builder
	b.WriteString("# Memory links\n\n| From | Kind | To | Note | Added |\n|---|---|---|---|---|\n")
	for _, l := range links {
		if l.FileScope != "" && l.FileScope != scope {
			continue
		}
		note := strings.ReplaceAll(sanitizeHistField(l.Note), "|", "/")
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s |\n", l.From, l.Kind, l.To, note, l.Added))
	}
	return a.writeFileAtomic(scopeLinksPath(a, scope, root), []byte(b.String()), 0o644)
}

// addLinkLocked adds a link unless an identical From/Kind/To row exists.
func (a *app) addLinkLocked(scope, root string, l memLink) error {
	links, err := a.readLinks(root)
	if err != nil {
		return err
	}
	for _, e := range links {
		if e.From == l.From && e.Kind == l.Kind && e.To == l.To {
			return nil
		}
	}
	l.FileScope = scope
	links = append(links, l)
	return a.writeLinksFileLocked(scope, root, links)
}

// mutateMemory applies fn to a copy of the scope's lesson lines under lock and
// writes the result. fn returns the new lesson content and the history entry.
func (a *app) mutateMemory(id, root string, fn func(scope string, recs []memRecord, content string) (newContent string, hist historyEntry, archive *memRecord, err error)) error {
	scope, err := a.scopeOfRecord(root, id)
	if err != nil {
		return err
	}
	return a.withMemoryLock(scope, root, func() error {
		p := scopeLessonsPath(a, scope, root)
		data, err := a.fs.ReadFile(p)
		content := string(data)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		recs := parseMemContent(content, scope, false)
		newContent, hist, arch, err := fn(scope, recs, content)
		if err != nil {
			return err
		}
		if arch != nil {
			if err := a.appendArchiveLocked(scope, root, *arch); err != nil {
				return err
			}
		}
		if err := a.writeScopeLessonsLocked(scope, root, newContent); err != nil {
			return err
		}
		if hist.ID != "" {
			if hist.Time == "" {
				hist.Time = a.now().Format("2006-01-02 15:04:05")
			}
			if hist.Scope == "" {
				hist.Scope = scope
			}
			return a.appendHistoryLocked(scope, root, hist)
		}
		return nil
	})
}

// replaceRecordLine replaces the line for id in content and returns the new
// content and line. If the id is missing it returns an error.
func replaceRecordLine(content, id string, build func(rec memRecord) string) (string, memRecord, error) {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "- [") {
			continue
		}
		rec, ok := parseMemLine(line, scopeProject, i, false)
		if !ok || rec.ID != id {
			continue
		}
		lines[i] = build(rec)
		return strings.Join(lines, "\n"), rec, nil
	}
	return content, memRecord{}, fmt.Errorf("memory not found: %s", id)
}

func (a *app) editMemory(root, id, newText string) (memRecord, error) {
	newText = sanitizeLessonField(newText)
	if newText == "" {
		return memRecord{}, fmt.Errorf("text is required")
	}
	var updated memRecord
	err := a.mutateMemory(id, root, func(scope string, recs []memRecord, content string) (string, historyEntry, *memRecord, error) {
		var old memRecord
		found := false
		for _, r := range recs {
			if r.ID == id {
				old, found = r, true
			}
		}
		if !found {
			return "", historyEntry{}, nil, fmt.Errorf("memory not found: %s", id)
		}
		now := a.now()
		old.Text = newText
		old.Pinned = reLessonPinned.MatchString(newText)
		newLine := formatMemLine(now, old, true)
		out, _, err := replaceRecordLine(content, id, func(memRecord) string { return newLine })
		if err != nil {
			return "", historyEntry{}, nil, err
		}
		updated = old
		updated.TS, updated.HasTS, updated.Line = now, true, newLine
		updated.Time = now.Format("2006-01-02 15:04:05")
		before := ""
		for _, r := range recs {
			if r.ID == id {
				before = r.Text
			}
		}
		return out, historyEntry{Action: "edit", ID: id, Scope: scope, Old: before, New: newText}, nil, nil
	})
	return updated, err
}

func (a *app) pinMemory(root, id string, pin bool) (memRecord, error) {
	var updated memRecord
	err := a.mutateMemory(id, root, func(scope string, recs []memRecord, content string) (string, historyEntry, *memRecord, error) {
		for _, r := range recs {
			if r.ID != id {
				continue
			}
			updated = r
			if r.Pinned == pin {
				return content, historyEntry{}, nil, nil
			}
			rec := r
			if pin {
				rec.Text = pinLessonText(rec.Text)
			} else {
				rec.Text = strings.TrimSpace(reLessonPinnedPrefix.ReplaceAllString(strings.TrimPrefix(rec.Text, pinnedLessonMarker), ""))
			}
			updated.Text, updated.Pinned = rec.Text, pin
			newLine := formatMemLine(rec.TS, rec, true)
			out, _, err := replaceRecordLine(content, id, func(memRecord) string { return newLine })
			if err != nil {
				return "", historyEntry{}, nil, err
			}
			action := "unpin"
			if pin {
				action = "pin"
			}
			return out, historyEntry{Action: action, ID: id, Scope: scope}, nil, nil
		}
		return content, historyEntry{}, nil, fmt.Errorf("memory not found: %s", id)
	})
	return updated, err
}

func (a *app) archiveMemory(root, id string) error {
	return a.mutateMemory(id, root, func(scope string, recs []memRecord, content string) (string, historyEntry, *memRecord, error) {
		var target *memRecord
		lines := strings.Split(content, "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasPrefix(line, "- [") {
				if rec, ok := parseMemLine(line, scope, 0, false); ok && rec.ID == id {
					r := rec
					target = &r
					continue
				}
			}
			kept = append(kept, line)
		}
		if target == nil {
			return "", historyEntry{}, nil, fmt.Errorf("memory not found: %s", id)
		}
		out := strings.Join(kept, "\n")
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		return out, historyEntry{Action: "archive", ID: id, Scope: scope, Old: target.Text}, target, nil
	})
}

func (a *app) restoreMemory(root, id string) error {
	scope, err := a.scopeOfRecord(root, id)
	if err != nil {
		return err
	}
	return a.withMemoryLock(scope, root, func() error {
		ap := scopeArchivePath(a, scope, root)
		data, err := a.fs.ReadFile(ap)
		if err != nil {
			return fmt.Errorf("memory not found in archive: %s", id)
		}
		var target *memRecord
		var kept []string
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "- [") {
				if rec, ok := parseMemLine(line, scope, 0, true); ok && rec.ID == id {
					r := rec
					target = &r
					continue
				}
			}
			kept = append(kept, line)
		}
		if target == nil {
			return fmt.Errorf("memory not found in archive: %s", id)
		}
		if err := a.writeFileAtomic(ap, []byte(strings.TrimRight(strings.Join(kept, "\n"), "\n")+"\n"), 0o644); err != nil {
			return err
		}
		lp := scopeLessonsPath(a, scope, root)
		var content string
		if d, err := a.fs.ReadFile(lp); err == nil {
			content = string(d)
		} else if !os.IsNotExist(err) {
			return err
		}
		if content == "" {
			content = "# Lessons Learned\n\n"
		}
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += target.Line + "\n"
		if err := a.writeFileAtomic(lp, []byte(content), 0o644); err != nil {
			return err
		}
		return a.appendHistoryLocked(scope, root, historyEntry{Time: a.now().Format("2006-01-02 15:04:05"), Action: "restore", ID: id, Scope: scope, New: target.Text})
	})
}

// memoryHistory returns history entries for one id (all ids when empty).
func (a *app) memoryHistory(root, id string) []historyEntry {
	out := []historyEntry{}
	for _, sc := range []string{scopeProject, scopeGlobal} {
		data, err := a.fs.ReadFile(scopeHistoryPath(a, sc, root))
		if err != nil {
			continue
		}
		for _, e := range parseHistory(string(data)) {
			if id == "" || e.ID == id {
				out = append(out, e)
			}
		}
	}
	return out
}

// restoreVersion sets the current text of a record to the text of the n-th
// (1-based) recorded version of that record (add counts as version 1).
func (a *app) restoreVersion(root, id string, version int) (memRecord, error) {
	if version < 1 {
		return memRecord{}, fmt.Errorf("version must be 1 or higher")
	}
	var text string
	count := 0
	for _, e := range a.memoryHistory(root, id) {
		if e.Action == "add" && e.New != "" {
			count++
		}
		if e.Action == "edit" && e.New != "" {
			count++
		}
		if count == version && e.New != "" {
			text = e.New
			break
		}
	}
	if text == "" {
		return memRecord{}, fmt.Errorf("version %d not found for %s", version, id)
	}
	return a.editMemory(root, id, text)
}

func (a *app) linkMemory(root, from, kind, to, note string) error {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if !memLinkKinds[kind] {
		return fmt.Errorf("unknown link kind %q", kind)
	}
	if from == to {
		return fmt.Errorf("a memory cannot link to itself")
	}
	fromScope, err := a.scopeOfRecord(root, from)
	if err != nil {
		return err
	}
	if _, err := a.findMemory(root, to); err != nil {
		return fmt.Errorf("target memory not found: %s", to)
	}
	return a.withMemoryLock(fromScope, root, func() error {
		l := memLink{From: from, Kind: kind, To: to, Note: sanitizeHistField(note), Added: a.now().Format("2006-01-02 15:04:05")}
		if err := a.addLinkLocked(fromScope, root, l); err != nil {
			return err
		}
		return a.appendHistoryLocked(fromScope, root, historyEntry{Time: l.Added, Action: "link", ID: from, Scope: fromScope, Note: kind + " " + to})
	})
}

func (a *app) unlinkMemory(root, from, kind, to string) error {
	links, err := a.readLinks(root)
	if err != nil {
		return err
	}
	found := false
	var kept []memLink
	var fileScope string
	for _, l := range links {
		if l.From == from && l.Kind == kind && l.To == to {
			found = true
			fileScope = l.FileScope
			continue
		}
		kept = append(kept, l)
	}
	if !found {
		return fmt.Errorf("link not found: %s %s %s", from, kind, to)
	}
	return a.withMemoryLock(fileScope, root, func() error {
		if err := a.writeLinksFileLocked(fileScope, root, kept); err != nil {
			return err
		}
		return a.appendHistoryLocked(fileScope, root, historyEntry{Time: a.now().Format("2006-01-02 15:04:05"), Action: "unlink", ID: from, Scope: fileScope, Note: kind + " " + to})
	})
}

func linksFor(links []memLink, id string) []memLink {
	out := []memLink{}
	for _, l := range links {
		if l.From == id || l.To == id {
			out = append(out, l)
		}
	}
	return out
}

// conflictFinding is one reported check result.
type conflictFinding struct {
	Type     string `json:"type"` // conflict, duplicate, failed_warning
	A        string `json:"a"`
	B        string `json:"b"`
	Reason   string `json:"reason"`
	Linked   bool   `json:"linked"`
	Resolved bool   `json:"resolved"`
}

var checkStopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "use": true, "using": true,
	"always": true, "never": true, "should": true, "must": true, "that": true,
	"this": true, "from": true, "into": true, "when": true, "then": true, "than": true,
	"not": true, "but": true, "are": true, "was": true, "were": true, "will": true,
	"have": true, "has": true, "before": true, "after": true, "every": true, "all": true,
	"instead": true, "because": true, "only": true, "can": true, "may": true,
	"keep": true, "run": true, "set": true, "get": true, "make": true, "true": true,
}

func memKeywords(text string) map[string]bool {
	out := map[string]bool{}
	for _, tok := range graphTokenize(strings.ToLower(text)) {
		if len(tok) < 3 || checkStopWords[tok] {
			continue
		}
		if _, err := strconv.Atoi(tok); err == nil {
			continue
		}
		if reVersionNum.MatchString(tok) && strings.ContainsAny(tok, "0123456789") && strings.Count(tok, ".") >= 1 {
			continue
		}
		out[tok] = true
	}
	return out
}

func sharedMemKeywords(a, b memRecord) []string {
	ka, kb := memKeywords(a.Text+" "+a.Topic), memKeywords(b.Text+" "+b.Topic)
	var shared []string
	for k := range ka {
		if kb[k] {
			shared = append(shared, k)
		}
	}
	sort.Strings(shared)
	return shared
}

func memHasSubject(a, b memRecord) bool {
	if a.Topic != "" && strings.EqualFold(a.Topic, b.Topic) {
		return true
	}
	return len(sharedMemKeywords(a, b)) >= 2
}

func settingsOf(text string) map[string]string {
	out := map[string]string{}
	for _, m := range reSetting.FindAllStringSubmatch(text, -1) {
		key := strings.ToLower(m[1])
		if checkStopWords[key] || len(key) < 3 {
			continue
		}
		out[key] = strings.ToLower(m[2])
	}
	return out
}

// pairConflictReason returns a non-empty reason when two active records
// disagree by a simple local rule. No model is involved.
func pairConflictReason(a, b memRecord) string {
	if !memHasSubject(a, b) {
		return ""
	}
	na, nb := reNegation.MatchString(a.Text), reNegation.MatchString(b.Text)
	if na != nb {
		return "opposite advice on the same subject"
	}
	va := reVersionNum.FindAllStringSubmatch(a.Text, -1)
	vb := reVersionNum.FindAllStringSubmatch(b.Text, -1)
	if len(va) == 1 && len(vb) == 1 && va[0][1] != vb[0][1] {
		return fmt.Sprintf("different versions: %s vs %s", va[0][1], vb[0][1])
	}
	sa, sb := settingsOf(a.Text), settingsOf(b.Text)
	for k, va2 := range sa {
		if vb2, ok := sb[k]; ok && va2 != vb2 {
			return fmt.Sprintf("different values for %s: %s vs %s", k, va2, vb2)
		}
	}
	return ""
}

// checkConflicts compares active project and global records. When persist is
// true (CLI and MCP check), new conflicts_with links are added to LINKS.md.
// Nothing is archived or edited.
func (a *app) checkConflicts(root string, persist bool) ([]conflictFinding, error) {
	var records []memRecord
	records = append(records, a.readScopeLessons(scopeProject, root, false)...)
	records = append(records, a.readScopeLessons(scopeGlobal, root, false)...)
	links, err := a.readLinks(root)
	if err != nil {
		return nil, err
	}
	var findings []conflictFinding
	var toAdd []memLink
	seenPairs := map[string]bool{}
	limit := 400
	for i := 0; i < len(records) && len(findings) < limit; i++ {
		for j := i + 1; j < len(records) && len(findings) < limit; j++ {
			ri, rj := records[i], records[j]
			if isLowSignalLesson(ri.Text) || isLowSignalLesson(rj.Text) {
				continue
			}
			if ri.ID == rj.ID {
				continue
			}
			pairKey := ri.ID + "|" + rj.ID
			if ri.ID > rj.ID {
				pairKey = rj.ID + "|" + ri.ID
			}
			if seenPairs[pairKey] {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(ri.Text), strings.TrimSpace(rj.Text)) {
				seenPairs[pairKey] = true
				findings = append(findings, conflictFinding{Type: "duplicate", A: ri.ID, B: rj.ID, Reason: "same text in two records"})
				continue
			}
			reason := pairConflictReason(ri, rj)
			if reason == "" {
				if ri.Kind == "failed" || rj.Kind == "failed" {
					failed, other := ri, rj
					if rj.Kind == "failed" {
						failed, other = rj, ri
					}
					if other.Kind != "failed" && memHasSubject(failed, other) && len(sharedMemKeywords(failed, other)) >= 2 {
						seenPairs[pairKey] = true
						findings = append(findings, conflictFinding{Type: "failed_warning", A: failed.ID, B: other.ID, Reason: "a failed approach names the same subject"})
					}
				}
				continue
			}
			seenPairs[pairKey] = true
			linked, resolved := false, false
			for _, l := range links {
				if l.Kind != "conflicts_with" {
					continue
				}
				if (l.From == ri.ID && l.To == rj.ID) || (l.From == rj.ID && l.To == ri.ID) {
					linked = true
					resolved = strings.Contains(l.Note, "resolved:")
				}
			}
			findings = append(findings, conflictFinding{Type: "conflict", A: ri.ID, B: rj.ID, Reason: reason, Linked: linked, Resolved: resolved})
			if persist && !linked {
				toAdd = append(toAdd, memLink{From: ri.ID, Kind: "conflicts_with", To: rj.ID, Note: reason})
			}
		}
	}
	if persist && len(toAdd) > 0 {
		scope, _ := a.scopeOfRecord(root, toAdd[0].From)
		if scope == "" {
			scope = scopeProject
		}
		if err := a.withMemoryLock(scope, root, func() error {
			for _, l := range toAdd {
				l.Added = a.now().Format("2006-01-02 15:04:05")
				if err := a.addLinkLocked(scope, root, l); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return findings, err
		}
	}
	return findings, nil
}

// reviewConflict resolves a flagged conflict between keepID and otherID.
// action is keep, keep_other, merge, or dismiss.
func (a *app) reviewConflict(root, keepID, otherID, action, mergedText string) error {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		action = "keep"
	}
	if otherID == "" {
		return fmt.Errorf("the other record id is required")
	}
	if keepID == otherID {
		return fmt.Errorf("ids must differ")
	}
	if _, err := a.findMemory(root, keepID); err != nil {
		return err
	}
	if _, err := a.findMemory(root, otherID); err != nil {
		return err
	}
	// Find the link row first.
	links, err := a.readLinks(root)
	if err != nil {
		return err
	}
	linkIdx := -1
	for i, l := range links {
		if l.Kind == "conflicts_with" && ((l.From == keepID && l.To == otherID) || (l.From == otherID && l.To == keepID)) {
			linkIdx = i
			break
		}
	}
	if linkIdx < 0 {
		return fmt.Errorf("no conflict link between %s and %s", keepID, otherID)
	}
	now := a.now().Format("2006-01-02 15:04:05")
	// Archived record is either otherID (keep/merge) or keepID (keep_other).
	archiveID := otherID
	if action == "keep_other" {
		archiveID = keepID
	}
	if action == "merge" {
		if strings.TrimSpace(mergedText) == "" {
			a1, _ := a.findMemory(root, keepID)
			a2, _ := a.findMemory(root, otherID)
			mergedText = a1.Text + "; " + a2.Text
		}
		if _, err := a.editMemory(root, keepID, mergedText); err != nil {
			return err
		}
	}
	if action == "keep" || action == "keep_other" || action == "merge" {
		if err := a.archiveMemory(root, archiveID); err != nil {
			return err
		}
	}
	fileScope := links[linkIdx].FileScope
	links[linkIdx].Note = strings.TrimSpace(links[linkIdx].Note) + " resolved:" + action + " at " + now
	return a.withMemoryLock(fileScope, root, func() error {
		if err := a.writeLinksFileLocked(fileScope, root, links); err != nil {
			return err
		}
		return a.appendHistoryLocked(fileScope, root, historyEntry{Time: now, Action: "review", ID: keepID, Scope: fileScope, Note: action + " " + otherID})
	})
}

// mergeMemory merges otherID into keepID and archives otherID.
func (a *app) mergeMemory(root, keepID, otherID, body string) (memRecord, error) {
	keepRec, err := a.findMemory(root, keepID)
	if err != nil {
		return memRecord{}, err
	}
	otherRec, err := a.findMemory(root, otherID)
	if err != nil {
		return memRecord{}, err
	}
	if keepID == otherID {
		return memRecord{}, fmt.Errorf("ids must differ")
	}
	text := sanitizeLessonField(body)
	if text == "" {
		text = keepRec.Text + "; " + otherRec.Text
	}
	updated, err := a.editMemory(root, keepID, text)
	if err != nil {
		return memRecord{}, err
	}
	if err := a.archiveMemory(root, otherID); err != nil {
		return memRecord{}, err
	}
	_ = a.linkMemory(root, keepID, "supersedes", otherID, "merged")
	return updated, nil
}

// topicsSummary groups active records by topic for the knowledge view.
type topicPage struct {
	Topic   string      `json:"topic"`
	Count   int         `json:"count"`
	Records []memRecord `json:"records"`
}

func (a *app) knowledgeTopics(root string) []topicPage {
	byTopic := map[string][]memRecord{}
	for _, r := range a.listMemory(root, scopeAll, "", "", "", "") {
		t := strings.TrimSpace(r.Topic)
		if t == "" {
			t = "untagged"
		}
		byTopic[t] = append(byTopic[t], r)
	}
	var out []topicPage
	for t, recs := range byTopic {
		out = append(out, topicPage{Topic: t, Count: len(recs), Records: recs})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Topic < out[j].Topic
	})
	return out
}

// memQueryTokens is used by tests.
func memSharedCount(a, b memRecord) int { return len(sharedMemKeywords(a, b)) }
