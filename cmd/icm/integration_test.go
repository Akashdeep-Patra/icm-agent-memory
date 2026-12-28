package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testBinary string
var testFakeProvider string

func TestMain(m *testing.M) {
	os.Exit(runTestMain(m))
}

func runTestMain(m *testing.M) int {
	dir, err := os.MkdirTemp("", "icm-integration-bin-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create temp dir for test binary:", err)
		return 1
	}
	defer os.RemoveAll(dir)

	name := "icm"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(dir, name)

	goBin := "go"
	if p, err := exec.LookPath("go"); err == nil {
		goBin = p
	}
	cmd := exec.Command(goBin, "build", "-trimpath", "-ldflags", "-X main.version=integration-test", "-o", bin, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build integration test binary: %v\n%s", err, out)
		return 1
	}
	testBinary = bin

	// Small cross-platform fake AI provider used by unit and integration tests.
	fakeName := "fakeprovider"
	if runtime.GOOS == "windows" {
		fakeName += ".exe"
	}
	fakeBin := filepath.Join(dir, fakeName)
	fakeCmd := exec.Command(goBin, "build", "-trimpath", "-o", fakeBin, "./testdata/fakeprovider")
	if out, err := fakeCmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build fake provider binary: %v\n%s", err, out)
		return 1
	}
	testFakeProvider = fakeBin
	return m.Run()
}

type cliResult struct {
	stdout   string
	stderr   string
	exitCode int
}

type cliRunner struct {
	t         *testing.T
	repo      string
	home      string
	emptyPath string
}

func newCLIRunner(t *testing.T) *cliRunner {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base := t.TempDir()
	c := &cliRunner{
		t:         t,
		repo:      filepath.Join(base, "repo"),
		home:      filepath.Join(base, "home"),
		emptyPath: filepath.Join(base, "empty-bin"),
	}
	for _, d := range []string{c.repo, c.home, c.emptyPath} {
		require.NoError(t, os.MkdirAll(d, 0o755))
	}
	// Resolve symlinks (for example /var -> /private/var on macOS) so assertions
	// on reported project paths match the child process's os.Getwd result.
	for _, p := range []*string{&c.repo, &c.home, &c.emptyPath} {
		if resolved, err := filepath.EvalSymlinks(*p); err == nil {
			*p = resolved
		}
	}
	return c
}

// run executes the compiled binary with a clean environment and an empty PATH
// so the command cannot depend on external runtimes or tools.
func (c *cliRunner) run(dir string, extraEnv map[string]string, args ...string) cliResult {
	c.t.Helper()
	cmd := exec.Command(testBinary, args...)
	cmd.Dir = dir
	envMap := map[string]string{
		"HOME":        c.home,
		"USERPROFILE": c.home,
		"PATH":        c.emptyPath,
	}
	if runtime.GOOS == "windows" {
		for _, k := range []string{"SystemRoot", "TEMP", "TMP", "PATHEXT"} {
			if v := os.Getenv(k); v != "" {
				envMap[k] = v
			}
		}
	}
	for k, v := range extraEnv {
		envMap[k] = v
	}
	env := make([]string, 0, len(envMap))
	for k, v := range envMap {
		env = append(env, k+"="+v)
	}
	cmd.Env = env

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			require.NoError(c.t, err)
		}
	}
	return cliResult{stdout: stdout.String(), stderr: stderr.String(), exitCode: code}
}

func (c *cliRunner) write(rel, content string) {
	c.t.Helper()
	p := rel
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.repo, filepath.FromSlash(rel))
	}
	require.NoError(c.t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(c.t, os.WriteFile(p, []byte(content), 0o644))
}

