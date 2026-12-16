package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	icmassets "github.com/Akashdeep-Patra/icm-agent-memory"
)

var embeddedFS = icmassets.FS

const cursorRulePath = ".cursor/rules/icm-agent-memory.mdc"

// detectFromEnv checks common environment hints for agent harnesses.
func detectFromEnv(getenv func(string) string) string {
	if getenv("CLAUDECODE") != "" || getenv("CLAUDE_CODE_ENTRYPOINT") != "" || getenv("CLAUDE_CODE") != "" {
		return "claude"
	}
	if getenv("CURSOR_TRACE_ID") != "" || getenv("CURSOR_AGENT") != "" || strings.EqualFold(getenv("TERM_PROGRAM"), "cursor") {
		return "cursor"
	}
	if getenv("CODEX_HOME") != "" || getenv("CODEX_SANDBOX") != "" || getenv("CODEX_THREAD_ID") != "" || getenv("CODEX_MANAGED_BY_NPM") != "" {
		return "codex"
	}
	if getenv("GEMINI_CLI") != "" || getenv("GEMINI_CLI_VERSION") != "" || getenv("GCLI_SESSION_ID") != "" {
		return "gemini"
	}
	return ""
}

func detectProcessHint() string {
	pid := os.Getppid()
	for i := 0; i < 5 && pid > 1; i++ {
		name := processName(pid)
		lower := strings.ToLower(name)
		for _, h := range []string{"claude", "cursor", "codex", "gemini"} {
			if strings.Contains(lower, h) {
				return h
			}
		}
		next := parentPID(pid)
		if next <= 1 || next == pid {
			break
		}
		pid = next
	}
	return ""
}

func processName(pid int) string {
	if runtime.GOOS == "windows" {
		out, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH").Output()
		if err != nil {
			return ""
		}
		line := strings.TrimSpace(string(out))
		if line == "" || strings.HasPrefix(line, "INFO:") {
			return ""
		}
		fields := strings.Split(line, ",")
		if len(fields) > 0 {
			return strings.Trim(fields[0], "\"")
		}
		return ""
	}
	out, err := exec.Command("ps", "-o", "comm=", "-p", fmt.Sprintf("%d", pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func parentPID(pid int) int {
	if runtime.GOOS == "windows" {
		return 0
	}
	out, err := exec.Command("ps", "-o", "ppid=", "-p", fmt.Sprintf("%d", pid)).Output()
	if err != nil {
		return 0
	}
	var ppid int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &ppid); err != nil {
		return 0
	}
	return ppid
}

// detectHarnessRuntime checks environment variables first, then parent process names.
func detectHarnessRuntime() string {
	if h := detectFromEnv(os.Getenv); h != "" {
		return h
	}
	if h := detectProcessHint(); h != "" {
		return h
	}
	return "unknown"
}

func ruleFileFor(harness string) string {
	switch harness {
	case "claude":
		return "CLAUDE.md"
	case "gemini":
		return "GEMINI.md"
	case "cursor":
		return cursorRulePath
	default:
		return "AGENTS.md"
	}
}

func embeddedAsset(path string) ([]byte, error) {
	return embeddedFS.ReadFile(path)
}

func writeIfMissing(path string, data []byte, mode os.FileMode) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		return false, err
	}
	return true, nil
}

func ensureRuleFile(root, rel, asset string) (bool, error) {
	data, err := embeddedAsset(asset)
	if err != nil {
		return false, fmt.Errorf("embedded asset %s missing: %w", asset, err)
	}
	return writeIfMissing(filepath.Join(root, filepath.FromSlash(rel)), data, 0o644)
}

func ensureRuleFiles(root string) ([]string, error) {
	var created []string
	files := []struct{ rel, asset string }{
		{"AGENTS.md", "AGENTS.md"},
		{"CLAUDE.md", "CLAUDE.md"},
		{"GEMINI.md", "GEMINI.md"},
		{"SKILL.md", "SKILL.md"},
		{"HARNESSES.md", "HARNESSES.md"},
		{cursorRulePath, cursorRulePath},
	}
	for _, f := range files {
		ok, err := ensureRuleFile(root, f.rel, f.asset)
		if err != nil {
			return created, err
		}
		if ok {
			created = append(created, f.rel)
		}
	}
	return created, nil
}

var icmFolders = []struct {
	name, title, asset string
}{
	{"01-problem", "Problem", "icm/01-problem/CONTEXT.md"},
	{"02-planning", "Planning", "icm/02-planning/CONTEXT.md"},
	{"03-implementation", "Implementation", "icm/03-implementation/CONTEXT.md"},
	{"04-testing", "Testing", "icm/04-testing/CONTEXT.md"},
	{"05-reflection", "Reflection", "icm/05-reflection/CONTEXT.md"},
}

