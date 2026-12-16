package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testBinary string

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
// so the command cannot depend on Python, bash, git, or other tools.
func (c *cliRunner) run(dir string, extraEnv map[string]string, args ...string) cliResult {
	c.t.Helper()
	cmd := exec.Command(testBinary, args...)
	cmd.Dir = dir
	env := []string{"HOME=" + c.home, "USERPROFILE=" + c.home, "PATH=" + c.emptyPath}
	if runtime.GOOS == "windows" {
		for _, k := range []string{"SystemRoot", "TEMP", "TMP", "PATHEXT"} {
			if v := os.Getenv(k); v != "" {
				env = append(env, k+"="+v)
			}
		}
	}
	for k, v := range extraEnv {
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

func TestIntegrationFullWorkflowWithoutPythonOrBash(t *testing.T) {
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
		"AGENTS.md", "CLAUDE.md", "GEMINI.md", "SKILL.md", "HARNESSES.md",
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
	assert.Contains(t, res.stdout, "graphify: not installed")

	// With an empty PATH, parent-process detection cannot run, so detect is deterministic.
	res = c.run(c.repo, nil, "detect")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Equal(t, "unknown\n", res.stdout)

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

	// Auto-detect Claude from the environment and copy the skill.
	res = c.run(c.repo, map[string]string{"CLAUDECODE": "1"}, "connect")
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

	res = c.run(c.repo, nil, "connect", "bogus")
	assert.Equal(t, 2, res.exitCode)
	assert.Contains(t, res.stderr, "unknown harness: bogus")
}

func (c *cliRunner) read(rel string) string {
	c.t.Helper()
	data, err := os.ReadFile(filepath.Join(c.repo, filepath.FromSlash(rel)))
	require.NoError(c.t, err)
	return string(data)
}

func TestEmbeddedTemplatesAreSelfContained(t *testing.T) {
	// A quick check that integration tests exercise the real embedded docs.
	for _, f := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", "SKILL.md", "HARNESSES.md"} {
		data, err := embeddedAsset(f)
		require.NoError(t, err)
		assert.False(t, strings.Contains(string(data), "free"+"buff"))
	}
}
