package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CLI commands for the extended Markdown memory store: icm memory, icm handoff,
// icm skills, and icm knowledge.

func memJSON(v any) string {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(data)
}

func printMemRecordLine(w interface{ Write([]byte) (int, error) }, r memRecord) {
	tags := r.Scope + "/" + r.Kind
	if r.Archived {
		tags += "/archived"
	}
	if r.Pinned {
		tags += "/pinned"
	}
	fmt.Fprintf(w, "%s  [%s]  %s\n", r.ID, tags, r.Text)
	if r.Topic != "" || r.Stage != "" || r.Source != "" {
		extra := []string{}
		if r.Stage != "" {
			extra = append(extra, "stage="+r.Stage)
		}
		if r.Topic != "" {
			extra = append(extra, "topic="+r.Topic)
		}
		if r.Source != "" {
			extra = append(extra, "source="+r.Source)
		}
		fmt.Fprintf(w, "      %s\n", strings.Join(extra, " "))
	}
}

func flagValue(args []string, i int, name string) (string, int, bool, error) {
	arg := args[i]
	if arg == "--"+name {
		if i+1 >= len(args) {
			return "", i, true, fmt.Errorf("--%s needs a value", name)
		}
		return args[i+1], i + 1, true, nil
	}
	if strings.HasPrefix(arg, "--"+name+"=") {
		return strings.TrimPrefix(arg, "--"+name+"="), i, true, nil
	}
	return "", i, false, nil
}