func TestIntegrationFullWorkflowWithoutExternalTools(t *testing.T) {
	c := newCLIRunner(t)

	res := c.run(c.repo, nil, "version")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Equal(t, "icm integration-test\n", res.stdout)

	res = c.run(c.repo, nil, "init", "--harness", "auto")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Initialized icm-agent-memory in")
	assert.Contains(t, res.stdout, "connected: agents")

	for _, rel := range []string{
		"icm/01-problem/CONTEXT.md",
		"icm/02-planning/CONTEXT.md",
		"icm/03-implementation/CONTEXT.md",
		"icm/04-testing/CONTEXT.md",
		"icm/05-reflection/CONTEXT.md",
		"graphify-out/memory/LESSONS.md",
		"AGENTS.md", "ICM_RULES.md", "CLAUDE.md", "GEMINI.md", "SKILL.md", "HARNESSES.md",
		cursorRulePath,
	} {
		_, err := os.Stat(filepath.Join(c.repo, filepath.FromSlash(rel)))
		require.NoError(t, err, "missing %s", rel)
	}
	_, err := os.Stat(filepath.Join(c.home, ".claude"))
	assert.True(t, os.IsNotExist(err), "init must not create ~/.claude")

	res = c.run(c.repo, nil, "doctor")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "doctor: all checks passed")
	assert.Contains(t, res.stdout, "graph engine: built-in Go")

	// With an empty PATH, parent-process detection cannot run, so detect is deterministic.
	res = c.run(c.repo, nil, "detect")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Equal(t, "unknown\n", res.stdout)

	res = c.run(c.repo, map[string]string{"TERM_PROGRAM": "vscode"}, "detect")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Equal(t, "vscode\n", res.stdout)

	res = c.run(c.repo, nil, "session")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "=== icm session ===")
	assert.Contains(t, res.stdout, "harness: unknown")
	assert.Contains(t, res.stdout, "rule file: AGENTS.md")
	assert.Contains(t, res.stdout, "# Lessons Learned")
	assert.Contains(t, res.stdout, "01-problem/CONTEXT.md")

	res = c.run(c.repo, nil, "remember", "smoke lesson", "05-reflection")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Auto-saved lesson to")

	res = c.run(c.repo, nil, "recall")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "smoke lesson")
	assert.Contains(t, res.stdout, "[05-reflection]")

	res = c.run(c.repo, nil, "status")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "project: "+c.repo)
	assert.Contains(t, res.stdout, "harness: unknown")
	assert.Contains(t, res.stdout, "icm: integration-test")
	assert.Contains(t, res.stdout, "graph: built-in (", "status must show built-in graph after remember")
	assert.Contains(t, res.stdout, "(1 lessons)")

	res = c.run(c.repo, nil, "guide")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "ICM GUIDE COMPLETE")
	assert.Contains(t, res.stdout, "-> icm/01-problem/CONTEXT.md")

	c.write("src/__pycache__/a.pyc", "x")
	c.write("src/b.bak", "x")
	c.write("src/.DS_Store", "x")
	c.write("src/keep.py", "keep")

	res = c.run(c.repo, nil, "clean")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Auto-cleanup removed")
	for _, rel := range []string{"src/__pycache__", "src/b.bak", "src/.DS_Store"} {
		_, err := os.Stat(filepath.Join(c.repo, filepath.FromSlash(rel)))
		assert.True(t, os.IsNotExist(err), "%s should be removed", rel)
	}
	_, err = os.Stat(filepath.Join(c.repo, "src", "keep.py"))
	require.NoError(t, err, "keep.py must remain")
}

func TestIntegrationBuiltInGraphWorkflow(t *testing.T) {
	c := newCLIRunner(t)
	c.write("go.mod", "module example.com/demo\n\ngo 1.24.0\n")
	c.write("pkg/math.go", "package pkg\n\n// NOTE: Add is intentionally simple and used by the demo.\nfunc Add(a, b int) int { return a + b }\n\nfunc Sum(xs []int) int {\n\ttotal := 0\n\tfor _, x := range xs { total = Add(total, x) }\n\treturn total\n}\n")
	c.write("cmd/main.go", "package main\n\nimport (\n\t\"fmt\"\n\t\"example.com/demo/pkg\"\n)\n\nfunc main() { fmt.Println(pkg.Sum([]int{1, 2, 3})) }\n")
	c.write("docs/guide.md", "# Guide\n\nSee the [math package](../pkg/math.go).\n\n## Why this exists\nWHY: keep the demo small.\n")

	require.Equal(t, 0, c.run(c.repo, nil, "init", "--harness", "agents").exitCode)
	res := c.run(c.repo, nil, "graph", "update", ".")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Graph updated:")
	for _, rel := range []string{"graphify-out/graph.json", "graphify-out/GRAPH_REPORT.md", "graphify-out/graph.html"} {
		_, err := os.Stat(filepath.Join(c.repo, filepath.FromSlash(rel)))
		require.NoError(t, err, "missing %s", rel)
	}

	res = c.run(c.repo, nil, "graph", "status")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "nodes:")

	res = c.run(c.repo, nil, "graph", "query", "Add", "--budget", "100")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "NODE Add")

	res = c.run(c.repo, nil, "graph", "explain", "Sum")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Outgoing:")
	assert.Contains(t, res.stdout, "Add")

	res = c.run(c.repo, nil, "graph", "path", "main", "Sum")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Shortest path")

	res = c.run(c.repo, nil, "graph", "affected", "Add", "--depth", "2")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Sum")

	res = c.run(c.repo, nil, "graph", "god-nodes", "--limit", "5")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "God nodes")

	res = c.run(c.repo, nil, "graph", "cluster-only", "--no-label")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Clustered")

	res = c.run(c.repo, nil, "graph", "label")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "community-1")

	for _, format := range []string{"html", "callflow-html", "svg", "graphml", "neo4j", "falkordb", "wiki", "obsidian", "json"} {
		res = c.run(c.repo, nil, "graph", "export", format)
		require.Equal(t, 0, res.exitCode, "export %s: %s", format, res.stderr)
		assert.Contains(t, res.stdout, "Exported "+format)
	}

	res = c.run(c.repo, nil, "graph", "save-result", "result text")
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, nil, "graph", "reflect", "reflection text")
	require.Equal(t, 0, res.exitCode, res.stderr)

	res = c.run(c.repo, nil, "graph", "tree")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Graph tree")

	res = c.run(c.repo, nil, "graph", "benchmark")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Graph benchmark")

	res = c.run(c.repo, nil, "graph", "watch", "--once", "--no-viz")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Graph updated")

	res = c.run(c.repo, nil, "graph", "merge-graphs", "graphify-out/graph.json", "--out", "graphify-out/merged.json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Merged")

	res = c.run(c.repo, nil, "graph", "global", "--out", "graphify-out/global.json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Global graph")

	res = c.run(c.repo, nil, "graph", "provider")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "local")

	res = c.run(c.repo, nil, "graph", "check-update", "--help")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "Usage: icm check-update")
}

