package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

const metricsRelPath = "graphify-out/metrics.json"

type metricsQueries struct {
	Total        int `json:"total"`
	Matched      int `json:"matched"`
	Nodes        int `json:"nodes"`
	ApproxTokens int `json:"approx_tokens"`
}

type metricsRecall struct {
	Total        int `json:"total"`
	Query        int `json:"query"`
	Lessons      int `json:"lessons"`
	ApproxTokens int `json:"approx_tokens"`
}

type metricsData struct {
	Version      int            `json:"version"`
	FirstSeen    string         `json:"first_seen,omitempty"`
	UpdatedAt    string         `json:"updated_at,omitempty"`
	Commands     map[string]int `json:"commands,omitempty"`
	Days         map[string]int `json:"days,omitempty"`
	Queries      metricsQueries `json:"queries"`
	Recall       metricsRecall  `json:"recall"`
	Remember     map[string]int `json:"remember,omitempty"`
	GraphUpdates int            `json:"graph_updates,omitempty"`
	MCPClients   map[string]int `json:"mcp_clients,omitempty"`
}

func metricsPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(metricsRelPath))
}

func (a *app) metricsDisabled() bool {
	if a.getenv == nil {
		return true
	}
	return a.getenv("ICM_NO_METRICS") == "1"
}

func (a *app) updateMetrics(root string, mutate func(*metricsData)) {
	if a.metricsDisabled() || root == "" {
		return
	}
	p := metricsPath(root)
	var d metricsData
	if data, err := a.fs.ReadFile(p); err == nil {
		_ = json.Unmarshal(data, &d)
	}
	if d.Version == 0 {
		d.Version = 1
	}
	if d.Commands == nil {
		d.Commands = map[string]int{}
	}
	if d.Days == nil {
		d.Days = map[string]int{}
	}
	if d.Remember == nil {
		d.Remember = map[string]int{}
	}
	if d.MCPClients == nil {
		d.MCPClients = map[string]int{}
	}
	now := a.now().UTC()
	if d.FirstSeen == "" {
		d.FirstSeen = now.Format("2006-01-02T15:04:05Z")
	}
	d.UpdatedAt = now.Format("2006-01-02T15:04:05Z")
	d.Days[now.Format("2006-01-02")]++
	mutate(&d)
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return
	}
	data = append(data, '\n')
	_ = a.writeFileAtomic(p, data, 0o644)
}

func (a *app) recordCommand(root, name string) {
	a.updateMetrics(root, func(d *metricsData) {
		d.Commands[name]++
	})
}

func (a *app) recordQueryMetric(root string, matched bool, nodes, tokens int) {
	a.updateMetrics(root, func(d *metricsData) {
		d.Commands["graph_query"]++
		d.Queries.Total++
		if matched {
			d.Queries.Matched++
		}
		d.Queries.Nodes += nodes
		d.Queries.ApproxTokens += tokens
	})
}

func (a *app) recordRecallMetric(root string, lessons, tokens int, query bool) {
	a.updateMetrics(root, func(d *metricsData) {
		d.Recall.Total++
		if query {
			d.Recall.Query++
		}
		d.Recall.Lessons += lessons
		d.Recall.ApproxTokens += tokens
	})
}

func (a *app) recordRememberMetric(root, source string) {
	a.updateMetrics(root, func(d *metricsData) {
		d.Remember[source]++
	})
}

func (a *app) recordMCPClient(root, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if len(name) > 64 {
		name = name[:64]
	}
	a.updateMetrics(root, func(d *metricsData) {
		d.MCPClients[name]++
	})
}

func (a *app) recordGraphUpdateMetric(root string, files, nodes, edges int) {
	a.updateMetrics(root, func(d *metricsData) {
		d.Commands["graph_update"]++
		d.GraphUpdates++
	})
}

