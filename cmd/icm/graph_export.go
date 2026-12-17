package main

import (
	"fmt"
	"html"
	"math"
	"path/filepath"
	"sort"
	"strings"
)

func renderGraphReport(g *Graph) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Graph Report\n\n")
	fmt.Fprintf(&b, "- Generated: %s\n", g.GeneratedAt)
	if g.Root != "" {
		fmt.Fprintf(&b, "- Root: `%s`\n", g.Root)
	}
	fmt.Fprintf(&b, "- Files: %d\n- Nodes: %d\n- Edges: %d\n- Communities: %d\n\n", g.Stats.Files, g.Stats.Nodes, g.Stats.Edges, g.Stats.Communities)

	deg := graphDegree(g)
	nodes := graphNodeMap(g)
	ordered := append([]GraphNode(nil), g.Nodes...)
	sort.Slice(ordered, func(i, j int) bool {
		di, dj := deg[ordered[i].ID], deg[ordered[j].ID]
		if di != dj {
			return di > dj
		}
		return ordered[i].ID < ordered[j].ID
	})

	b.WriteString("## God nodes\n\n")
	b.WriteString("| Node | Kind | Degree | Location |\n|------|------|--------|----------|\n")
	for i := 0; i < len(ordered) && i < 10; i++ {
		n := ordered[i]
		fmt.Fprintf(&b, "| `%s` | %s | %d | %s |\n", strings.ReplaceAll(n.Label, "|", "\\|"), n.Kind, deg[n.ID], graphNodeLocation(&n))
	}
	b.WriteString("\n## Communities\n\n")
	for _, c := range g.Communities {
		fmt.Fprintf(&b, "### %s (%d nodes)\n\n", c.Label, c.Size)
		shown := c.Members
		if len(shown) > 20 {
			shown = shown[:20]
		}
		labels := make([]string, 0, len(shown))
		for _, id := range shown {
			if n := nodes[id]; n != nil {
				labels = append(labels, graphNodeDisplay(n))
			}
		}
		fmt.Fprintf(&b, "%s", strings.Join(labels, ", "))
		if len(c.Members) > len(shown) {
			fmt.Fprintf(&b, ", ... (+%d more)", len(c.Members)-len(shown))
		}
		b.WriteString("\n\n")
	}
	if len(g.Communities) == 0 {
		b.WriteString("No communities were computed (use `icm graph cluster-only`).\n\n")
	}

	b.WriteString("## Edges by relation\n\n")
	relations := make([]string, 0, len(g.Stats.Relations))
	for r := range g.Stats.Relations {
		relations = append(relations, r)
	}
	sort.Strings(relations)
	for _, r := range relations {
		fmt.Fprintf(&b, "- `%s`: %d\n", r, g.Stats.Relations[r])
	}
	b.WriteString("\n## Rationale and doc notes\n\n")
	noteCount := 0
	for _, n := range g.Nodes {
		if n.Kind != "note" {
			continue
		}
		fmt.Fprintf(&b, "- %s (%s)\n", n.Label, graphNodeLocation(&n))
		noteCount++
		if noteCount >= 50 {
			b.WriteString("- ... more notes in graph.json\n")
			break
		}
	}
	if noteCount == 0 {
		b.WriteString("No `NOTE:` or `WHY:` comments found.\n")
	}
	b.WriteString("\n## Interactive view\n\nOpen `graphify-out/graph.html` in a browser to explore the graph. Use `icm graph query`, `path`, `explain`, or `affected` from the terminal.\n")
	return b.String()
}