func TestIntegrationHookLifecycle(t *testing.T) {
	c := newCLIRunner(t)

	res := c.run(c.repo, nil, "hook", "install")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "not a git repository")

	require.NoError(t, os.MkdirAll(filepath.Join(c.repo, ".git", "hooks"), 0o755))

	res = c.run(c.repo, nil, "hook", "install")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "installed:")
	hookPath := filepath.Join(c.repo, ".git", "hooks", "post-commit")
	data, err := os.ReadFile(hookPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), hookMarker)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(hookPath)
		require.NoError(t, err)
		assert.NotZero(t, info.Mode()&0o111)
	}

	res = c.run(c.repo, nil, "hook", "uninstall")
	require.Equal(t, 0, res.exitCode, res.stderr)
	_, err = os.Stat(hookPath)
	assert.True(t, os.IsNotExist(err))

	// Foreign hook must be protected across process boundaries.
	require.NoError(t, os.WriteFile(hookPath, []byte("#!/bin/sh\necho foreign\n"), 0o755))
	res = c.run(c.repo, nil, "hook", "install")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "Refusing to overwrite it")
	data, err = os.ReadFile(hookPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "foreign")

	res = c.run(c.repo, nil, "hook", "uninstall")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "nothing to remove")
	_, err = os.Stat(hookPath)
	require.NoError(t, err, "foreign hook must remain")
}

func TestIntegrationSubfolderUsesProjectRoot(t *testing.T) {
	c := newCLIRunner(t)
	c.write("icm/01-problem/CONTEXT.md", "ctx")
	deep := filepath.Join(c.repo, "sub", "deep")
	c.write("sub/deep/keep.txt", "keep")
	c.write("src/b.bak", "x")

	res := c.run(deep, nil, "clean")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, filepath.Join(c.repo, "src", "b.bak"))
	_, err := os.Stat(filepath.Join(c.repo, "src", "b.bak"))
	assert.True(t, os.IsNotExist(err))

	res = c.run(deep, nil, "remember", "from subfolder", "01-problem")
	require.Equal(t, 0, res.exitCode, res.stderr)
	_, err = os.Stat(filepath.Join(c.repo, "graphify-out", "memory", "LESSONS.md"))
	require.NoError(t, err)

	res = c.run(deep, nil, "status")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "project: "+c.repo)
}

func TestIntegrationHomeGuardrail(t *testing.T) {
	c := newCLIRunner(t)
	c.home = c.repo
	c.write(".DS_Store", "x")
	c.write("keep.txt", "keep")

	res := c.run(c.repo, nil, "clean")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "refusing unsafe cleanup path")
	for _, rel := range []string{".DS_Store", "keep.txt"} {
		_, err := os.Stat(filepath.Join(c.repo, rel))
		require.NoError(t, err, "%s must not be touched", rel)
	}
}

