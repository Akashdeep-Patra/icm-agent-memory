package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
)

const devVersion = "0.0.0-dev"

// version is set at build time with -ldflags "-X main.version=...".
var version = devVersion

// resolveVersion uses the stamped version first, then the module version from
// `go install ...@version`, and finally the development version.
func resolveVersion(stamped, buildVersion string) string {
	if stamped != devVersion {
		return stamped
	}
	if buildVersion == "" || buildVersion == "(devel)" {
		return devVersion
	}
	// Go can stamp a local VCS build with a 0.0.0-<timestamp>-<hash>
	// pseudo-version when no release tag matches. It is a development build,
	// not a release older than the minimum CLI version.
	clean := strings.TrimPrefix(buildVersion, "v")
	if strings.HasPrefix(clean, "0.0.0-") {
		return devVersion
	}
	return clean
}

func effectiveVersion() string {
	buildVersion := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		buildVersion = info.Main.Version
	}
	return resolveVersion(version, buildVersion)
}

func (a *app) usage() {
	fmt.Fprintf(a.stdout, `icm - self-contained agent memory (ICM folders + lessons + cleanup)

Usage: icm <command> [args]

Commands:
  init [--harness auto|claude|cursor|codex|gemini|vscode|agents] [--force]
                              Set up ICM folders, rule files, and lessons file in this repo
  guide                       Run the ICM workflow (read folders, save lessons, clean)
  remember [--pin] [--global] [--kind K] [--topic T] "<text>" [stage]
                              Save a lesson to project memory (or global memory with --global)
  recall ["query" | --query Q] [--limit N] [--budget N] [--scope S] [--kind K] [--json]
                              Show saved lessons, or rank relevant lessons for a query
  memory <command>            List, edit, pin, archive, link, review, and check memory (no argument shows help)
  handoff <command>           Create, list, claim, update, and close handoffs (no argument shows help)
  skills <command>            Read-only skill inventory, diff, and explicit copy (no argument shows help)
  knowledge                   Show memory grouped by topic
  ai <command>                Opt-in AI summaries and memory proposals (no argument shows help)
  capture --client C --transcript FILE
                              Queue one transcript for the AI pipeline and exit (used by hooks)
  summarize <file>            Summarize a transcript with the chosen AI provider
  ui [--port 8765] [--no-open] Workspace UI on 127.0.0.1 (memory, graph, handoffs, stages, skills, sessions)
  mcp                         Run an optional local MCP server on stdin/stdout (no network)
  clean [--yes]              Remove artifacts selected by cleanup.patterns (defaults: %s; empty dirs); custom patterns need --yes
  status                      Show project, harness, built-in graph, and lesson state
  doctor [--fix] [--json] [--strict]
                              Check guardrails, memory/graph health, and repair safe issues
  metrics [--json] [--export PATH]
                              Show local value metrics; export aggregate JSON with no code or lesson text
  detect                      Print the detected agent harness (claude, cursor, codex, gemini, vscode, unknown)
  session [--query Q]         Session start: detect harness, show rule file, health notice, and lessons
  connect [harness]           Connect this repo to a harness (auto, claude, cursor, codex, gemini, vscode, agents)
  graph <command>             Build, query, cluster, and export the built-in knowledge graph
  auto run|status|enable|disable
                              Automatic lesson capture and safe cleanup from config
  check-update [--json]       Check GitHub Releases for a newer stable CLI release
  hook install|uninstall      Manage managed git hooks for automatic memory and cleanup
  version                     Print the icm version
  help                        Show this help

Run 'icm graph help' for graph commands and visualization exports.
`, strings.Join(defaultCleanupPatterns, ", "))
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	return newApp().run(args)
}

func (a *app) run(args []string) int {
	if len(args) == 0 {
		a.usage()
		return 0
	}
	cmd := args[0]
	rest := args[1:]

	cwd, err := a.getwd()
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	root := a.resolveRoot(cwd)

	switch cmd {
	case "help", "-h", "--help":
		a.usage()
		return 0
	case "version", "--version":
		fmt.Fprintf(a.stdout, "icm %s\n", effectiveVersion())
		return 0
	case "init":
		return a.cmdInit(cwd, rest)
	case "guide":
		return a.cmdGuide(root)
	case "remember":
		return a.cmdRemember(root, rest)
	case "recall":
		return a.cmdRecall(root, rest...)
	case "memory":
		return a.cmdMemory(root, rest)
	case "handoff":
		return a.cmdHandoff(root, rest)
	case "skills":
		return a.cmdSkills(root, rest)
	case "knowledge":
		return a.cmdKnowledge(root, rest)
	case "ai":
		return a.cmdAI(root, rest)
	case "capture":
		return a.cmdICMCapture(root, rest)
	case "summarize":
		return a.cmdSummarize(root, rest)
	case "ui", "serve":
		return a.cmdUI(root, rest)
	case "mcp":
		return a.cmdMCP(root, rest)
	case "clean":
		return a.cmdClean(root, rest...)
	case "status":
		return a.cmdStatus(root)
	case "doctor":
		return a.cmdDoctor(root, rest...)
	case "metrics":
		return a.cmdMetrics(root, rest)
	case "detect":
		fmt.Fprintln(a.stdout, a.detectHarnessRuntime())
		return 0
	case "session":
		return a.cmdSession(root, rest...)
	case "connect":
		return a.cmdConnect(root, rest, false)
	case "graph":
		return a.cmdGraph(root, rest)
	case "hook":
		return a.cmdHook(root, rest)
	case "auto":
		return a.cmdAuto(root, rest)
	case "check-update":
		return a.cmdCheckUpdate(rest)
	default:
		fmt.Fprintf(a.stderr, "error: unknown command: %s\n", cmd)
		a.usage()
		return 2
	}
}

// resolveRoot walks up from start to find the directory that holds the icm/
// folder. If none is found, it returns start.
func resolveRoot(start string) string {
	return resolveRootFS(osFS{}, start)
}

func resolveRootFS(fs fileSystem, start string) string {
	dir := start
	for {
		if info, err := fs.Stat(filepath.Join(dir, "icm")); err == nil && info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return start
		}
		dir = parent
	}
}

func (a *app) resolveRoot(start string) string {
	return resolveRootFS(a.fs, start)
}