func (a *app) cmdMemory(root string, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(a.stdout, `usage: icm memory <command>

Commands:
  list [--scope all|project|global] [--query Q] [--kind K] [--topic T] [--status active|archived|all|pinned] [--json]
  search <query> [--scope ...] [--kind K] [--json]
  show <id> [--json]                 Records, links, and history for one id
  edit <id> <text>                   Replace the text and keep history
  pin <id> | unpin <id>              Pin or unpin a record
  archive <id> | restore <id>        Move a record to or from ARCHIVE.md
  history <id> [--json]              Show the change log for one id
  restore-version <id> <n>           Restore the n-th recorded version of its text
  link <from> <kind> <to> [--note N] Link kinds: related, supersedes, derived_from, conflicts_with, depends_on, supports
  unlink <from> <kind> <to>
  merge <keep> <other> [--text T]    Merge text into keep, archive other
  check [--dry-run] [--json]         Local conflict scan; adds links unless --dry-run
  review <keep> <other> <keep|keep_other|merge|dismiss> [--text T]
  topics [--json]                    Group active records by topic
  export [--scope ...] [--json]      Dump records as JSON`)
		return 0
	}
	switch args[0] {
	case "list", "search":
		return a.cmdMemoryList(root, args[0], args[1:])
	case "show":
		if len(args) < 2 {
			fmt.Fprintln(a.stderr, "error: memory show needs an id")
			return 2
		}
		rec, err := a.findMemory(root, args[1])
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		links, _ := a.readLinks(root)
		hist := a.memoryHistory(root, rec.ID)
		if hasArg(args[2:], "--json") {
			fmt.Fprintln(a.stdout, memJSON(map[string]any{"record": rec, "links": linksFor(links, rec.ID), "history": hist}))
			return 0
		}
		printMemRecordLine(a.stdout, rec)
		fmt.Fprintf(a.stdout, "links: %d, history: %d entries\n", len(linksFor(links, rec.ID)), len(hist))
		for _, l := range linksFor(links, rec.ID) {
			fmt.Fprintf(a.stdout, "  %s %s %s %s\n", l.From, l.Kind, l.To, l.Note)
		}
		for _, h := range hist {
			fmt.Fprintf(a.stdout, "  %s %s %s\n", h.Time, h.Action, h.Note)
		}
		return 0
	case "edit":
		if len(args) < 3 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory edit <id> <text>")
			return 2
		}
		rec, err := a.editMemory(root, args[1], strings.Join(args[2:], " "))
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Updated %s\n", rec.ID)
		return 0
	case "pin", "unpin":
		if len(args) < 2 {
			fmt.Fprintf(a.stderr, "error: usage: icm memory %s <id>\n", args[0])
			return 2
		}
		rec, err := a.pinMemory(root, args[1], args[0] == "pin")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "%s %s\n", args[0], rec.ID)
		return 0
	case "archive":
		if len(args) < 2 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory archive <id>")
			return 2
		}
		if err := a.archiveMemory(root, args[1]); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Archived %s\n", args[1])
		return 0
	case "restore":
		if len(args) < 2 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory restore <id>")
			return 2
		}
		if err := a.restoreMemory(root, args[1]); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Restored %s\n", args[1])
		return 0
	case "history":
		if len(args) < 2 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory history <id>")
			return 2
		}
		hist := a.memoryHistory(root, args[1])
		if hasArg(args[2:], "--json") {
			fmt.Fprintln(a.stdout, memJSON(hist))
			return 0
		}
		if len(hist) == 0 {
			fmt.Fprintln(a.stdout, "(no history)")
			return 0
		}
		for i, h := range hist {
			fmt.Fprintf(a.stdout, "%d. %s %s %s", i+1, h.Time, h.Action, h.Note)
			if h.New != "" {
				fmt.Fprintf(a.stdout, " | new: %s", h.New)
			}
			if h.Old != "" {
				fmt.Fprintf(a.stdout, " | old: %s", h.Old)
			}
			fmt.Fprintln(a.stdout)
		}
		return 0
	case "restore-version":
		if len(args) < 3 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory restore-version <id> <n>")
			return 2
		}
		n := 0
		if _, err := fmt.Sscanf(args[2], "%d", &n); err != nil {
			fmt.Fprintln(a.stderr, "error: version must be a number")
			return 2
		}
		rec, err := a.restoreVersion(root, args[1], n)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Restored %s to version %d\n", rec.ID, n)
		return 0
	case "link":
		if len(args) < 4 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory link <from> <kind> <to> [--note N]")
			return 2
		}
		note, start, err := parseStringFlag(args[4:], "note")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 2
		}
		_ = start
		if err := a.linkMemory(root, args[1], args[2], args[3], note); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Linked %s %s %s\n", args[1], args[2], args[3])
		return 0
	case "unlink":
		if len(args) < 4 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory unlink <from> <kind> <to>")
			return 2
		}
		if err := a.unlinkMemory(root, args[1], args[2], args[3]); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Unlinked %s %s %s\n", args[1], args[2], args[3])
		return 0
	case "merge":
		if len(args) < 3 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory merge <keep> <other> [--text T]")
			return 2
		}
		text, _, err := parseStringFlag(args[3:], "text")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 2
		}
		rec, err := a.mergeMemory(root, args[1], args[2], text)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Merged %s into %s\n", args[2], rec.ID)
		return 0
	case "check":
		return a.cmdMemoryCheck(root, args[1:])
	case "review":
		if len(args) < 4 {
			fmt.Fprintln(a.stderr, "error: usage: icm memory review <keep> <other> <keep|keep_other|merge|dismiss> [--text T]")
			return 2
		}
		text, _, err := parseStringFlag(args[4:], "text")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 2
		}
		if err := a.reviewConflict(root, args[1], args[2], args[3], text); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Reviewed %s / %s: %s\n", args[1], args[2], args[3])
		return 0
	case "topics":
		topics := a.knowledgeTopics(root)
		if hasArg(args[1:], "--json") {
			fmt.Fprintln(a.stdout, memJSON(topics))
			return 0
		}
		if len(topics) == 0 {
			fmt.Fprintln(a.stdout, "(no memory yet)")
			return 0
		}
		for _, t := range topics {
			fmt.Fprintf(a.stdout, "%s (%d)\n", t.Topic, t.Count)
			for _, r := range t.Records {
				fmt.Fprintf(a.stdout, "  %s [%s/%s] %s\n", r.ID, r.Scope, r.Kind, r.Text)
			}
		}
		return 0
	case "export":
		return a.cmdMemoryList(root, "export", args[1:])
	default:
		fmt.Fprintf(a.stderr, "error: unknown memory command: %s\n", args[0])
		return 2
	}
}

