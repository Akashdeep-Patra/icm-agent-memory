package main

import (
	"os"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCmdHookInstallAndUninstall(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".git")

	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	assert.Contains(t, te.stdout.String(), "installed: "+te.path(".git/hooks/post-commit"))
	assert.Equal(t, hookBody, te.read(".git/hooks/post-commit"))

	// Re-running install over an unchanged managed hook is a no-op.
	te.clearOutput()
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	assert.Contains(t, te.stdout.String(), "up to date:")

	te.clearOutput()
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"uninstall"}))
	assert.Contains(t, te.stdout.String(), "removed:")
	assert.False(t, te.exists(".git/hooks/post-commit"))
}

func TestCmdHookRefusesForeignHook(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".git")
	te.write(".git/hooks/post-commit", "#!/bin/sh\necho foreign\n")

	require.Equal(t, 1, te.app.cmdHook(te.root, []string{"install"}))
	assert.Contains(t, te.stderr.String(), "Refusing to overwrite it")
	assert.Equal(t, "#!/bin/sh\necho foreign\n", te.read(".git/hooks/post-commit"))

	// Uninstall must leave a foreign hook untouched and still exit 0.
	te.clearOutput()
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"uninstall"}))
	assert.Contains(t, te.stdout.String(), "nothing to remove")
	assert.Equal(t, "#!/bin/sh\necho foreign\n", te.read(".git/hooks/post-commit"))
}

func TestCmdHookNotAGitRepo(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	require.Equal(t, 1, te.app.cmdHook(te.root, []string{"install"}))
	assert.Contains(t, te.stderr.String(), "is not a git repository")
}

func TestCmdHookGitDirOverride(t *testing.T) {
	te := newTestEnv(t)
	override := te.path("custom-git")
	te.mkdir("custom-git")
	te.env["ICM_GIT_DIR"] = override

	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	assert.Equal(t, hookBody, te.read("custom-git/hooks/post-commit"))
	assert.False(t, te.exists(".git"))

	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"uninstall"}))
	assert.False(t, te.exists("custom-git/hooks/post-commit"))
}

func TestCmdHookUsageAndErrors(t *testing.T) {
	t.Run("usage", func(t *testing.T) {
		te := newTestEnv(t)
		for _, args := range [][]string{nil, {"bogus"}} {
			te.clearOutput()
			require.Equal(t, 2, te.app.cmdHook(te.root, args))
			assert.Contains(t, te.stderr.String(), "usage: icm hook install|uninstall")
		}
	})

	t.Run("install write error", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".git")
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		require.Equal(t, 1, te.app.cmdHook(te.root, []string{"install"}))
		assert.NotEmpty(t, te.stderr.String())
	})

	t.Run("uninstall remove error", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".git")
		mem := afero.NewMemMapFs()
		te.app.fs = aferoFS{mem}
		require.NoError(t, mem.MkdirAll(te.path(".git/hooks"), 0o755))
		require.NoError(t, afero.WriteFile(mem, te.path(".git/hooks/post-commit"), []byte(hookBody), 0o755))
		te.app.fs = aferoFS{afero.NewReadOnlyFs(mem)}
		require.Equal(t, 1, te.app.cmdHook(te.root, []string{"uninstall"}))
		assert.NotEmpty(t, te.stderr.String())
	})
}

func TestHookFileIsExecutableOnOSFS(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("executable bit is not meaningful on Windows")
	}
	te := newTestEnv(t)
	te.app.fs = osFS{}
	te.mkdir(".git")
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	st, err := os.Stat(te.path(".git/hooks/post-commit"))
	require.NoError(t, err)
	assert.NotZero(t, st.Mode()&0o111, "hook must be executable")
}