func renderCallflowHTML(g *Graph) string {
	nodes := graphNodeMap(g)
	var b strings.Builder
	b.WriteString(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>icm callflow</title>
<style>body{font-family:system-ui,sans-serif;background:#0d1117;color:#e6edf3;margin:0;padding:24px;line-height:1.5}h1,h2{color:#58a6ff}code{background:#161b22;padding:2px 5px;border-radius:4px}a{color:#58a6ff}table{border-collapse:collapse;width:100%;margin:12px 0}td,th{border:1px solid #30363d;padding:6px 8px;text-align:left}th{background:#161b22}</style></head><body>
<h1>Callflow</h1>
`)
	fmt.Fprintf(&b, "<p>%d nodes, %d edges.</p>\n", len(g.Nodes), len(g.Edges))
	b.WriteString("<h2>Call edges</h2><table><tr><th>Caller</th><th>Callee</th><th>Location</th></tr>\n")
	count := 0
	for _, e := range g.Edges {
		if e.Relation != "calls" {
			continue
		}
		src := graphNodeDisplay(nodes[e.Source])
		dst := graphNodeDisplay(nodes[e.Target])
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td></tr>\n", html.EscapeString(src), html.EscapeString(dst), html.EscapeString(fmt.Sprintf("%s:%d", e.File, e.Line)))
		count++
	}
	if count == 0 {
		b.WriteString("<tr><td colspan=\"3\">No call edges found.</td></tr>\n")
	}
	b.WriteString("</table>\n<h2>Imports</h2><table><tr><th>File</th><th>Module</th></tr>\n")
	for _, e := range g.Edges {
		if e.Relation != "imports" {
			continue
		}
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td></tr>\n", html.EscapeString(graphNodeDisplay(nodes[e.Source])), html.EscapeString(graphNodeDisplay(nodes[e.Target])))
	}
	b.WriteString("</table>\n</body></html>\n")
	return b.String()
}

func renderSVG(g *Graph) string {
	const width, height = 1400, 900
	commIndex := map[string]int{}
	for i, c := range g.Communities {
		commIndex[c.ID] = i
	}
	positions := map[string][2]float64{}
	groups := map[string][]string{}
	for _, n := range g.Nodes {
		key := n.Community
		if key == "" {
			key = "none"
		}
		groups[key] = append(groups[key], n.ID)
	}
	groupKeys := make([]string, 0, len(groups))
	for k := range groups {
		groupKeys = append(groupKeys, k)
	}
	sort.Strings(groupKeys)
	palette := []string{"#58a6ff", "#3fb950", "#d29922", "#f778ba", "#a371f7", "#39c5cf", "#ff7b72", "#bc8cff", "#7ee787", "#e3b341"}
	for gi, key := range groupKeys {
		gx := 700 + math.Cos(float64(gi)*2*math.Pi/math.Max(1, float64(len(groupKeys))))*380
		gy := 450 + math.Sin(float64(gi)*2*math.Pi/math.Max(1, float64(len(groupKeys))))*260
		members := groups[key]
		sort.Strings(members)
		for mi, id := range members {
			r := 26 * math.Sqrt(float64(len(members)))
			angle := float64(mi) * 2 * math.Pi / math.Max(1, float64(len(members)))
			positions[id] = [2]float64{gx + math.Cos(angle)*r, gy + math.Sin(angle)*r}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\">\n", width, height, width, height)
	b.WriteString("<rect width=\"100%\" height=\"100%\" fill=\"#0d1117\"/>\n")
	b.WriteString("<g stroke=\"#30363d\" stroke-opacity=\"0.55\">\n")
	for _, e := range g.Edges {
		p1, ok1 := positions[e.Source]
		p2, ok2 := positions[e.Target]
		if !ok1 || !ok2 {
			continue
		}
		fmt.Fprintf(&b, "<line x1=\"%.1f\" y1=\"%.1f\" x2=\"%.1f\" y2=\"%.1f\" stroke-width=\"1\"/>\n", p1[0], p1[1], p2[0], p2[1])
	}
	b.WriteString("</g>\n<g>\n")
	for _, n := range g.Nodes {
		p := positions[n.ID]
		color := palette[commIndex[n.Community]%len(palette)]
		fmt.Fprintf(&b, "<circle cx=\"%.1f\" cy=\"%.1f\" r=\"5\" fill=\"%s\"><title>%s</title></circle>\n", p[0], p[1], color, html.EscapeString(n.Label))
		fmt.Fprintf(&b, "<text x=\"%.1f\" y=\"%.1f\" fill=\"#e6edf3\" font-size=\"10\" font-family=\"sans-serif\">%s</text>\n", p[0]+7, p[1]+3, html.EscapeString(truncateLabel(n.Label, 26)))
	}
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

func renderGraphML(g *Graph) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<graphml xmlns="http://graphml.graphdrawing.org/xmlns">
  <key id="label" for="node" attr.name="label" attr.type="string"/>
  <key id="kind" for="node" attr.name="kind" attr.type="string"/>
  <key id="file" for="node" attr.name="file" attr.type="string"/>
  <key id="line" for="node" attr.name="line" attr.type="int"/>
  <key id="relation" for="edge" attr.name="relation" attr.type="string"/>
  <key id="confidence" for="edge" attr.name="confidence" attr.type="string"/>
  <graph id="icm" edgedefault="directed">
`)
	for _, n := range g.Nodes {
		fmt.Fprintf(&b, "    <node id=\"%s\"><data key=\"label\">%s</data><data key=\"kind\">%s</data><data key=\"file\">%s</data><data key=\"line\">%d</data></node>\n",
			html.EscapeString(n.ID), html.EscapeString(n.Label), html.EscapeString(n.Kind), html.EscapeString(n.File), n.Line)
	}
	for i, e := range g.Edges {
		fmt.Fprintf(&b, "    <edge id=\"e%d\" source=\"%s\" target=\"%s\"><data key=\"relation\">%s</data><data key=\"confidence\">%s</data></edge>\n",
			i, html.EscapeString(e.Source), html.EscapeString(e.Target), html.EscapeString(e.Relation), html.EscapeString(e.Confidence))
	}
	b.WriteString("  </graph>\n</graphml>\n")
	return b.String()
}

func cypherString(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "'", "\\'") + "'"
}