type metricsReport struct {
	Version     int            `json:"version"`
	LocalOnly   bool           `json:"local_only"`
	GeneratedAt string         `json:"generated_at"`
	Usage       map[string]any `json:"usage"`
	Value       map[string]any `json:"value"`
	Memory      map[string]any `json:"memory"`
	Graph       map[string]any `json:"graph"`
	Audit       map[string]any `json:"audit"`
	Health      map[string]any `json:"health"`
}

func (a *app) buildMetricsReport(root string) metricsReport {
	var d metricsData
	if data, err := a.fs.ReadFile(metricsPath(root)); err == nil {
		_ = json.Unmarshal(data, &d)
	}
	if d.Commands == nil {
		d.Commands = map[string]int{}
	}
	if d.Days == nil {
		d.Days = map[string]int{}
	}
	if d.Remember == nil {
		d.Remember = map[string]int{}
	}
	if d.MCPClients == nil {
		d.MCPClients = map[string]int{}
	}
	health := a.buildHealthReport(root)

	autoRuns, autoSaved, autoRemoved := 0, 0, 0
	if data, err := a.fs.ReadFile(filepath.Join(root, "graphify-out", "auto", "audit.log")); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var entry struct {
				Saved   []string `json:"saved"`
				Removed []string `json:"removed"`
			}
			if json.Unmarshal([]byte(line), &entry) == nil {
				autoRuns++
				autoSaved += len(entry.Saved)
				autoRemoved += len(entry.Removed)
			}
		}
	}
	mcpRememberSaves := 0
	if data, err := a.fs.ReadFile(filepath.Join(root, "graphify-out", "mcp", "audit.log")); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "event=remember") {
				mcpRememberSaves++
			}
		}
	}

	hitRate := 0.0
	avgNodes := 0.0
	avgQueryTokens := 0.0
	if d.Queries.Total > 0 {
		hitRate = float64(d.Queries.Matched) / float64(d.Queries.Total)
		avgNodes = float64(d.Queries.Nodes) / float64(d.Queries.Total)
		avgQueryTokens = float64(d.Queries.ApproxTokens) / float64(d.Queries.Total)
	}
	avgRecallTokens := 0.0
	avgRecallLessons := 0.0
	if d.Recall.Total > 0 {
		avgRecallTokens = float64(d.Recall.ApproxTokens) / float64(d.Recall.Total)
		avgRecallLessons = float64(d.Recall.Lessons) / float64(d.Recall.Total)
	}

	report := metricsReport{
		Version:     1,
		LocalOnly:   true,
		GeneratedAt: a.now().UTC().Format("2006-01-02T15:04:05Z"),
		Usage: map[string]any{
			"active_days":   len(d.Days),
			"first_seen":    d.FirstSeen,
			"last_active":   d.UpdatedAt,
			"commands":      d.Commands,
			"mcp_clients":   d.MCPClients,
			"graph_updates": d.GraphUpdates,
		},
		Value: map[string]any{
			"query_total":            d.Queries.Total,
			"query_matched":          d.Queries.Matched,
			"query_hit_rate":         roundMetric(hitRate),
			"avg_nodes_per_query":    roundMetric(avgNodes),
			"avg_tokens_per_query":   roundMetric(avgQueryTokens),
			"recall_total":           d.Recall.Total,
			"recall_with_query":      d.Recall.Query,
			"avg_lessons_per_recall": roundMetric(avgRecallLessons),
			"avg_tokens_per_recall":  roundMetric(avgRecallTokens),
		},
		Memory: map[string]any{
			"exists":               health.Memory.Exists,
			"lessons":              health.Memory.Lessons,
			"pinned":               health.Memory.Pinned,
			"low_signal":           health.Memory.LowSignal,
			"latest_at":            health.Memory.LatestAt,
			"days_since_latest":    health.Memory.DaysSinceLatest,
			"commits_since_latest": health.Memory.CommitsSinceLatestLesson,
			"stale":                health.Memory.Stale,
			"stage_files":          health.Memory.StageFiles,
			"stage_templates":      health.Memory.StageTemplates,
			"remember":             d.Remember,
		},
		Graph: map[string]any{
			"exists":         health.Graph.Exists,
			"valid":          health.Graph.Valid,
			"nodes":          health.Graph.Nodes,
			"edges":          health.Graph.Edges,
			"communities":    health.Graph.Communities,
			"stale":          health.Graph.Stale,
			"commits_behind": health.Graph.CommitsBehind,
			"ignored_nodes":  health.Graph.IgnoredNodes,
			"ignored_edges":  health.Graph.IgnoredEdges,
		},
		Audit: map[string]any{
			"auto_runs":          autoRuns,
			"auto_saved":         autoSaved,
			"auto_removed":       autoRemoved,
			"mcp_remember_saves": mcpRememberSaves,
		},
		Health: map[string]any{
			"status":   health.Status,
			"warnings": health.Warnings,
			"errors":   health.Errors,
			"issues":   health.Issues,
		},
	}
	return report
}