func TestCmdDoctor(t *testing.T) {
	t.Run("passes on initialized repo", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		te.clearOutput()

		require.Equal(t, 0, te.app.cmdDoctor(te.root))
		out := te.stdout.String()
		assert.Contains(t, out, "ok   - ICM folders exist")
		assert.Contains(t, out, "ok   - harness rule files exist")
		assert.Contains(t, out, "ok   - cleanup refuses unsafe base path")
		assert.Contains(t, out, "ok   - cleanup refuses home directory")
		assert.Contains(t, out, "ok   - harness detection runs")
		assert.Contains(t, out, "info - graph engine: built-in Go (run 'icm graph update' to build the graph)")
		assert.Contains(t, out, "doctor: all checks passed")
	})

	t.Run("reports existing graph", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		te.write("graphify-out/graph.json", "{\"version\":\"1.0\",\"nodes\":[],\"edges\":[]}")
		te.clearOutput()
		require.Equal(t, 0, te.app.cmdDoctor(te.root))
		assert.Contains(t, te.stdout.String(), "graph exists")
	})

	t.Run("fails on empty repo", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 1, te.app.cmdDoctor(te.root))
		out := te.stdout.String()
		assert.Contains(t, out, "FAIL - ICM folders exist")
		assert.Contains(t, out, "FAIL - harness rule files exist")
		assert.Contains(t, out, "doctor: some checks failed")
	})

	t.Run("accepts a custom Cursor rule filename", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		require.NoError(t, te.app.fs.Remove(te.path(".cursor/rules/icm-agent-memory.mdc")))
		te.write(".cursor/rules/mcp-sources.mdc", "---\ndescription: project rule\n---\n")
		te.clearOutput()
		require.Equal(t, 0, te.app.cmdDoctor(te.root))
		assert.Contains(t, te.stdout.String(), "ok   - harness rule files exist")
	})

	t.Run("fails when .cursor rules folder has no mdc file", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		require.NoError(t, te.app.fs.Remove(te.path(".cursor/rules/icm-agent-memory.mdc")))
		te.write(".cursor/rules/notes.txt", "not a rule file\n")
		te.clearOutput()
		require.Equal(t, 1, te.app.cmdDoctor(te.root))
		assert.Contains(t, te.stdout.String(), "FAIL - harness rule files exist")
	})

	t.Run("home lookup error skips the home check", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		te.app.homeDir = func() (string, error) { return "", os.ErrPermission }
		te.clearOutput()
		require.Equal(t, 0, te.app.cmdDoctor(te.root))
		assert.NotContains(t, te.stdout.String(), "cleanup refuses home directory")
	})
}

func TestCmdHookUpdatesOnlyManagedBlock(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".git")
	te.write(".git/hooks/post-commit", "#!/bin/sh\necho before\n"+hookBegin+"\nold block\n"+hookEnd+"\necho after\n")

	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	content := te.read(".git/hooks/post-commit")
	assert.Contains(t, content, "echo before")
	assert.Contains(t, content, "echo after")
	assert.Contains(t, content, hookMarker)
	assert.Contains(t, content, "icm auto run --trigger post-commit")
	assert.NotContains(t, content, "old block")

	te.clearOutput()
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"uninstall"}))
	assert.True(t, te.exists(".git/hooks/post-commit"), "file with user content must remain")
	content = te.read(".git/hooks/post-commit")
	assert.Contains(t, content, "echo before")
	assert.Contains(t, content, "echo after")
	assert.NotContains(t, content, hookMarker)
}

func TestCmdHookConfiguredEvents(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".git")
	te.write("icm/auto.json", `{"hooks":{"post_commit":true,"post_merge":true,"pre_push":true}}`)

	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	for _, ev := range []string{"post-commit", "post-merge", "pre-push"} {
		content := te.read(".git/hooks/" + ev)
		assert.Contains(t, content, "icm auto run --trigger "+ev)
	}

	te.clearOutput()
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"uninstall"}))
	for _, ev := range []string{"post-commit", "post-merge", "pre-push"} {
		assert.False(t, te.exists(".git/hooks/"+ev))
	}
}

func TestCmdHookUpgradesOldManagedHook(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".git")
	te.write(".git/hooks/post-commit", "#!/bin/sh\n"+hookMarker+"\n(command -v icm >/dev/null 2>&1 && icm clean >/dev/null 2>&1) || true\n")

	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	assert.Equal(t, hookBody, te.read(".git/hooks/post-commit"))
}

func TestHookInstallDoesNotRewriteUnchangedHook(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".git")
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	te.clearOutput()
	require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
	assert.Contains(t, te.stdout.String(), "up to date:")
	assert.NotContains(t, te.stdout.String(), "installed:")
}

func TestInitDoesNotInstallHooksAutomatically(t *testing.T) {
	t.Run("creates auto config and leaves hooks untouched", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".git")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		assert.True(t, te.exists("icm/auto.json"))
		assert.False(t, te.exists(".git/hooks/post-commit"))
		assert.Contains(t, te.stdout.String(), "hooks: not installed")
		assert.Contains(t, te.stdout.String(), "icm hook install")
	})

	t.Run("keeps foreign hook untouched", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".git")
		te.write(".git/hooks/post-commit", "#!/bin/sh\necho foreign\n")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		assert.Equal(t, "#!/bin/sh\necho foreign\n", te.read(".git/hooks/post-commit"))
	})

	t.Run("explicit hook install uses configured events", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".git")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		require.Equal(t, 0, te.app.cmdHook(te.root, []string{"install"}))
		assert.Equal(t, hookBody, te.read(".git/hooks/post-commit"))
	})

	t.Run("no git repo has no hook hint", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		assert.True(t, te.exists("icm/auto.json"))
		assert.NotContains(t, te.stdout.String(), "hooks: not installed")
	})
}