func cmdInit(root string, args []string) int {
	harness := "auto"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--harness" && i+1 < len(args):
			harness = args[i+1]
			i++
		case strings.HasPrefix(a, "--harness="):
			harness = strings.TrimPrefix(a, "--harness=")
		default:
			fmt.Fprintf(os.Stderr, "error: unknown argument: %s\n", a)
			fmt.Fprintln(os.Stderr, "usage: icm init [--harness auto|claude|cursor|codex|gemini|agents]")
			return 2
		}
	}

	var created []string
	for _, f := range icmFolders {
		data, err := embeddedAsset(f.asset)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		ok, err := writeIfMissing(filepath.Join(root, "icm", f.name, "CONTEXT.md"), data, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if ok {
			created = append(created, filepath.ToSlash(filepath.Join("icm", f.name, "CONTEXT.md")))
		}
	}

	lessons := lessonsPath(root)
	ok, err := writeIfMissing(lessons, []byte("# Lessons Learned\n\nAuto-created by icm init. Agent saves lessons here automatically.\n"), 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if ok {
		created = append(created, "graphify-out/memory/LESSONS.md")
	}

	ruleCreated, err := ensureRuleFiles(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	created = append(created, ruleCreated...)

	fmt.Println("Initialized icm-agent-memory in", root)
	if len(created) == 0 {
		fmt.Println("  All files already exist. Nothing overwritten.")
	} else {
		fmt.Println("  Created:")
		for _, c := range created {
			fmt.Println("   -", c)
		}
	}

	target := harness
	if target == "auto" {
		target = detectHarnessRuntime()
		if target == "unknown" {
			target = "agents"
		}
	}
	if code := connectHarness(root, target, true); code != 0 {
		return code
	}
	fmt.Println("Next: run 'icm doctor', then 'icm session' in your agent.")
	return 0
}

func cmdConnect(root string, args []string, fromInit bool) int {
	target := "auto"
	if len(args) > 0 {
		target = args[0]
	}
	if target == "auto" {
		target = detectHarnessRuntime()
		if target == "unknown" {
			target = "agents"
		}
	}
	return connectHarness(root, target, fromInit)
}

func connectHarness(root, target string, fromInit bool) int {
	switch target {
	case "claude":
		if _, err := ensureRuleFile(root, "CLAUDE.md", "CLAUDE.md"); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		claudeDir := filepath.Join(home, ".claude")
		if fromInit {
			if st, err := os.Stat(claudeDir); err != nil || !st.IsDir() {
				fmt.Println("connected: claude")
				fmt.Printf("  project rules: %s\n", filepath.Join(root, "CLAUDE.md"))
				fmt.Println("  ~/.claude not found - skipped Claude skill copy (project CLAUDE.md still applies)")
				return 0
			}
		}
		data, err := embeddedAsset("SKILL.md")
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		dest := filepath.Join(claudeDir, "skills", "icm-guide", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("connected: claude")
		fmt.Printf("  project rules: %s\n", filepath.Join(root, "CLAUDE.md"))
		fmt.Printf("  skill: %s\n", dest)
		return 0
	case "cursor":
		if _, err := ensureRuleFile(root, cursorRulePath, cursorRulePath); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if _, err := ensureRuleFile(root, "AGENTS.md", "AGENTS.md"); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("connected: cursor")
		fmt.Printf("  project rule: %s\n", filepath.Join(root, filepath.FromSlash(cursorRulePath)))
		fmt.Printf("  also present: %s\n", filepath.Join(root, "AGENTS.md"))
		return 0
	case "codex", "agents":
		if _, err := ensureRuleFile(root, "AGENTS.md", "AGENTS.md"); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("connected:", target)
		fmt.Printf("  project rule: %s\n", filepath.Join(root, "AGENTS.md"))
		return 0
	case "gemini":
		if _, err := ensureRuleFile(root, "GEMINI.md", "GEMINI.md"); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("connected: gemini")
		fmt.Printf("  project rule: %s\n", filepath.Join(root, "GEMINI.md"))
		return 0
	default:
		fmt.Fprintf(os.Stderr, "error: unknown harness: %s\n", target)
		fmt.Fprintln(os.Stderr, "usage: icm connect [auto|claude|cursor|codex|gemini|agents]")
		return 2
	}
}

func cmdSession(root string) int {
	harness := detectHarnessRuntime()
	fmt.Println("=== icm session ===")
	fmt.Printf("harness: %s\n", harness)
	fmt.Printf("rule file: %s\n", ruleFileFor(harness))
	fmt.Println()
	fmt.Println("--- saved lessons ---")
	data, err := os.ReadFile(lessonsPath(root))
	if err != nil {
		fmt.Println("(no lessons yet)")
	} else {
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		start := 0
		if len(lines) > 30 {
			start = len(lines) - 30
		}
		for _, l := range lines[start:] {
			fmt.Println(l)
		}
	}
	fmt.Println()
	fmt.Println("--- ICM stages ---")
	for _, f := range icmFolders {
		if _, err := os.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err == nil {
			fmt.Printf("  %s/CONTEXT.md\n", f.name)
		}
	}
	fmt.Println()
	fmt.Println("--- next steps ---")
	fmt.Println("  icm guide                        # run the workflow")
	fmt.Println("  icm remember \"text\" <stage>      # save a lesson")
	fmt.Println("  icm clean                        # clean stale artifacts")
	return 0
}

func cmdStatus(root string) int {
	fmt.Printf("project: %s\n", root)
	fmt.Printf("harness: %s\n", detectHarnessRuntime())
	fmt.Printf("icm: %s\n", version)
	if p, err := exec.LookPath("graphify"); err == nil {
		fmt.Printf("graphify: installed (%s)\n", p)
	} else {
		fmt.Println("graphify: not installed (local fallback is active)")
	}
	if data, err := os.ReadFile(lessonsPath(root)); err == nil {
		count := 0
		for _, l := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(l, "- [") {
				count++
			}
		}
		fmt.Printf("lessons file: %s (%d lessons)\n", lessonsPath(root), count)
	} else {
		fmt.Println("lessons file: not created yet (run 'icm init')")
	}
	return 0
}
