package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Handoffs are Markdown files: icm/handoffs/<id>.md in a project and
// $ICM_HOME/handoffs/<id>.md in the global scope.

type handoff struct {
	ID        string   `json:"id"`
	Title     string   `json:"title,omitempty"`
	Status    string   `json:"status"`
	Scope     string   `json:"scope"`
	Created   string   `json:"created,omitempty"`
	Updated   string   `json:"updated,omitempty"`
	Owner     string   `json:"owner,omitempty"`
	Goal      string   `json:"goal"`
	Done      []string `json:"done,omitempty"`
	Blockers  []string `json:"blockers,omitempty"`
	Decisions []string `json:"decisions,omitempty"`
	Verify    []string `json:"verify,omitempty"`
	Links     []string `json:"links,omitempty"`
}

var handoffStatuses = map[string]bool{"open": true, "claimed": true, "closed": true}
var reHandoffID = regexp.MustCompile(`^[a-z0-9-]+$`)

func (a *app) handoffDir(scope, root string) string {
	if scope == scopeGlobal {
		return filepath.Join(a.globalMemoryRoot(), "handoffs")
	}
	return filepath.Join(root, "icm", "handoffs")
}

func (a *app) handoffPath(scope, root, id string) string {
	return filepath.Join(a.handoffDir(scope, root), id+".md")
}

func sanitizeHandoffLine(s string) string { return sanitizeLessonField(s) }

func formatHandoff(h handoff) string {
	if h.Status == "" {
		h.Status = "open"
	}
	var b strings.Builder
	title := h.Title
	if title == "" {
		title = h.Goal
	}
	if len(title) > 80 {
		title = title[:80]
	}
	fmt.Fprintf(&b, "# Handoff %s: %s\n\n", h.ID, sanitizeHandoffLine(title))
	fmt.Fprintf(&b, "- status: %s\n- scope: %s\n- created: %s\n- updated: %s\n- owner: %s\n- goal: %s\n",
		h.Status, h.Scope, h.Created, h.Updated, sanitizeHandoffLine(h.Owner), sanitizeHandoffLine(h.Goal))
	for _, l := range h.Links {
		fmt.Fprintf(&b, "- link: %s\n", sanitizeHandoffLine(l))
	}
	writeSection := func(name string, items []string) {
		fmt.Fprintf(&b, "\n## %s\n", name)
		for _, it := range items {
			fmt.Fprintf(&b, "- %s\n", sanitizeHandoffLine(it))
		}
	}
	writeSection("Done", h.Done)
	writeSection("Blockers", h.Blockers)
	writeSection("Decisions", h.Decisions)
	writeSection("Verify", h.Verify)
	return b.String()
}

func parseHandoff(content, scope, id string) handoff {
	h := handoff{ID: id, Status: "open", Scope: scope}
	section := ""
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "# Handoff ") {
			if idx := strings.Index(line, ": "); idx >= 0 {
				h.Title = strings.TrimSpace(line[idx+2:])
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			section = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "## ")))
			continue
		}
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		item := strings.TrimSpace(line[2:])
		if section == "" {
			key, val, ok := strings.Cut(item, ":")
			if !ok {
				continue
			}
			val = strings.TrimSpace(val)
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "status":
				h.Status = val
			case "scope":
				h.Scope = val
			case "created":
				h.Created = val
			case "updated":
				h.Updated = val
			case "owner":
				h.Owner = val
			case "goal":
				h.Goal = val
			case "link":
				h.Links = append(h.Links, val)
			}
			continue
		}
		switch section {
		case "done":
			h.Done = append(h.Done, item)
		case "blockers":
			h.Blockers = append(h.Blockers, item)
		case "decisions":
			h.Decisions = append(h.Decisions, item)
		case "verify":
			h.Verify = append(h.Verify, item)
		}
	}
	return h
}

func (a *app) readHandoffFile(scope, root, id string) (handoff, error) {
	if !reHandoffID.MatchString(id) {
		return handoff{}, fmt.Errorf("invalid handoff id: %s", id)
	}
	data, err := a.fs.ReadFile(a.handoffPath(scope, root, id))
	if err != nil {
		if os.IsNotExist(err) {
			return handoff{}, fmt.Errorf("handoff not found: %s", id)
		}
		return handoff{}, err
	}
	return parseHandoff(string(data), scope, id), nil
}

func (a *app) findHandoff(root, id string) (handoff, error) {
	if !reHandoffID.MatchString(id) {
		return handoff{}, fmt.Errorf("invalid handoff id: %s", id)
	}
	for _, sc := range []string{scopeProject, scopeGlobal} {
		if h, err := a.readHandoffFile(sc, root, id); err == nil {
			return h, nil
		}
	}
	return handoff{}, fmt.Errorf("handoff not found: %s", id)
}