func TestIntegrationConnectAndNoClobber(t *testing.T) {
	c := newCLIRunner(t)
	require.NoError(t, os.MkdirAll(filepath.Join(c.home, ".claude"), 0o755))
	c.write("AGENTS.md", "custom agents rules\n")

	res := c.run(c.repo, nil, "init", "--harness", "agents")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Equal(t, "custom agents rules\n", c.read("AGENTS.md"))

	// Auto-detect Claude from the environment and copy the skill with opt-in.
	res = c.run(c.repo, map[string]string{"CLAUDECODE": "1"}, "connect", "--with-global")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "connected: claude")

	skillPath := filepath.Join(c.home, ".claude", "skills", "icm-guide", "SKILL.md")
	data, err := os.ReadFile(skillPath)
	require.NoError(t, err)
	embedded, err := embeddedAsset("SKILL.md")
	require.NoError(t, err)
	assert.Equal(t, string(embedded), string(data))
	_, err = os.Stat(filepath.Join(c.repo, "CLAUDE.md"))
	require.NoError(t, err)

	res = c.run(c.repo, nil, "connect", "vscode")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "connected: vscode")
	_, err = os.Stat(filepath.Join(c.repo, filepath.FromSlash(copilotInstructionsPath)))
	require.NoError(t, err)

	res = c.run(c.repo, nil, "connect", "bogus")
	assert.Equal(t, 2, res.exitCode)
	assert.Contains(t, res.stderr, "unknown harness: bogus")
}

func TestIntegrationAutoMemoryAndCleanup(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not available")
	}
	c := newCLIRunner(t)
	cmd := exec.Command(gitPath, "init", "-q")
	cmd.Dir = c.repo
	cmd.Env = append(os.Environ(), "HOME="+c.home, "GIT_CONFIG_NOSYSTEM=1")
	initOut, err := cmd.CombinedOutput()
	require.NoError(t, err, "git init: %s", initOut)
	autoEnv := map[string]string{
		"PATH": filepath.Dir(gitPath) + string(os.PathListSeparator) + os.Getenv("PATH"),
	}

	// init creates the config but does not install hooks implicitly.
	res := c.run(c.repo, nil, "init", "--harness", "agents")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "hooks: not installed")
	data, err := os.ReadFile(filepath.Join(c.repo, "icm", "auto.json"))
	require.NoError(t, err)
	assert.Contains(t, string(data), `"enabled": true`)
	_, err = os.Stat(filepath.Join(c.repo, ".git", "hooks", "post-commit"))
	assert.True(t, os.IsNotExist(err), "init must not install hooks")

	res = c.run(c.repo, nil, "hook", "install")
	require.Equal(t, 0, res.exitCode, res.stderr)
	hookData, err := os.ReadFile(filepath.Join(c.repo, ".git", "hooks", "post-commit"))
	require.NoError(t, err)
	assert.Contains(t, string(hookData), "icm auto run --trigger post-commit")
	assert.Contains(t, string(hookData), hookMarker)

	c.write(".git/COMMIT_EDITMSG", "Add auto mode\n\nLesson: Check planning steps before coding\nLesson: Run tests with cache disabled\n")
	c.write("src/a.bak", "x")
	c.write("src/__pycache__/a.pyc", "x")
	c.write("src/keep.go", "package src\n")

	res = c.run(c.repo, autoEnv, "auto", "run", "--trigger", "post-commit", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var out autoRunResult
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &out))
	assert.True(t, out.Enabled)
	assert.Equal(t, "post-commit", out.Trigger)
	assert.Equal(t, []string{"Check planning steps before coding", "Run tests with cache disabled"}, out.Saved)
	assert.Len(t, out.Removed, 2)

	lessons := c.read("graphify-out/memory/LESSONS.md")
	assert.Contains(t, lessons, "[02-planning] Check planning steps before coding")
	assert.Contains(t, lessons, "[04-testing] Run tests with cache disabled")
	for _, rel := range []string{"src/a.bak", "src/__pycache__"} {
		_, err := os.Stat(filepath.Join(c.repo, filepath.FromSlash(rel)))
		assert.True(t, os.IsNotExist(err), "%s should be removed", rel)
	}
	_, err = os.Stat(filepath.Join(c.repo, "src", "keep.go"))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(c.repo, "graphify-out", "auto", "audit.log"))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(c.repo, "graphify-out", "auto.lock"))
	assert.True(t, os.IsNotExist(err), "lock must be released")

	// A second run skips duplicates.
	res = c.run(c.repo, autoEnv, "auto", "run", "--trigger", "post-commit", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	out = autoRunResult{}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &out))
	assert.Empty(t, out.Saved)
	assert.Len(t, out.Skipped, 2)

	// Dry-run predicts changes without writing.
	c.write(".git/COMMIT_EDITMSG", "Lesson: Dry run only lesson\n")
	c.write("src/b.bak", "x")
	res = c.run(c.repo, autoEnv, "auto", "run", "--trigger", "manual", "--dry-run", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	out = autoRunResult{}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &out))
	assert.True(t, out.DryRun)
	assert.Equal(t, []string{"Dry run only lesson"}, out.Saved)
	assert.Len(t, out.Removed, 1)
	assert.Equal(t, lessons, c.read("graphify-out/memory/LESSONS.md"))
	_, err = os.Stat(filepath.Join(c.repo, "src", "b.bak"))
	require.NoError(t, err, "dry-run must keep files")

	// A fresh lock owned by a live process blocks a concurrent run.
	c.write("graphify-out/auto.lock", string(encodeAutoLockOwner(os.Getpid(), time.Now(), "integration-lock")))
	res = c.run(c.repo, autoEnv, "auto", "run")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "in progress")
	require.NoError(t, os.Remove(filepath.Join(c.repo, "graphify-out", "auto.lock")))

	// status reports state.
	res = c.run(c.repo, nil, "auto", "status", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	var status map[string]any
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &status))
	assert.Equal(t, true, status["enabled"])

	// disable stops the next run.
	res = c.run(c.repo, nil, "auto", "disable")
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, nil, "auto", "run", "--trigger", "manual")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "auto: disabled")
	_, err = os.Stat(filepath.Join(c.repo, "src", "b.bak"))
	require.NoError(t, err, "disabled auto must not clean")

	res = c.run(c.repo, nil, "auto", "enable")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "auto: enabled")

	// Hook uninstall removes the managed hook.
	res = c.run(c.repo, nil, "hook", "uninstall")
	require.Equal(t, 0, res.exitCode, res.stderr)
	_, err = os.Stat(filepath.Join(c.repo, ".git", "hooks", "post-commit"))
	assert.True(t, os.IsNotExist(err))
}