// parseStringFlag finds --name value or --name=value in args, ignoring other flags.
func parseStringFlag(args []string, name string) (string, int, error) {
	for i := 0; i < len(args); i++ {
		v, ni, ok, err := flagValue(args, i, name)
		if err != nil {
			return "", i, err
		}
		if ok {
			return v, ni, nil
		}
	}
	return "", -1, nil
}

func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func (a *app) cmdMemoryList(root, mode string, args []string) int {
	scope, query, kind, topic, status := scopeAll, "", "", "", ""
	wantJSON := mode == "export"
	var pos []string
	for i := 0; i < len(args); i++ {
		var ok bool
		var err error
		if v, ni, o, e := flagValue(args, i, "scope"); o {
			scope, i, ok, err = v, ni, true, e
		} else if v, ni, o, e := flagValue(args, i, "query"); o {
			query, i, ok, err = v, ni, true, e
		} else if v, ni, o, e := flagValue(args, i, "kind"); o {
			kind, i, ok, err = v, ni, true, e
		} else if v, ni, o, e := flagValue(args, i, "topic"); o {
			topic, i, ok, err = v, ni, true, e
		} else if v, ni, o, e := flagValue(args, i, "status"); o {
			status, i, ok, err = v, ni, true, e
		}
		if ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			continue
		}
		if args[i] == "--json" {
			wantJSON = true
			continue
		}
		if strings.HasPrefix(args[i], "-") {
			fmt.Fprintf(a.stderr, "error: unknown flag: %s\n", args[i])
			return 2
		}
		pos = append(pos, args[i])
	}
	if query == "" && len(pos) > 0 {
		query = strings.Join(pos, " ")
	}
	if normalizeScope(scope) == "" {
		fmt.Fprintln(a.stderr, "error: --scope must be all, project, or global")
		return 2
	}
	recs := a.listMemory(root, scope, query, kind, topic, status)
	if recs == nil {
		recs = []memRecord{}
	}
	if wantJSON {
		fmt.Fprintln(a.stdout, memJSON(map[string]any{"count": len(recs), "records": recs}))
		return 0
	}
	if len(recs) == 0 {
		fmt.Fprintln(a.stdout, "(no matching memory)")
		return 0
	}
	for _, r := range recs {
		printMemRecordLine(a.stdout, r)
	}
	fmt.Fprintf(a.stdout, "%d record(s)\n", len(recs))
	return 0
}

func (a *app) cmdMemoryCheck(root string, args []string) int {
	dry := hasArg(args, "--dry-run")
	wantJSON := hasArg(args, "--json")
	findings, err := a.checkConflicts(root, !dry)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if findings == nil {
		findings = []conflictFinding{}
	}
	if wantJSON {
		fmt.Fprintln(a.stdout, memJSON(map[string]any{"count": len(findings), "findings": findings}))
		return 0
	}
	if len(findings) == 0 {
		fmt.Fprintln(a.stdout, "No conflicts, duplicates, or failed-approach warnings found.")
		return 0
	}
	for _, f := range findings {
		extra := ""
		if f.Linked {
			extra = " [linked]"
			if f.Resolved {
				extra = " [resolved]"
			}
		}
		fmt.Fprintf(a.stdout, "%s: %s / %s - %s%s\n", f.Type, f.A, f.B, f.Reason, extra)
	}
	if !dry {
		fmt.Fprintln(a.stdout, "Conflicts were linked in LINKS.md. Resolve one with: icm memory review <keep> <other> keep|keep_other|merge|dismiss")
	}
	return 0
}

