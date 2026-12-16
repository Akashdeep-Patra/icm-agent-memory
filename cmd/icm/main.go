package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.0.0-dev"

func usage() {
	fmt.Print(`icm - self-contained agent memory (ICM folders + lessons + cleanup)

Usage: icm <command> [args]

Commands:
  init [--harness auto|claude|cursor|codex|gemini|agents]
                              Set up ICM folders, rule files, and lessons file in this repo
  guide                       Run the ICM workflow (read folders, save lessons, clean)
  remember "<text>" [stage]   Save a lesson to graphify-out/memory/LESSONS.md
  recall                      Show saved lessons
  clean                       Remove stale artifacts (__pycache__, *.pyc, *.pyo, *.bak, .DS_Store, empty dirs)
  status                      Show project, harness, Graphify, and lesson state
  doctor                      Check guardrails and prerequisites
  detect                      Print the detected agent harness (claude, cursor, codex, gemini, unknown)
  session                     Session start: detect harness, show rule file, print saved lessons
  connect [harness]           Connect this repo to a harness (auto, claude, cursor, codex, gemini, agents)
  hook install|uninstall      Manage the optional git post-commit cleanup hook
  version                     Print the icm version
  help                        Show this help
`)
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 0
	}
	cmd := args[0]
	rest := args[1:]

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	root := resolveRoot(cwd)

	switch cmd {
	case "help", "-h", "--help":
		usage()
		return 0
	case "version", "--version":
		fmt.Printf("icm %s\n", version)
		return 0
	case "init":
		return cmdInit(cwd, rest)
	case "guide":
		return cmdGuide(root)
	case "remember":
		return cmdRemember(root, rest)
	case "recall":
		return cmdRecall(root)
	case "clean":
		return cmdClean(root)
	case "status":
		return cmdStatus(root)
	case "doctor":
		return cmdDoctor(root)
	case "detect":
		fmt.Println(detectHarnessRuntime())
		return 0
	case "session":
		return cmdSession(root)
	case "connect":
		return cmdConnect(root, rest, false)
	case "hook":
		return cmdHook(root, rest)
	default:
		fmt.Fprintf(os.Stderr, "error: unknown command: %s\n", cmd)
		usage()
		return 2
	}
}

// resolveRoot walks up from start to find the directory that holds the icm/
// folder. If none is found, it returns start.
func resolveRoot(start string) string {
	dir := start
	for {
		if info, err := os.Stat(filepath.Join(dir, "icm")); err == nil && info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return start
		}
		dir = parent
	}
}
