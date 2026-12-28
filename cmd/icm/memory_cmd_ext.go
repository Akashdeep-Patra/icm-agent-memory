package main

import (
	"fmt"
	"strings"
)

// cmdRecallExt handles recall with scope, kind, or JSON output. It reads
// project and global memory, ranks with the local rule scorer, and prints
// each hit with its scope. Failed approaches are marked.
func (a *app) cmdRecallExt(root string, classic []string, scope, kind string, wantJSON bool) int {
	query, limit, budget, err := parseRecallArgs(classic)
	if err != nil {
		if err.Error() == "help" {
			fmt.Fprintln(a.stdout, "usage: icm recall [\"query\" | --query Q] [--limit N] [--budget N] [--scope all|project|global] [--kind K] [--json]")
			return 0
		}
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	if normalizeScope(scope) == "" {
		fmt.Fprintln(a.stderr, "error: --scope must be all, project, or global")
		return 2
	}
	if scope == "" {
		scope = scopeAll
	}
	recs := a.listMemory(root, scope, query, kind, "", "")
	if limit <= 0 {
		limit = 10
	}
	if query != "" && len(recs) > limit {
		recs = recs[:limit]
	}
	if recs == nil {
		recs = []memRecord{}
	}
	if wantJSON {
		fmt.Fprintln(a.stdout, memJSON(map[string]any{"query": query, "count": len(recs), "records": recs}))
		a.recordCommand(root, "recall")
		return 0
	}
	if len(recs) == 0 {
		fmt.Fprintln(a.stdout, "(no matching memory; save one with 'icm remember \"text\" <stage>')")
		a.recordCommand(root, "recall")
		return 0
	}
	var b strings.Builder
	header := "# Memory matching " + fmt.Sprintf("%q", query)
	if query == "" {
		header = "# Memory"
	}
	b.WriteString(header + "\n")
	used := graphApproxTokens(header + "\n")
	count := 0
	for _, r := range recs {
		marker := ""
		if r.Kind == "failed" {
			marker = " (failed approach)"
		}
		line := fmt.Sprintf("- %s [%s/%s]%s %s\n", r.ID, r.Scope, r.Kind, marker, r.Text)
		t := graphApproxTokens(line)
		if budget > 0 && count > 0 && used+t > budget {
			break
		}
		b.WriteString(line)
		used += t
		count++
	}
	out := b.String()
	fmt.Fprint(a.stdout, out)
	a.recordCommand(root, "recall")
	a.recordRecallMetric(root, count, graphApproxTokens(out), strings.TrimSpace(query) != "")
	return 0
}