func (a *app) cmdHandoff(root string, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(a.stdout, `usage: icm handoff <command>

Commands:
  create [--global] [--title T] --goal G   Open a handoff (goal can also be positional)
  list [--scope all|project|global] [--status open|claimed|closed] [--json]
  show <id> [--json | --prompt]    Show one handoff, its JSON, or a paste-ready prompt
  claim <id> [--owner name]        Mark claimed
  update <id> <done|blockers|decisions|verify> <text>
  close <id> | reopen <id>`)
		return 0
	}
	switch args[0] {
	case "create":
		scope, title, goal, owner := scopeProject, "", "", ""
		var pos []string
		for i := 1; i < len(args); i++ {
			if args[i] == "--global" {
				scope = scopeGlobal
				continue
			}
			handled := false
			for _, f := range []struct {
				name string
				dst  *string
			}{{"scope", &scope}, {"title", &title}, {"goal", &goal}, {"owner", &owner}} {
				v, ni, ok, err := flagValue(args, i, f.name)
				if err != nil {
					fmt.Fprintln(a.stderr, "error:", err)
					return 2
				}
				if ok {
					*f.dst = v
					i = ni
					handled = true
					break
				}
			}
			if handled {
				continue
			}
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintf(a.stderr, "error: unknown flag: %s\n", args[i])
				return 2
			}
			pos = append(pos, args[i])
		}
		if goal == "" && len(pos) > 0 {
			goal = strings.Join(pos, " ")
		}
		h, err := a.createHandoff(root, scope, title, goal, owner)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Created handoff %s (%s)\n", h.ID, h.Scope)
		return 0
	case "list":
		scope, status := scopeAll, ""
		wantJSON := false
		for i := 1; i < len(args); i++ {
			var ok bool
			var err error
			if v, ni, o, e := flagValue(args, i, "scope"); o {
				scope, i, ok, err = v, ni, true, e
			} else if v, ni, o, e := flagValue(args, i, "status"); o {
				status, i, ok, err = v, ni, true, e
			}
			if ok {
				if err != nil {
					fmt.Fprintln(a.stderr, "error:", err)
					return 2
				}
				continue
			}
			if args[i] == "--json" {
				wantJSON = true
			}
		}
		if normalizeScope(scope) == "" {
			fmt.Fprintln(a.stderr, "error: --scope must be all, project, or global")
			return 2
		}
		list := a.listHandoffs(root, scope, status)
		if list == nil {
			list = []handoff{}
		}
		if wantJSON {
			fmt.Fprintln(a.stdout, memJSON(map[string]any{"count": len(list), "handoffs": list}))
			return 0
		}
		if len(list) == 0 {
			fmt.Fprintln(a.stdout, "(no handoffs)")
			return 0
		}
		for _, h := range list {
			fmt.Fprintf(a.stdout, "%s  [%s/%s]  %s\n", h.ID, h.Scope, h.Status, h.Goal)
		}
		return 0
	case "show":
		if len(args) < 2 {
			fmt.Fprintln(a.stderr, "error: handoff show needs an id")
			return 2
		}
		h, err := a.findHandoff(root, args[1])
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if hasArg(args[2:], "--json") {
			fmt.Fprintln(a.stdout, memJSON(h))
			return 0
		}
		if hasArg(args[2:], "--prompt") {
			fmt.Fprint(a.stdout, handoffPrompt(h))
			return 0
		}
		fmt.Fprint(a.stdout, formatHandoff(h))
		return 0
	case "claim", "close", "reopen":
		if len(args) < 2 {
			fmt.Fprintf(a.stderr, "error: handoff %s needs an id\n", args[0])
			return 2
		}
		status := "closed"
		if args[0] == "claim" {
			status = "claimed"
		} else if args[0] == "reopen" {
			status = "open"
		}
		owner, _, err := parseStringFlag(args[2:], "owner")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 2
		}
		h, err := a.setHandoffState(root, args[1], status, owner)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Handoff %s is now %s\n", h.ID, h.Status)
		return 0
	case "update":
		if len(args) < 4 {
			fmt.Fprintln(a.stderr, "error: usage: icm handoff update <id> <done|blockers|decisions|verify> <text>")
			return 2
		}
		h, err := a.updateHandoff(root, args[1], args[2], strings.Join(args[3:], " "))
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Updated handoff %s\n", h.ID)
		return 0
	default:
		fmt.Fprintf(a.stderr, "error: unknown handoff command: %s\n", args[0])
		return 2
	}
}

