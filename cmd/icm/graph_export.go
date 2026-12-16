package main

import (
	"encoding/json"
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

func renderGraphHTML(g *Graph) string {
	data, _ := json.Marshal(g)
	tpl := `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>icm graph</title>
<style>
:root { color-scheme: dark; --bg:#0d1117; --panel:#161b22; --line:#30363d; --text:#e6edf3; --muted:#8b949e; --accent:#58a6ff; }
* { box-sizing: border-box; }
html, body { margin:0; height:100%; background:var(--bg); color:var(--text); font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif; }
#app { display:flex; height:100%; }
#main { position:relative; flex:1; min-width:0; }
#canvas { display:block; width:100%; height:100%; cursor:grab; }
#sidebar { width:320px; border-left:1px solid var(--line); background:var(--panel); padding:14px; overflow:auto; }
#sidebar h1 { font-size:16px; margin:0 0 8px; }
#sidebar h2 { font-size:13px; margin:16px 0 6px; color:var(--muted); text-transform:uppercase; letter-spacing:.05em; }
#search { width:100%; padding:8px; border:1px solid var(--line); border-radius:6px; background:var(--bg); color:var(--text); }
#stats { color:var(--muted); font-size:12px; line-height:1.6; }
#details { font-size:12px; line-height:1.5; white-space:pre-wrap; word-break:break-word; }
#legend { font-size:12px; color:var(--muted); line-height:1.7; }
.swatch { display:inline-block; width:10px; height:10px; border-radius:50%; margin-right:6px; vertical-align:middle; }
button { background:var(--panel); color:var(--text); border:1px solid var(--line); border-radius:6px; padding:5px 8px; margin:2px 2px 2px 0; cursor:pointer; }
button:hover { border-color:var(--accent); }
</style>
</head>
<body>
<div id="app">
  <div id="main"><canvas id="canvas"></canvas></div>
  <aside id="sidebar">
    <h1>icm graph</h1>
    <input id="search" placeholder="Search nodes, files, labels">
    <div id="stats"></div>
    <h2>Controls</h2>
    <button id="fit">Fit graph</button>
    <button id="reset">Reset layout</button>
    <button id="toggleLabels">Toggle labels</button>
    <h2>Legend</h2>
    <div id="legend"></div>
    <h2>Details</h2>
    <div id="details">Click a node to inspect it.</div>
  </aside>
</div>
<script type="application/json" id="graph-data">__GRAPH_JSON__</script>
<script>
(function () {
  var data = JSON.parse(document.getElementById('graph-data').textContent);
  var canvas = document.getElementById('canvas');
  var ctx = canvas.getContext('2d');
  var sidebarDetails = document.getElementById('details');
  var statsEl = document.getElementById('stats');
  var legendEl = document.getElementById('legend');
  var searchEl = document.getElementById('search');
  var nodes = data.nodes || [];
  var edges = data.edges || [];
  var nodeById = {};
  var communityIndex = {};
  var palette = ['#58a6ff','#3fb950','#d29922','#f778ba','#a371f7','#39c5cf','#ff7b72','#bc8cff','#7ee787','#e3b341'];
  (data.communities || []).forEach(function (c, i) { communityIndex[c.id] = i; });
  nodes.forEach(function (n, i) {
    nodeById[n.id] = n;
    n.x = Math.cos((i / Math.max(1, nodes.length)) * Math.PI * 2) * (80 + (i % 7) * 18);
    n.y = Math.sin((i / Math.max(1, nodes.length)) * Math.PI * 2) * (80 + (i % 5) * 16);
    n.vx = 0; n.vy = 0;
    n.r = 4 + Math.min(10, Math.sqrt(n.degree || 1));
  });
  var degree = {};
  edges.forEach(function (e) { degree[e.source] = (degree[e.source] || 0) + 1; degree[e.target] = (degree[e.target] || 0) + 1; });
  nodes.forEach(function (n) { n.degree = degree[n.id] || 0; n.r = 4 + Math.min(10, Math.sqrt(n.degree)); });
  var links = edges.map(function (e) { return { source: nodeById[e.source], target: nodeById[e.target], edge: e }; }).filter(function (l) { return l.source && l.target; });
  var linkedIds = {};
  links.forEach(function (l) { linkedIds[l.source.id] = true; linkedIds[l.target.id] = true; });

  var view = { x: 0, y: 0, scale: 1 };
  var visibleNodes = nodes;
  var selected = null;
  var hovered = null;
  var showLabels = true;
  var draggingNode = null;
  var panning = false;
  var last = { x: 0, y: 0 };
  var width = 800, height = 600;
  function resize() {
    var dpr = window.devicePixelRatio || 1;
    width = canvas.clientWidth || 800;
    height = canvas.clientHeight || 600;
    canvas.width = Math.round(width * dpr);
    canvas.height = Math.round(height * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }
  function colorFor(n) {
    var idx = communityIndex[n.community] || 0;
    return palette[idx % palette.length];
  }
  function screen(n) {
    return { x: width / 2 + (n.x + view.x) * view.scale, y: height / 2 + (n.y + view.y) * view.scale };
  }
  function fit() {
    if (!nodes.length) return;
    var minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    nodes.forEach(function (n) { minX = Math.min(minX, n.x); minY = Math.min(minY, n.y); maxX = Math.max(maxX, n.x); maxY = Math.max(maxY, n.y); });
    var dx = Math.max(1, maxX - minX), dy = Math.max(1, maxY - minY);
    view.scale = Math.min(2, Math.max(0.2, Math.min((width - 80) / dx, (height - 80) / dy)));
    view.x = -(minX + maxX) / 2;
    view.y = -(minY + maxY) / 2;
  }
  function visibleSet() {
    var q = searchEl.value.trim().toLowerCase();
    if (!q) return null;
    var matches = {};
    nodes.forEach(function (n) {
      var hay = (n.label + ' ' + n.id + ' ' + (n.file || '') + ' ' + (n.kind || '')).toLowerCase();
      if (hay.indexOf(q) !== -1) {
        matches[n.id] = true;
        linkedIds[n.id] && edges.forEach(function (e) {
          if (e.source === n.id) matches[e.target] = true;
          if (e.target === n.id) matches[e.source] = true;
        });
      }
    });
    return matches;
  }
  function step() {
    var alpha = 0.08;
    for (var i = 0; i < nodes.length; i++) {
      var a = nodes[i];
      for (var j = i + 1; j < nodes.length; j++) {
        var b = nodes[j];
        var dx = a.x - b.x, dy = a.y - b.y;
        var dist2 = dx * dx + dy * dy + 0.01;
        if (dist2 < 25000) {
          var force = 600 / dist2;
          a.vx += dx * force; a.vy += dy * force;
          b.vx -= dx * force; b.vy -= dy * force;
        }
      }
    }
    links.forEach(function (l) {
      var dx = l.target.x - l.source.x, dy = l.target.y - l.source.y;
      var dist = Math.sqrt(dx * dx + dy * dy) + 0.01;
      var force = (dist - 90) * 0.004;
      l.source.vx += dx / dist * force; l.source.vy += dy / dist * force;
      l.target.vx -= dx / dist * force; l.target.vy -= dy / dist * force;
    });
    nodes.forEach(function (n) {
      n.vx += -n.x * 0.0015; n.vy += -n.y * 0.0015;
      n.vx *= 0.82; n.vy *= 0.82;
      n.x += n.vx * alpha * 4; n.y += n.vy * alpha * 4;
    });
  }
  function draw() {
    ctx.clearRect(0, 0, width, height);
    ctx.fillStyle = '#0d1117';
    ctx.fillRect(0, 0, width, height);
    var matches = visibleSet();
    var focus = selected || hovered;
    var focusSet = {};
    if (focus) {
      focusSet[focus.id] = true;
      edges.forEach(function (e) { if (e.source === focus.id) focusSet[e.target] = true; if (e.target === focus.id) focusSet[e.source] = true; });
    }
    links.forEach(function (l) {
      var show = true;
      if (matches && !(matches[l.source.id] && matches[l.target.id])) show = false;
      if (focusSet && !(focusSet[l.source.id] && focusSet[l.target.id])) show = false;
      if (!show) return;
      var p1 = screen(l.source), p2 = screen(l.target);
      ctx.strokeStyle = l.edge.relation === 'calls' ? 'rgba(88,166,255,0.45)' : 'rgba(139,148,158,0.35)';
      ctx.lineWidth = (selected && (l.source.id === selected.id || l.target.id === selected.id)) ? 2 : 1;
      ctx.beginPath(); ctx.moveTo(p1.x, p1.y); ctx.lineTo(p2.x, p2.y); ctx.stroke();
    });
    nodes.forEach(function (n) {
      if (matches && !matches[n.id] && n !== selected && n !== hovered) return;
      var p = screen(n);
      ctx.fillStyle = colorFor(n);
      ctx.globalAlpha = focusSet && !focusSet[n.id] && n !== focus ? 0.25 : 1;
      ctx.beginPath(); ctx.arc(p.x, p.y, Math.max(4, n.r * Math.min(1.5, view.scale)), 0, Math.PI * 2); ctx.fill();
      if (n === selected || n === hovered) {
        ctx.strokeStyle = '#e6edf3'; ctx.lineWidth = 2; ctx.stroke();
      }
      ctx.globalAlpha = 1;
      if (showLabels && (n === selected || n === hovered || n.degree >= 6 || (matches && matches[n.id]) || view.scale > 1.6)) {
        ctx.fillStyle = '#e6edf3';
        ctx.font = '11px system-ui, sans-serif';
        ctx.fillText((n.label || n.id).slice(0, 32), p.x + 7, p.y + 4);
      }
    });
  }
  function loop() { step(); draw(); requestAnimationFrame(loop); }
  function pick(evt) {
    var rect = canvas.getBoundingClientRect();
    var mx = evt.clientX - rect.left, my = evt.clientY - rect.top;
    for (var i = nodes.length - 1; i >= 0; i--) {
      var p = screen(nodes[i]);
      var r = Math.max(7, nodes[i].r * Math.min(1.5, view.scale)) + 4;
      if ((mx - p.x) * (mx - p.x) + (my - p.y) * (my - p.y) <= r * r) return nodes[i];
    }
    return null;
  }
  canvas.addEventListener('mousedown', function (evt) {
    var n = pick(evt);
    if (n) { draggingNode = n; selected = n; showDetails(n); }
    else { panning = true; last = { x: evt.clientX, y: evt.clientY }; }
  });
  window.addEventListener('mouseup', function () { draggingNode = null; panning = false; });
  window.addEventListener('mousemove', function (evt) {
    if (draggingNode) {
      draggingNode.x += evt.movementX / view.scale;
      draggingNode.y += evt.movementY / view.scale;
      draggingNode.vx = 0; draggingNode.vy = 0;
    } else if (panning) {
      view.x += (evt.clientX - last.x) / view.scale;
      view.y += (evt.clientY - last.y) / view.scale;
      last = { x: evt.clientX, y: evt.clientY };
    } else {
      hovered = pick(evt);
    }
  });
  canvas.addEventListener('wheel', function (evt) {
    evt.preventDefault();
    var factor = evt.deltaY < 0 ? 1.12 : 0.89;
    view.scale = Math.max(0.1, Math.min(5, view.scale * factor));
  }, { passive: false });
  function showDetails(n) {
    if (!n) { sidebarDetails.textContent = 'Click a node to inspect it.'; return; }
    var lines = [n.label || n.id, 'id: ' + n.id, 'kind: ' + (n.kind || ''), 'file: ' + (n.file || '') + (n.line ? ':' + n.line : ''), 'community: ' + (n.community || '')];
    var out = [], inc = [];
    edges.forEach(function (e) { if (e.source === n.id) out.push('-> ' + ((nodeById[e.target] && nodeById[e.target].label) || e.target) + ' [' + e.relation + ' ' + (e.confidence || '') + ']'); if (e.target === n.id) inc.push('<- ' + ((nodeById[e.source] && nodeById[e.source].label) || e.source) + ' [' + e.relation + ' ' + (e.confidence || '') + ']'); });
    if (out.length) lines.push('', 'Outgoing:', out.slice(0, 30).join('\n'));
    if (inc.length) lines.push('', 'Incoming:', inc.slice(0, 30).join('\n'));
    sidebarDetails.textContent = lines.join('\n');
  }
  document.getElementById('fit').addEventListener('click', fit);
  document.getElementById('reset').addEventListener('click', function () {
    selected = null; hovered = null; searchEl.value = ''; view = { x: 0, y: 0, scale: 1 };
    nodes.forEach(function (n, i) { n.x = Math.cos((i / Math.max(1, nodes.length)) * Math.PI * 2) * (80 + (i % 7) * 18); n.y = Math.sin((i / Math.max(1, nodes.length)) * Math.PI * 2) * (80 + (i % 5) * 16); n.vx = 0; n.vy = 0; });
    sidebarDetails.textContent = 'Click a node to inspect it.';
  });
  document.getElementById('toggleLabels').addEventListener('click', function () { showLabels = !showLabels; });
  searchEl.addEventListener('input', function () { if (searchEl.value.trim()) fit(); });

  statsEl.textContent = data.stats.files + ' files, ' + data.stats.nodes + ' nodes, ' + data.stats.edges + ' edges, ' + data.stats.communities + ' communities';
  (data.communities || []).forEach(function (c) {
    var row = document.createElement('div');
    var sw = document.createElement('span'); sw.className = 'swatch'; sw.style.background = palette[(communityIndex[c.id] || 0) % palette.length];
    row.appendChild(sw); row.appendChild(document.createTextNode(c.label + ' (' + c.size + ')'));
    legendEl.appendChild(row);
  });
  resize(); fit(); requestAnimationFrame(loop);
  window.addEventListener('resize', function () { resize(); fit(); });
})();
</script>
</body>
</html>
`
	return strings.Replace(tpl, "__GRAPH_JSON__", string(data), 1)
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
