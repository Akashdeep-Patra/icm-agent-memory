package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	icmassets "github.com/Akashdeep-Patra/icm-agent-memory"
)

var embeddedFS = icmassets.FS

const cursorRulePath = ".cursor/rules/icm-agent-memory.mdc"
const copilotInstructionsPath = ".github/copilot-instructions.md"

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
	if strings.EqualFold(getenv("TERM_PROGRAM"), "vscode") || getenv("VSCODE_PID") != "" || getenv("VSCODE_IPC_HOOK") != "" || getenv("VSCODE_IPC_HOOK_CLI") != "" || getenv("VSCODE_CWD") != "" {
		return "vscode"
	}
	if getenv("FREEBUFF_DESKTOP_STATE_PATH") != "" || getenv("FREEBUFF_APP_VERSION") != "" || getenv("CODEBUFF_WASM_DIR") != "" || strings.Contains(strings.ToLower(getenv("__CFBundleIdentifier")), "freebuff") {
		return "agents"
	}
	return ""
}

func (a *app) detectProcessHint() string {
	pid := a.getppid()
	for i := 0; i < 5 && pid > 1; i++ {
		name := a.processName(pid)
		lower := strings.ToLower(name)
		for _, h := range []string{"claude", "cursor", "codex", "gemini"} {
			if strings.Contains(lower, h) {
				return h
			}
		}
		if isVSCodeProcess(name) {
			return "vscode"
		}
		if strings.Contains(lower, "freebuff") || strings.Contains(lower, "codebuff") {
			return "agents"
		}
		next := a.parentPID(pid)
		if next <= 1 || next == pid {
			break
		}
		pid = next
	}
	return ""
}

// isVSCodeProcess matches the VS Code (and VS Code Insiders) app and helper
// processes. It avoids bare "code" substring matches such as "opencode".
func isVSCodeProcess(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if strings.Contains(lower, "visual studio code") || strings.Contains(lower, "code helper") {
		return true
	}
	base := filepath.Base(strings.ReplaceAll(lower, "\\", "/"))
	base = strings.TrimSuffix(base, ".exe")
	return base == "code" || base == "code-insiders" || base == "code - insiders"
}

