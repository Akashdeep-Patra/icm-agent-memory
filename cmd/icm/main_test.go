package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveVersion(t *testing.T) {
	cases := []struct {
		name         string
		stamped      string
		buildVersion string
		want         string
	}{
		{"ldflags wins", "1.2.3", "v9.9.9", "1.2.3"},
		{"go install version", devVersion, "v1.4.0", "1.4.0"},
		{"module version without v", devVersion, "1.4.0", "1.4.0"},
		{"devel fallback", devVersion, "(devel)", devVersion},
		{"vcs pseudo-version fallback", devVersion, "0.0.0-20261227135419-3401bbec9284", devVersion},
		{"empty fallback", devVersion, "", devVersion},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, resolveVersion(c.stamped, c.buildVersion))
		})
	}
}

func TestRunNoArgsShowsUsage(t *testing.T) {
	te := newTestEnv(t)
	require.Equal(t, 0, te.run())
	assert.Contains(t, te.stdout.String(), "Usage: icm <command> [args]")
	assert.Empty(t, te.stderr.String())
}

func TestRunHelpAndVersion(t *testing.T) {
	old := version
	version = "1.2.3"
	defer func() { version = old }()

	for _, arg := range []string{"help", "-h", "--help"} {
		t.Run(arg, func(t *testing.T) {
			te := newTestEnv(t)
			require.Equal(t, 0, te.run(arg))
			assert.Contains(t, te.stdout.String(), "Usage: icm <command>")
		})
	}
	for _, arg := range []string{"version", "--version"} {
		t.Run(arg, func(t *testing.T) {
			te := newTestEnv(t)
			require.Equal(t, 0, te.run(arg))
			assert.Equal(t, "icm 1.2.3\n", te.stdout.String())
		})
	}
}

func TestRunUnknownCommand(t *testing.T) {
	te := newTestEnv(t)
	require.Equal(t, 2, te.run("nope"))
	assert.Contains(t, te.stderr.String(), "unknown command: nope")
	assert.Contains(t, te.stdout.String(), "Usage: icm <command>")
}

func TestRunGetwdError(t *testing.T) {
	te := newTestEnv(t)
	te.app.getwd = func() (string, error) { return "", os.ErrPermission }
	require.Equal(t, 1, te.run("status"))
	assert.Contains(t, te.stderr.String(), "error:")
}

func TestRunDispatchesEachCommand(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
	te.clearOutput()

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"init", []string{"init", "--harness", "agents"}, 0},
		{"guide", []string{"guide"}, 0},
		{"remember", []string{"remember", "a lesson", "01-problem"}, 0},
		{"recall", []string{"recall"}, 0},
		{"clean", []string{"clean"}, 0},
		{"status", []string{"status"}, 0},
		{"doctor", []string{"doctor"}, 0},
		{"detect", []string{"detect"}, 0},
		{"session", []string{"session"}, 0},
		{"connect", []string{"connect", "agents"}, 0},
		{"graph-help", []string{"graph", "help"}, 0},
		{"graph-update", []string{"graph", "update", "."}, 0},
		{"hook-bad", []string{"hook"}, 2},
		{"auto-status", []string{"auto", "status"}, 0},
		{"auto-run", []string{"auto", "run"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := te.run(c.args...)
			assert.Equal(t, c.want, got)
		})
	}
}

func TestRunDetectUsesInjectedProcessInfo(t *testing.T) {
	te := newTestEnv(t)
	te.app.goos = "linux"
	te.app.getppid = func() int { return 42 }
	te.app.runOutput = func(name string, args ...string) ([]byte, error) {
		if name == "ps" && strings.Contains(strings.Join(args, " "), "comm=") {
			return []byte("/usr/local/bin/gemini\n"), nil
		}
		return nil, os.ErrNotExist
	}
	require.Equal(t, 0, te.run("detect"))
	assert.Equal(t, "gemini\n", te.stdout.String())
}

func TestResolveRootFromSubfolder(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "icm", "01-problem"), 0o755))
	deep := filepath.Join(root, "sub", "deep")
	require.NoError(t, os.MkdirAll(deep, 0o755))
	assert.Equal(t, root, resolveRoot(deep))

	plain := t.TempDir()
	assert.Equal(t, plain, resolveRoot(plain))
}

func TestResolveRootWithMemoryFS(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir("icm/01-problem")
	te.mkdir("sub/deep")
	assert.Equal(t, te.root, te.app.resolveRoot(te.path("sub/deep")))
	assert.Equal(t, te.root, te.app.resolveRoot(te.path("sub")))
}

func TestEmbeddedAssetsPresent(t *testing.T) {
	required := []string{
		"AGENTS.md", "CLAUDE.md", "GEMINI.md", "HARNESSES.md", "SKILL.md", "LICENSE",
		cursorRulePath,
	}
	for _, f := range icmFolders {
		required = append(required, f.asset)
	}
	for _, p := range required {
		t.Run(p, func(t *testing.T) {
			data, err := embeddedAsset(p)
			require.NoError(t, err)
			assert.NotEmpty(t, data)
			lower := strings.ToLower(string(data))
			assert.NotContains(t, lower, "free"+"buff")
			assert.NotContains(t, lower, "code"+"buff")
		})
	}
}