func TestIntegrationAutoHookRunsAfterRealCommit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell hook execution is covered on Unix runners")
	}
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not available")
	}
	c := newCLIRunner(t)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitPath, args...)
		cmd.Dir = c.repo
		cmd.Env = append(os.Environ(), "HOME="+c.home, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, out)
	}
	runGit("init", "-q")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test User")
	// Point the managed hook at the compiled test binary.
	wrapped := filepath.Join(c.emptyPath, "icm")
	require.NoError(t, os.WriteFile(wrapped, []byte("#!/bin/sh\nexec \""+testBinary+"\" \"$@\"\n"), 0o755))
	c.write("hello.txt", "hello\n")
	res := c.run(c.repo, nil, "init", "--harness", "agents")
	require.Equal(t, 0, res.exitCode, res.stderr)
	res = c.run(c.repo, nil, "hook", "install")
	require.Equal(t, 0, res.exitCode, res.stderr)

	c.write("src/a.bak", "x")
	runGit("add", "hello.txt")

	cmd := exec.Command(gitPath, "commit", "-q", "-m", "Add file", "-m", "Lesson: Commit trailer lesson")
	cmd.Dir = c.repo
	cmd.Env = append(os.Environ(), "HOME="+c.home, "PATH="+c.emptyPath+string(os.PathListSeparator)+os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git commit: %s", out)

	// The managed post-commit hook must run the compiled binary automatically.
	lessons, err := os.ReadFile(filepath.Join(c.repo, "graphify-out", "memory", "LESSONS.md"))
	require.NoError(t, err)
	assert.Contains(t, string(lessons), "Commit trailer lesson")
	_, err = os.Stat(filepath.Join(c.repo, "src", "a.bak"))
	assert.True(t, os.IsNotExist(err), "hook must clean stale artifacts after commit")
	_, err = os.Stat(filepath.Join(c.repo, "graphify-out", "auto", "audit.log"))
	require.NoError(t, err, "hook must write the audit log")
}

func (c *cliRunner) read(rel string) string {
	c.t.Helper()
	data, err := os.ReadFile(filepath.Join(c.repo, filepath.FromSlash(rel)))
	require.NoError(c.t, err)
	return string(data)
}