func roundMetric(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func (a *app) cmdMetrics(root string, args []string) int {
	jsonOut := false
	exportPath := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			jsonOut = true
		case arg == "--export" && i+1 < len(args):
			exportPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--export="):
			exportPath = strings.TrimPrefix(arg, "--export=")
		case arg == "--help" || arg == "-h":
			fmt.Fprintln(a.stdout, "usage: icm metrics [--json] [--export PATH]")
			fmt.Fprintln(a.stdout, "Local usage and value metrics. Export contains aggregate counts only: no code, paths, query text, or lesson text.")
			return 0
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			fmt.Fprintln(a.stderr, "usage: icm metrics [--json] [--export PATH]")
			return 2
		}
	}
	report := a.buildMetricsReport(root)
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	data = append(data, '\n')
	if exportPath != "" {
		target := graphAbs(root, exportPath)
		if err := a.writeFileAtomic(target, data, 0o644); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if !jsonOut {
			fmt.Fprintf(a.stdout, "Exported aggregate metrics to %s\n", target)
		}
	}
	if jsonOut {
		fmt.Fprint(a.stdout, string(data))
		return 0
	}
	usage := report.Usage
	value := report.Value
	mem := report.Memory
	graph := report.Graph
	audit := report.Audit
	health := report.Health
	fmt.Fprintln(a.stdout, "icm metrics (local only; no network; no code or lesson text)")
	fmt.Fprintf(a.stdout, "usage: active_days=%v commands=%v mcp_clients=%v\n", usage["active_days"], usage["commands"], usage["mcp_clients"])
	fmt.Fprintf(a.stdout, "value: query_hit_rate=%v avg_nodes=%v avg_tokens=%v recall_tokens=%v\n", value["query_hit_rate"], value["avg_nodes_per_query"], value["avg_tokens_per_query"], value["avg_tokens_per_recall"])
	fmt.Fprintf(a.stdout, "memory: lessons=%v pinned=%v low_signal=%v stale=%v latest=%v\n", mem["lessons"], mem["pinned"], mem["low_signal"], mem["stale"], mem["latest_at"])
	fmt.Fprintf(a.stdout, "graph: exists=%v nodes=%v edges=%v stale=%v ignored_nodes=%v ignored_edges=%v\n", graph["exists"], graph["nodes"], graph["edges"], graph["stale"], graph["ignored_nodes"], graph["ignored_edges"])
	fmt.Fprintf(a.stdout, "audit: auto_runs=%v auto_saved=%v removed=%v mcp_remember_saves=%v\n", audit["auto_runs"], audit["auto_saved"], audit["auto_removed"], audit["mcp_remember_saves"])
	fmt.Fprintf(a.stdout, "health: status=%v warnings=%v errors=%v\n", health["status"], health["warnings"], health["errors"])
	return 0
}