func (a *app) processName(pid int) string {
	if a.goos == "windows" {
		out, err := a.runOutput("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH")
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
	out, err := a.runOutput("ps", "-o", "comm=", "-p", fmt.Sprintf("%d", pid))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (a *app) parentPID(pid int) int {
	if a.goos == "windows" {
		return 0
	}
	out, err := a.runOutput("ps", "-o", "ppid=", "-p", fmt.Sprintf("%d", pid))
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
func (a *app) detectHarnessRuntime() string {
	if h := detectFromEnv(a.getenv); h != "" {
		return h
	}
	if h := a.detectProcessHint(); h != "" {
		return h
	}
	return "unknown"
}

func ruleFileFor(harness string) string {
	if rule := registryPrimaryRule(harness); rule != "" {
		return rule
	}
	switch harness {
	case "claude":
		return "CLAUDE.md"
	case "gemini":
		return "GEMINI.md"
	case "cursor":
		return cursorRulePath
	case "vscode":
		return copilotInstructionsPath
	default:
		return "AGENTS.md"
	}
}

func embeddedAsset(path string) ([]byte, error) {
	return embeddedFS.ReadFile(path)
}

func (a *app) writeIfMissing(path string, data []byte, mode os.FileMode) (bool, error) {
	if _, err := a.fs.Stat(path); err == nil {
		return false, nil
	}
	if err := a.fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := a.fs.WriteFile(path, data, mode); err != nil {
		return false, err
	}
	return true, nil
}

func (a *app) ensureRuleFile(root, rel, asset string) (bool, error) {
	data, err := embeddedAsset(asset)
	if err != nil {
		return false, fmt.Errorf("embedded asset %s missing: %w", asset, err)
	}
	return a.writeIfMissing(filepath.Join(root, filepath.FromSlash(rel)), data, 0o644)
}

func validHarnessTarget(target string) bool {
	switch target {
	case "auto", "claude", "cursor", "codex", "gemini", "vscode", "agents":
		return true
	default:
		return false
	}
}

// hasICMInitialization reports whether root already contains ICM stage files or
// the shared ICM rule file. A folder that only has icm/auto.json (for example
// before a test fixture runs init) is not treated as initialized.
func (a *app) hasICMInitialization(root string) bool {
	for _, f := range icmFolders {
		if _, err := a.fs.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err == nil {
			return true
		}
	}
	if _, err := a.fs.Stat(filepath.Join(root, "ICM_RULES.md")); err == nil {
		return true
	}
	return false
}

// findInitializedRoot walks up from start and returns the nearest folder that
// already has ICM stage files or ICM_RULES.md. It returns "" when none exists.
func (a *app) findInitializedRoot(start string) string {
	dir := filepath.Clean(start)
	for {
		if a.hasICMInitialization(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func (a *app) ensureRuleFiles(root string) ([]string, error) {
	var created []string
	for _, rel := range registryRulePaths() {
		ok, err := a.ensureRuleFile(root, rel, rel)
		if err != nil {
			return created, err
		}
		if ok {
			created = append(created, rel)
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

func (a *app) cmdInit(root string, args []string) int {
	return a.withRepoMutationLock(root, func() int { return a.cmdInitLocked(root, args) })
}

func (a *app) cmdInitLocked(root string, args []string) int {
	harness := "auto"
	force := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--harness" && i+1 < len(args):
			harness = args[i+1]
			i++
		case strings.HasPrefix(arg, "--harness="):
			harness = strings.TrimPrefix(arg, "--harness=")
		case arg == "--force":
			force = true
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			fmt.Fprintln(a.stderr, "usage: icm init [--harness auto|claude|cursor|codex|gemini|vscode|agents] [--force]")
			return 2
		}
	}
	if !validHarnessTarget(harness) {
		fmt.Fprintf(a.stderr, "error: unknown harness: %s\n", harness)
		fmt.Fprintln(a.stderr, "usage: icm init [--harness auto|claude|cursor|codex|gemini|vscode|agents] [--force]")
		return 2
	}

	if !force {
		root = filepath.Clean(root)
		if existing := a.findInitializedRoot(root); existing != "" {
			fmt.Fprintln(a.stdout, "Already initialized icm-agent-memory in", existing)
			if filepath.Clean(existing) == root {
				fmt.Fprintln(a.stdout, "  All files already exist. Nothing overwritten.")
			} else {
				fmt.Fprintf(a.stdout, "  Nothing created in %s. Run icm init from %s, or run icm connect there.\n", root, existing)
			}
			return 0
		}
	}

	var created []string
	for _, f := range icmFolders {
		data, err := embeddedAsset(f.asset)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		ok, err := a.writeIfMissing(filepath.Join(root, "icm", f.name, "CONTEXT.md"), data, 0o644)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if ok {
			created = append(created, filepath.ToSlash(filepath.Join("icm", f.name, "CONTEXT.md")))
		}
	}

	autoCreated, err := a.ensureAutoConfig(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if autoCreated {
		created = append(created, autoConfigRelPath)
	}

	ok, err := a.ensureLessonsFile(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if ok {
		created = append(created, "graphify-out/memory/LESSONS.md")
	}

	ruleCreated, err := a.ensureRuleFiles(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	created = append(created, ruleCreated...)

	fmt.Fprintln(a.stdout, "Initialized icm-agent-memory in", root)
	if len(created) == 0 {
		fmt.Fprintln(a.stdout, "  All files already exist. Nothing overwritten.")
	} else {
		fmt.Fprintln(a.stdout, "  Created:")
		for _, c := range created {
			fmt.Fprintln(a.stdout, "   -", c)
		}
	}

	target := harness
	if target == "auto" {
		target = a.detectHarnessRuntime()
		if target == "unknown" {
			target = "agents"
		}
	}
	if code := a.connectHarness(root, target, true, false); code != 0 {
		return code
	}
	if st, statErr := a.fs.Stat(a.hookGitDir(root)); statErr == nil && st.IsDir() {
		fmt.Fprintln(a.stdout, "  hooks: not installed (run 'icm hook install' to enable automatic hooks)")
	}
	fmt.Fprintln(a.stdout, "Next: run 'icm doctor', then 'icm session' in your agent.")
	return 0
}

func (a *app) cmdConnect(root string, args []string, fromInit bool) int {
	return a.withRepoMutationLock(root, func() int { return a.cmdConnectLocked(root, args, fromInit) })
}

func (a *app) cmdConnectLocked(root string, args []string, fromInit bool) int {
	target := ""
	withGlobal := false
	for _, arg := range args {
		switch arg {
		case "--with-global":
			withGlobal = true
		case "--help", "-h":
			fmt.Fprintln(a.stdout, "usage: icm connect [auto|claude|cursor|codex|gemini|vscode|agents] [--with-global]")
			return 0
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
				return 2
			}
			if target == "" {
				target = arg
			}
		}
	}
	if target == "" || target == "auto" {
		target = a.detectHarnessRuntime()
		if target == "unknown" {
			target = "agents"
		}
	}
	return a.connectHarness(root, target, fromInit, withGlobal)
}

func (a *app) connectHarness(root, target string, fromInit, withGlobal bool) int {
	switch target {
	case "claude":
		if _, err := a.ensureRuleFile(root, "CLAUDE.md", "CLAUDE.md"); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, "connected: claude")
		fmt.Fprintf(a.stdout, "  project rules: %s\n", filepath.Join(root, "CLAUDE.md"))
		if !withGlobal {
			fmt.Fprintln(a.stdout, "  global skill: skipped (opt in with --with-global to write ~/.claude/skills/icm-guide/SKILL.md)")
			return 0
		}
		home, err := a.homeDir()
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		claudeDir := filepath.Join(home, ".claude")
		if st, err := a.fs.Stat(claudeDir); err != nil || !st.IsDir() {
			fmt.Fprintf(a.stdout, "  ~/.claude not found - skipped Claude skill copy (%s)\n", claudeDir)
			return 0
		}
		data, err := embeddedAsset("SKILL.md")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		dest := filepath.Join(claudeDir, "skills", "icm-guide", "SKILL.md")
		created, err := a.writeIfMissing(dest, data, 0o644)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if created {
			fmt.Fprintf(a.stdout, "  skill: %s\n", dest)
		} else {
			fmt.Fprintf(a.stdout, "  skill: %s (existing file kept)\n", dest)
		}
		return 0
	case "cursor":
		if _, err := a.ensureRuleFile(root, cursorRulePath, cursorRulePath); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if _, err := a.ensureRuleFile(root, "AGENTS.md", "AGENTS.md"); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, "connected: cursor")
		fmt.Fprintf(a.stdout, "  project rule: %s\n", filepath.Join(root, filepath.FromSlash(cursorRulePath)))
		fmt.Fprintf(a.stdout, "  also present: %s\n", filepath.Join(root, "AGENTS.md"))
		return 0
	case "codex", "agents":
		if _, err := a.ensureRuleFile(root, "AGENTS.md", "AGENTS.md"); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, "connected:", target)
		fmt.Fprintf(a.stdout, "  project rule: %s\n", filepath.Join(root, "AGENTS.md"))
		return 0
	case "gemini":
		if _, err := a.ensureRuleFile(root, "GEMINI.md", "GEMINI.md"); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, "connected: gemini")
		fmt.Fprintf(a.stdout, "  project rule: %s\n", filepath.Join(root, "GEMINI.md"))
		return 0
	case "vscode":
		if _, err := a.ensureRuleFile(root, "AGENTS.md", "AGENTS.md"); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if _, err := a.ensureRuleFile(root, copilotInstructionsPath, copilotInstructionsPath); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, "connected: vscode")
		fmt.Fprintf(a.stdout, "  project rule: %s\n", filepath.Join(root, "AGENTS.md"))
		fmt.Fprintf(a.stdout, "  copilot instructions: %s\n", filepath.Join(root, filepath.FromSlash(copilotInstructionsPath)))
		return 0
	default:
		fmt.Fprintf(a.stderr, "error: unknown harness: %s\n", target)
		fmt.Fprintln(a.stderr, "usage: icm connect [auto|claude|cursor|codex|gemini|vscode|agents] [--with-global]")
		return 2
	}
}

func (a *app) cmdSession(root string, args ...string) int {
	query := ""
	var pos []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--query" && i+1 < len(args):
			query = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--query="):
			query = strings.TrimPrefix(args[i], "--query=")
		case strings.HasPrefix(args[i], "-"):
			fmt.Fprintf(a.stderr, "error: unknown flag: %s\n", args[i])
			return 2
		default:
			pos = append(pos, args[i])
		}
	}
	if query == "" && len(pos) > 0 {
		query = strings.Join(pos, " ")
	}
	harness := a.detectHarnessRuntime()
	fmt.Fprintln(a.stdout, "=== icm session ===")
	fmt.Fprintf(a.stdout, "harness: %s\n", harness)
	fmt.Fprintf(a.stdout, "rule file: %s\n", ruleFileFor(harness))
	if notice := a.sessionHealthNotice(root); notice != "" {
		fmt.Fprintln(a.stdout, "health:", notice)
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "--- saved lessons ---")
	lessonCount := 0
	lessonTokens := 0
	if strings.TrimSpace(query) != "" {
		out, count, tokens := a.selectLessonsText(root, query, 10, 0)
		fmt.Fprint(a.stdout, out)
		lessonCount, lessonTokens = count, tokens
	} else {
		data, err := a.fs.ReadFile(lessonsPath(root))
		if err != nil {
			fmt.Fprintln(a.stdout, "(no lessons yet)")
		} else {
			lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			start := 0
			if len(lines) > 30 {
				start = len(lines) - 30
			}
			var shown strings.Builder
			for _, l := range lines[start:] {
				fmt.Fprintln(a.stdout, l)
				shown.WriteString(l)
				shown.WriteByte('\n')
			}
			lessonCount = len(parseLessonRecords(shown.String()))
			lessonTokens = graphApproxTokens(shown.String())
		}
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "--- global memory ---")
	if globalRecs := a.listMemory(root, scopeGlobal, "", "", "", ""); len(globalRecs) > 0 {
		for _, r := range globalRecs {
			fmt.Fprintf(a.stdout, "- %s [global/%s] %s\n", r.ID, r.Kind, r.Text)
		}
	} else {
		fmt.Fprintln(a.stdout, "(no global memory yet)")
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "--- active handoffs ---")
	handoffShown := 0
	for _, h := range a.listHandoffs(root, scopeAll, "") {
		if h.Status == "closed" {
			continue
		}
		fmt.Fprintf(a.stdout, "  %s [%s/%s] %s\n", h.ID, h.Scope, h.Status, h.Goal)
		handoffShown++
	}
	if handoffShown == 0 {
		fmt.Fprintln(a.stdout, "  (none)")
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "--- open conflicts ---")
	conflictShown := 0
	if findings, err := a.checkConflicts(root, false); err == nil {
		for _, f := range findings {
			if f.Type == "conflict" && !f.Resolved {
				fmt.Fprintf(a.stdout, "  %s / %s: %s\n", f.A, f.B, f.Reason)
				conflictShown++
			}
		}
	}
	if conflictShown == 0 {
		fmt.Fprintln(a.stdout, "  (none)")
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "--- ICM stages ---")
	for _, f := range icmFolders {
		if _, err := a.fs.Stat(filepath.Join(root, "icm", f.name, "CONTEXT.md")); err == nil {
			fmt.Fprintf(a.stdout, "  %s/CONTEXT.md\n", f.name)
		}
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "--- next steps ---")
	fmt.Fprintln(a.stdout, "  icm guide                        # run the workflow")
	fmt.Fprintln(a.stdout, "  icm remember \"text\" <stage>      # save a lesson")
	fmt.Fprintln(a.stdout, "  icm recall --query \"topic\"       # rank relevant lessons")
	fmt.Fprintln(a.stdout, "  icm clean                        # clean stale artifacts")
	a.recordCommand(root, "session")
	a.recordRecallMetric(root, lessonCount, lessonTokens, strings.TrimSpace(query) != "")
	return 0
}

func (a *app) cmdStatus(root string) int {
	fmt.Fprintf(a.stdout, "project: %s\n", root)
	fmt.Fprintf(a.stdout, "harness: %s\n", a.detectHarnessRuntime())
	fmt.Fprintf(a.stdout, "icm: %s\n", effectiveVersion())
	if g, err := a.loadGraphFile(graphJSONPath(root)); err == nil {
		fmt.Fprintf(a.stdout, "graph: built-in (%d nodes, %d edges)\n", len(g.Nodes), len(g.Edges))
	} else {
		fmt.Fprintln(a.stdout, "graph: built-in (not built yet; run 'icm graph update')")
	}
	if data, err := a.fs.ReadFile(lessonsPath(root)); err == nil {
		count := 0
		for _, l := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(l, "- [") {
				count++
			}
		}
		fmt.Fprintf(a.stdout, "lessons file: %s (%d lessons)\n", lessonsPath(root), count)
	} else {
		fmt.Fprintln(a.stdout, "lessons file: not created yet (run 'icm init')")
	}
	return 0
}