func (a *app) cmdSkills(root string, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(a.stdout, `usage: icm skills <command>

Commands:
  list [--json] [--source S]     Read-only list of installed skills
  show <name> [--source S]       Print a skill's SKILL.md (capped at 256 KiB)
  diff <name> --from S --to S    Compare two copies
  sync <name> --from S --to S [--write]
                                 Copy a skill to another source; needs --write, keeps a .bak
  Sources: claude, codex, agents, project-claude, project-codex, project-agents`)
		return 0
	}
	switch args[0] {
	case "list":
		source := ""
		wantJSON := false
		for i := 1; i < len(args); i++ {
			if v, ni, ok, err := flagValue(args, i, "source"); ok {
				if err != nil {
					fmt.Fprintln(a.stderr, "error:", err)
					return 2
				}
				source, i = v, ni
			} else if args[i] == "--json" {
				wantJSON = true
			}
		}
		list := a.scanSkills(root)
		var filtered []skillInfo
		for _, s := range list {
			if source == "" || s.Source == source {
				filtered = append(filtered, s)
			}
		}
		if filtered == nil {
			filtered = []skillInfo{}
		}
		if wantJSON {
			fmt.Fprintln(a.stdout, memJSON(map[string]any{"count": len(filtered), "skills": filtered}))
			return 0
		}
		if len(filtered) == 0 {
			fmt.Fprintln(a.stdout, "(no skills found)")
			return 0
		}
		for _, s := range filtered {
			ver := s.Version
			if ver == "" {
				ver = "-"
			}
			fmt.Fprintf(a.stdout, "%s  [%s]  v%s  %dB  %s\n", s.Name, s.Source, ver, s.Bytes, s.Hash)
		}
		return 0
	case "show":
		if len(args) < 2 {
			fmt.Fprintln(a.stderr, "error: skills show needs a name")
			return 2
		}
		source, _, err := parseStringFlag(args[2:], "source")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 2
		}
		copies, err := a.findSkill(root, args[1])
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		for _, s := range copies {
			if source != "" && s.Source != source {
				continue
			}
			content, cut, err := a.readSkillContent(s)
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 1
			}
			fmt.Fprintf(a.stdout, "--- %s (%s) %s ---\n", s.Name, s.Source, s.Hash)
			fmt.Fprint(a.stdout, content)
			if !strings.HasSuffix(content, "\n") {
				fmt.Fprintln(a.stdout)
			}
			if cut {
				fmt.Fprintln(a.stdout, "(cut at 256 KiB)")
			}
			if source != "" {
				return 0
			}
		}
		return 0
	case "diff", "sync":
		if len(args) < 2 {
			fmt.Fprintf(a.stderr, "error: skills %s needs a name\n", args[0])
			return 2
		}
		from, _, err := parseStringFlag(args[2:], "from")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 2
		}
		to, _, err := parseStringFlag(args[2:], "to")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 2
		}
		if from == "" || to == "" {
			fmt.Fprintf(a.stderr, "error: skills %s needs --from and --to sources\n", args[0])
			return 2
		}
		if args[0] == "diff" {
			out, err := a.diffSkill(root, args[1], from, to)
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 1
			}
			fmt.Fprint(a.stdout, out)
			return 0
		}
		out, err := a.syncSkill(root, args[1], from, to, hasArg(args[2:], "--write"))
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprint(a.stdout, out)
		return 0
	default:
		fmt.Fprintf(a.stderr, "error: unknown skills command: %s\n", args[0])
		return 2
	}
}

func (a *app) cmdKnowledge(root string, args []string) int {
	if len(args) > 0 && args[0] == "topics" {
		return a.cmdMemory(root, append([]string{"topics"}, args[1:]...))
	}
	topics := a.knowledgeTopics(root)
	if hasArg(args, "--json") {
		fmt.Fprintln(a.stdout, memJSON(topics))
		return 0
	}
	if len(topics) == 0 {
		fmt.Fprintln(a.stdout, "(no memory yet)")
		return 0
	}
	for _, t := range topics {
		fmt.Fprintf(a.stdout, "## %s (%d)\n", t.Topic, t.Count)
		for _, r := range t.Records {
			fmt.Fprintf(a.stdout, "- [%s] %s (%s/%s)\n", r.ID, r.Text, r.Scope, r.Kind)
		}
		fmt.Fprintln(a.stdout)
	}
	return 0
}