func renderCypher(g *Graph, databaseLabel string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// icm graph export for %s\n", databaseLabel)
	for _, n := range g.Nodes {
		fmt.Fprintf(&b, "MERGE (n:Node {id: %s}) SET n.label = %s, n.kind = %s, n.file = %s, n.line = %d, n.community = %s;\n",
			cypherString(n.ID), cypherString(n.Label), cypherString(n.Kind), cypherString(n.File), n.Line, cypherString(n.Community))
	}
	for _, e := range g.Edges {
		rel := strings.ToUpper(e.Relation)
		var clean strings.Builder
		for _, r := range rel {
			if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
				clean.WriteRune(r)
			} else {
				clean.WriteByte('_')
			}
		}
		fmt.Fprintf(&b, "MATCH (a:Node {id: %s}), (b:Node {id: %s}) MERGE (a)-[r:%s]->(b);\n",
			cypherString(e.Source), cypherString(e.Target), clean.String())
	}
	return b.String()
}

func renderWiki(g *Graph) []struct {
	Path string
	Data string
} {
	nodes := graphNodeMap(g)
	var files []struct {
		Path string
		Data string
	}
	var index strings.Builder
	index.WriteString("# Graph Wiki\n\n")
	fmt.Fprintf(&index, "Generated %s. %d nodes, %d edges, %d communities.\n\n", g.GeneratedAt, len(g.Nodes), len(g.Edges), len(g.Communities))
	for _, c := range g.Communities {
		name := c.ID + ".md"
		fmt.Fprintf(&index, "- [%s (%d nodes)](%s)\n", c.Label, c.Size, name)
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n", c.Label)
		b.WriteString("## Nodes\n\n")
		for _, id := range c.Members {
			n := nodes[id]
			if n == nil {
				continue
			}
			fmt.Fprintf(&b, "- **%s** (`%s`, %s", graphNodeDisplay(n), n.Kind, graphNodeLocation(n))
			if n.Community != "" {
				fmt.Fprintf(&b, ", %s", n.Community)
			}
			b.WriteString(")\n")
		}
		b.WriteString("\n## Connections\n\n")
		for _, e := range g.Edges {
			if nodes[e.Source] == nil || nodes[e.Target] == nil {
				continue
			}
			// Only keep edges whose endpoints belong to this community file.
			if nodes[e.Source].Community == c.ID && nodes[e.Target].Community == c.ID {
				fmt.Fprintf(&b, "- %s --%s--> %s (%s)\n", graphNodeDisplay(nodes[e.Source]), e.Relation, graphNodeDisplay(nodes[e.Target]), e.Confidence)
			}
		}
		files = append(files, struct {
			Path string
			Data string
		}{Path: name, Data: b.String()})
	}
	files = append(files, struct {
		Path string
		Data string
	}{Path: "README.md", Data: index.String()})
	return files
}

func renderObsidian(g *Graph) []struct {
	Path string
	Data string
} {
	noteName := map[string]string{}
	used := map[string]int{}
	for _, n := range g.Nodes {
		base := graphSlug(graphNodeDisplay(&n))
		if base == "section" {
			base = "node"
		}
		used[base]++
		name := base
		if used[base] > 1 {
			name = fmt.Sprintf("%s-%d", base, used[base])
		}
		noteName[n.ID] = name
	}
	var files []struct {
		Path string
		Data string
	}
	var index strings.Builder
	index.WriteString("# Obsidian Graph Notes\n\n")
	for _, n := range g.Nodes {
		name := noteName[n.ID]
		fmt.Fprintf(&index, "- [[%s]] (%s)\n", name, n.Kind)
		var b strings.Builder
		b.WriteString("---\n")
		fmt.Fprintf(&b, "id: %s\nlabel: %s\nkind: %s\nfile: %s\nline: %d\ncommunity: %s\n---\n\n", n.ID, strings.ReplaceAll(n.Label, "\n", " "), n.Kind, n.File, n.Line, n.Community)
		fmt.Fprintf(&b, "# %s\n\n", graphNodeDisplay(&n))
		if n.File != "" {
			fmt.Fprintf(&b, "Location: `%s`\n\n", graphNodeLocation(&n))
		}
		b.WriteString("## Links\n\n")
		for _, e := range g.Edges {
			if e.Source == n.ID {
				if target := noteName[e.Target]; target != "" {
					fmt.Fprintf(&b, "- [[%s]] --%s--> (%s)\n", target, e.Relation, e.Confidence)
				}
			}
			if e.Target == n.ID {
				if source := noteName[e.Source]; source != "" {
					fmt.Fprintf(&b, "- [[%s]] --%s--> this (%s)\n", source, e.Relation, e.Confidence)
				}
			}
		}
		files = append(files, struct {
			Path string
			Data string
		}{Path: filepath.ToSlash(filepath.Join("notes", name+".md")), Data: b.String()})
	}
	files = append(files, struct {
		Path string
		Data string
	}{Path: "README.md", Data: index.String()})
	return files
}