func (a *app) writeHandoff(h handoff) error {
	return a.writeFileAtomic(a.handoffPath(h.Scope, "", h.ID), []byte(formatHandoff(h)), 0o644)
}

// saveHandoff writes the file into its scope folder.
func (a *app) saveHandoff(root string, h handoff) error {
	if h.Scope != scopeGlobal {
		h.Scope = scopeProject
	}
	p := a.handoffPath(h.Scope, root, h.ID)
	return a.writeFileAtomic(p, []byte(formatHandoff(h)), 0o644)
}

func (a *app) listHandoffs(root, scope, status string) []handoff {
	scope = normalizeScope(scope)
	if scope == "" {
		scope = scopeAll
	}
	scopes := []string{scopeProject, scopeGlobal}
	if scope != scopeAll {
		scopes = []string{scope}
	}
	var out []handoff
	for _, sc := range scopes {
		entries, err := a.fs.ReadDir(a.handoffDir(sc, root))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".md") {
				continue
			}
			id := strings.TrimSuffix(name, ".md")
			if !reHandoffID.MatchString(id) {
				continue
			}
			h, err := a.readHandoffFile(sc, root, id)
			if err != nil {
				continue
			}
			if status != "" && !strings.EqualFold(h.Status, status) {
				continue
			}
			out = append(out, h)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Updated != out[j].Updated {
			return out[i].Updated > out[j].Updated
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (a *app) createHandoff(root, scope, title, goal, owner string) (handoff, error) {
	goal = sanitizeHandoffLine(goal)
	if goal == "" {
		return handoff{}, fmt.Errorf("goal is required")
	}
	if scope = normalizeScope(scope); scope == "" || scope == scopeAll {
		scope = scopeProject
	}
	now := a.now().Format("2006-01-02 15:04:05")
	var h handoff
	err := a.withMemoryLock(scope, root, func() error {
		for attempt := 0; attempt < 5; attempt++ {
			id := "h" + memHash(fmt.Sprintf("%s|%s|%d", now, goal, attempt))[:6]
			if _, err := a.findHandoff(root, id); err == nil {
				continue
			}
			h = handoff{ID: id, Title: sanitizeHandoffLine(title), Status: "open", Scope: scope, Created: now, Updated: now, Owner: sanitizeHandoffLine(owner), Goal: goal}
			return a.saveHandoff(root, h)
		}
		return fmt.Errorf("could not allocate a handoff id")
	})
	return h, err
}

// updateHandoff appends an item to one section (done, blockers, decisions,
// verify) and bumps updated. Section names are matched loosely.
func (a *app) updateHandoff(root, id, section, text string) (handoff, error) {
	text = sanitizeHandoffLine(text)
	if text == "" {
		return handoff{}, fmt.Errorf("text is required")
	}
	h, err := a.findHandoff(root, id)
	if err != nil {
		return handoff{}, err
	}
	switch strings.ToLower(strings.TrimSpace(section)) {
	case "done":
		h.Done = append(h.Done, text)
	case "blocker", "blockers":
		h.Blockers = append(h.Blockers, text)
	case "decision", "decisions":
		h.Decisions = append(h.Decisions, text)
	case "verify", "verification":
		h.Verify = append(h.Verify, text)
	default:
		return handoff{}, fmt.Errorf("unknown section %q (use done, blockers, decisions, or verify)", section)
	}
	h.Updated = a.now().Format("2006-01-02 15:04:05")
	return h, a.saveHandoff(root, h)
}

func (a *app) setHandoffState(root, id, status, owner string) (handoff, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if !handoffStatuses[status] {
		return handoff{}, fmt.Errorf("unknown status %q (use open, claimed, or closed)", status)
	}
	h, err := a.findHandoff(root, id)
	if err != nil {
		return handoff{}, err
	}
	if status == "claimed" && strings.TrimSpace(owner) == "" {
		owner = "agent"
	}
	if strings.TrimSpace(owner) != "" {
		h.Owner = sanitizeHandoffLine(owner)
	}
	h.Status = status
	h.Updated = a.now().Format("2006-01-02 15:04:05")
	return h, a.saveHandoff(root, h)
}

// handoffPrompt is the text a person can paste into the next agent.
func handoffPrompt(h handoff) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Continue handoff %s (%s). Goal: %s\n", h.ID, h.Status, h.Goal)
	for _, d := range h.Done {
		fmt.Fprintf(&b, "Done: %s\n", d)
	}
	for _, bl := range h.Blockers {
		fmt.Fprintf(&b, "Blocker: %s\n", bl)
	}
	for _, d := range h.Decisions {
		fmt.Fprintf(&b, "Decision: %s\n", d)
	}
	for _, v := range h.Verify {
		fmt.Fprintf(&b, "Verify: %s\n", v)
	}
	fmt.Fprintf(&b, "Read and update this handoff with icm handoff show %s, claim it with icm handoff claim %s, and close it when the checks pass.\n", h.ID, h.ID)
	return b.String()
}
