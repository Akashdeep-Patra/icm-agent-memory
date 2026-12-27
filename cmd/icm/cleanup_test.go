package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsSafeBase(t *testing.T) {
	te := newTestEnv(t)
	te.write(filepath.Join(te.home, ".keep"), "x")
	te.write("keep.txt", "x")
	te.mkdir("sub")

	assert.True(t, te.app.isSafeBase(te.root))
	assert.True(t, te.app.isSafeBase(te.path("sub")))
	assert.False(t, te.app.isSafeBase("/"))
	assert.False(t, te.app.isSafeBase(te.home))
	assert.False(t, te.app.isSafeBase(te.path("keep.txt")))
	assert.False(t, te.app.isSafeBase(te.path("missing")))

	t.Run("home lookup error still allows valid repo", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		te.app.homeDir = func() (string, error) { return "", os.ErrPermission }
		assert.True(t, te.app.isSafeBase(te.root))
	})
}

func TestIsSafeBaseSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may need elevated permissions on Windows")
	}
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	home := filepath.Join(base, "home")
	require.NoError(t, os.MkdirAll(repo, 0o755))
	require.NoError(t, os.MkdirAll(home, 0o755))
	linkToRepo := filepath.Join(base, "repo-link")
	linkToHome := filepath.Join(base, "home-link")
	require.NoError(t, os.Symlink(repo, linkToRepo))
	require.NoError(t, os.Symlink(home, linkToHome))

	a := newTestEnv(t).app
	a.fs = osFS{}
	a.homeDir = func() (string, error) { return home, nil }
	assert.True(t, a.isSafeBase(linkToRepo))
	assert.False(t, a.isSafeBase(linkToHome))
}

func TestCleanRootRemovesStaleArtifacts(t *testing.T) {
	te := newTestEnv(t)
	files := []string{
		"src/__pycache__/a.pyc",
		"src/__pycache__/nested/b.txt",
		"src/b.pyc",
		"src/c.pyo",
		"src/d.bak",
		"src/.DS_Store",
		"src/keep.py",
		"src/keep.bak.txt",
		".git/hooks/pre-commit",
		".git/junk.bak",
		"graphify-out/memory/LESSONS.md",
		"empty2/keep.txt",
	}
	for _, f := range files {
		te.write(f, "x")
	}
	te.mkdir("empty/deep")

	removed, cleanupErrs, err := te.app.cleanRoot(te.root)
	require.NoError(t, err)
	assert.Empty(t, cleanupErrs)
	assert.True(t, sort.StringsAreSorted(removed), "removed list must be sorted")

	for _, rel := range []string{
		"src/__pycache__",
		"src/b.pyc",
		"src/c.pyo",
		"src/d.bak",
		"src/.DS_Store",
		"empty/deep",
		"empty",
	} {
		assert.False(t, te.exists(rel), "%s should be removed", rel)
	}
	for _, rel := range []string{
		"src/keep.py",
		"src/keep.bak.txt",
		".git/hooks/pre-commit",
		".git/junk.bak",
		"graphify-out/memory/LESSONS.md",
		"empty2/keep.txt",
	} {
		assert.True(t, te.exists(rel), "%s should be kept", rel)
	}

	assert.Contains(t, removed, te.path("src/__pycache__"))
	assert.Contains(t, removed, te.path("empty/deep")+" (empty)")
	assert.Contains(t, removed, te.path("empty")+" (empty)")
	assert.Contains(t, removed, te.path("src/b.pyc"))
}

func TestCleanRootGuardrailsAndEdgeCases(t *testing.T) {
	t.Run("empty root", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		removed, cleanupErrs, err := te.app.cleanRoot(te.root)
		require.NoError(t, err)
		assert.Empty(t, cleanupErrs)
		assert.Empty(t, removed)
	})

	t.Run("refuses root and home", func(t *testing.T) {
		te := newTestEnv(t)
		te.write(filepath.Join(te.home, "keep.txt"), "x")
		_, _, err := te.app.cleanRoot("/")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "refusing unsafe cleanup path")
		_, _, err = te.app.cleanRoot(te.home)
		require.Error(t, err)
	})

	t.Run("refuses missing path and file", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("file.txt", "x")
		_, _, err := te.app.cleanRoot(te.path("missing"))
		require.Error(t, err)
		_, _, err = te.app.cleanRoot(te.path("file.txt"))
		require.Error(t, err)
	})

	t.Run("read-only filesystem keeps files and reports remove errors", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("a.bak", "x")
		mem := afero.NewMemMapFs()
		te.app.fs = aferoFS{mem}
		te.write("a.bak", "x")
		te.app.fs = aferoFS{afero.NewReadOnlyFs(mem)}
		removed, cleanupErrs, err := te.app.cleanRoot(te.root)
		require.NoError(t, err)
		assert.Empty(t, removed)
		require.Len(t, cleanupErrs, 1)
		assert.Contains(t, cleanupErrs[0], "cleanup remove")
		assert.Contains(t, cleanupErrs[0], "a.bak")
	})
}

func TestCleanRootWithOSFS(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	mustWrite := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
	}
	mustWrite("src/__pycache__/a.pyc", "x")
	mustWrite("src/b.bak", "x")
	mustWrite("src/keep.py", "keep")

	a := newTestEnv(t).app
	a.fs = osFS{}
	a.homeDir = func() (string, error) { return home, nil }
	require.True(t, a.isSafeBase(root))
	require.False(t, a.isSafeBase(home))

	removed, cleanupErrs, err := a.cleanRoot(root)
	require.NoError(t, err)
	assert.Empty(t, cleanupErrs)
	assert.True(t, sort.StringsAreSorted(removed))
	assert.Contains(t, removed, filepath.Join(root, "src", "__pycache__"))
	assert.Contains(t, removed, filepath.Join(root, "src", "b.bak"))
	_, err = os.Stat(filepath.Join(root, "src", "__pycache__"))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(root, "src", "keep.py"))
	assert.NoError(t, err)
}

func TestCmdClean(t *testing.T) {
	t.Run("no artifacts", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdClean(te.root))
		assert.Equal(t, "Auto-cleanup: no stale artifacts found\n", te.stdout.String())
	})

	t.Run("reports removed artifacts", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("src/a.bak", "x")
		te.write("src/keep.py", "keep")
		require.Equal(t, 0, te.app.cmdClean(te.root))
		assert.Contains(t, te.stdout.String(), "Auto-cleanup removed 1 stale artifact(s):")
		assert.Contains(t, te.stdout.String(), te.path("src/a.bak"))
		assert.False(t, te.exists("src/a.bak"))
	})

	t.Run("unsafe base exits 1", func(t *testing.T) {
		te := newTestEnv(t)
		te.write(filepath.Join(te.home, ".DS_Store"), "x")
		require.Equal(t, 1, te.app.cmdClean(te.home))
		assert.Contains(t, te.stderr.String(), "refusing unsafe cleanup path")
		assert.True(t, te.exists(filepath.Join(te.home, ".DS_Store")))
	})

	t.Run("uses configured patterns and leaves unselected artifacts", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/auto.json", `{"cleanup":{"patterns":["*.keep","mycache"],"remove_empty_dirs":false}}`)
		te.write("src/drop.keep", "x")
		te.write("mycache/cache.txt", "x")
		te.write("src/survive.pyc", "x")
		te.write("src/__pycache__/survive.pyc", "x")
		te.write("src/survive.bak", "x")

		require.Equal(t, 1, te.app.cmdClean(te.root))
		assert.Contains(t, te.stderr.String(), "non-default patterns")
		assert.Contains(t, te.stderr.String(), "icm clean --yes")
		assert.True(t, te.exists("src/drop.keep"))

		te.clearOutput()
		require.Equal(t, 0, te.app.cmdClean(te.root, "--yes"))
		assert.False(t, te.exists("src/drop.keep"))
		assert.False(t, te.exists("mycache"))
		assert.True(t, te.exists("src/survive.pyc"))
		assert.True(t, te.exists("src/__pycache__/survive.pyc"))
		assert.True(t, te.exists("src/survive.bak"))
	})

	t.Run("custom patterns including wildcard require --yes", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/auto.json", `{"cleanup":{"patterns":["*"]}}`)
		te.write("src/keep.go", "package src\n")
		require.Equal(t, 1, te.app.cmdClean(te.root))
		assert.Contains(t, te.stderr.String(), "non-default patterns")
		assert.Contains(t, te.stderr.String(), "*")
		assert.True(t, te.exists("src/keep.go"))

		require.Equal(t, 0, te.app.cmdClean(te.root, "--yes"))
		assert.False(t, te.exists("src/keep.go"))
		assert.True(t, te.exists("icm/auto.json"))
	})

	t.Run("cleanup.enabled false keeps files and prints disabled", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/auto.json", `{"cleanup":{"enabled":false}}`)
		te.write("src/a.bak", "x")

		require.Equal(t, 0, te.app.cmdClean(te.root))
		assert.Contains(t, te.stdout.String(), "cleanup: disabled")
		assert.True(t, te.exists("src/a.bak"))

		removed, cleanupErrs, err := te.app.cleanRoot(te.root)
		require.NoError(t, err)
		assert.Empty(t, removed)
		assert.Empty(t, cleanupErrs)
		assert.True(t, te.exists("src/a.bak"))
	})

	t.Run("empty configured patterns fall back to defaults", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/auto.json", `{"cleanup":{"patterns":[]}}`)
		te.write("src/a.bak", "x")
		te.write("src/a.pyc", "x")
		te.write("src/.DS_Store", "x")
		te.write("src/__pycache__/b.pyc", "x")

		require.Equal(t, 0, te.app.cmdClean(te.root))
		assert.False(t, te.exists("src/a.bak"))
		assert.False(t, te.exists("src/a.pyc"))
		assert.False(t, te.exists("src/.DS_Store"))
		assert.False(t, te.exists("src/__pycache__"))
	})
}

// faultFS injects cleanup failures for specific paths while delegating all
// other calls to the wrapped filesystem.
type faultFS struct {
	fileSystem
	removeErr  map[string]error
	readDirErr map[string]error
	walkErr    map[string]error
}

func (f faultFS) Remove(name string) error {
	if err := f.removeErr[name]; err != nil {
		return err
	}
	return f.fileSystem.Remove(name)
}

func (f faultFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := f.readDirErr[name]; err != nil {
		return nil, err
	}
	return f.fileSystem.ReadDir(name)
}

func (f faultFS) WalkDir(root string, fn fs.WalkDirFunc) error {
	return f.fileSystem.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ferr := f.walkErr[p]; ferr != nil {
			err = ferr
		}
		return fn(p, d, err)
	})
}

func TestCleanupDirectoryPatternsRespectProtectedPaths(t *testing.T) {
	t.Run("protected descendants block directory removal", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/auto.json", `{"cleanup":{"patterns":["graphify-out"],"remove_empty_dirs":false}}`)
		te.write("graphify-out/memory/LESSONS.md", "lesson")
		te.write("graphify-out/auto/audit.log", "{}")
		te.write("graphify-out/auto.lock", "pid=1\n")
		te.write("graphify-out/tmp.bak", "x")

		require.Equal(t, 0, te.app.cmdClean(te.root, "--yes"))
		assert.True(t, te.exists("graphify-out/memory/LESSONS.md"))
		assert.True(t, te.exists("graphify-out/auto/audit.log"))
		assert.True(t, te.exists("graphify-out/auto.lock"))
		assert.True(t, te.exists("graphify-out/tmp.bak"))
	})

	t.Run("excluded descendants block directory removal", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/auto.json", `{"cleanup":{"patterns":["foo"],"exclude":["foo/keep"],"remove_empty_dirs":false}}`)
		te.write("foo/keep/file.txt", "keep")
		te.write("foo/other.txt", "x")

		require.Equal(t, 0, te.app.cmdClean(te.root, "--yes"))
		assert.True(t, te.exists("foo/keep/file.txt"))
		assert.True(t, te.exists("foo/other.txt"))
	})
}

func TestCleanupProtectsLockFiles(t *testing.T) {
	te := newTestEnv(t)
	te.write("graphify-out/auto.lock", "pid=1\n")
	te.write("graphify-out/auto.lock.stale.old", "stale\n")
	opts := defaultCleanupOptions()
	opts.patterns = []string{"*.lock", "*.old", "*"}
	opts.now = te.app.now()

	removed, cleanupErrs, err := te.app.cleanRootWithOptions(te.root, opts)
	require.NoError(t, err)
	assert.Empty(t, cleanupErrs)
	assert.Empty(t, removed)
	assert.True(t, te.exists("graphify-out/auto.lock"))
	assert.True(t, te.exists("graphify-out/auto.lock.stale.old"))
}

func TestCleanupCollectsPerPathErrors(t *testing.T) {
	t.Run("remove error keeps the path and records the error", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("src/good.bak", "x")
		te.write("src/locked.bak", "x")
		locked := te.path("src/locked.bak")
		te.app.fs = faultFS{
			fileSystem: te.app.fs,
			removeErr:  map[string]error{locked: errors.New("permission denied")},
		}

		removed, cleanupErrs, err := te.app.cleanRoot(te.root)
		require.NoError(t, err)
		assert.Contains(t, removed, te.path("src/good.bak"))
		assert.False(t, te.exists("src/good.bak"))
		assert.True(t, te.exists("src/locked.bak"))
		require.Len(t, cleanupErrs, 1)
		assert.Contains(t, cleanupErrs[0], "cleanup remove")
		assert.Contains(t, cleanupErrs[0], locked)
		assert.Contains(t, cleanupErrs[0], "permission denied")
	})

	t.Run("directory read error is recorded", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir("empty")
		empty := te.path("empty")
		te.app.fs = faultFS{
			fileSystem: te.app.fs,
			readDirErr: map[string]error{empty: errors.New("read denied")},
		}

		removed, cleanupErrs, err := te.app.cleanRoot(te.root)
		require.NoError(t, err)
		assert.Empty(t, removed)
		require.Len(t, cleanupErrs, 1)
		assert.Contains(t, cleanupErrs[0], "cleanup read directory")
		assert.Contains(t, cleanupErrs[0], empty)
	})

	t.Run("walk error is recorded and other paths still clean", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("src/a.bak", "x")
		te.write("top.bak", "x")
		src := te.path("src")
		te.app.fs = faultFS{
			fileSystem: te.app.fs,
			walkErr:    map[string]error{src: errors.New("permission denied")},
		}

		removed, cleanupErrs, err := te.app.cleanRoot(te.root)
		require.NoError(t, err)
		assert.Contains(t, removed, te.path("top.bak"))
		assert.False(t, te.exists("top.bak"))
		assert.True(t, te.exists("src/a.bak"))
		require.Len(t, cleanupErrs, 1)
		assert.Contains(t, cleanupErrs[0], "cleanup walk")
		assert.Contains(t, cleanupErrs[0], src)
	})

	t.Run("icm clean exits non-zero on partial cleanup", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("src/good.bak", "x")
		te.write("src/locked.bak", "x")
		locked := te.path("src/locked.bak")
		te.app.fs = faultFS{
			fileSystem: te.app.fs,
			removeErr:  map[string]error{locked: errors.New("permission denied")},
		}

		require.Equal(t, 1, te.app.cmdClean(te.root))
		assert.Contains(t, te.stdout.String(), "Auto-cleanup removed 1 stale artifact(s):")
		assert.Contains(t, te.stderr.String(), "permission denied")
		assert.True(t, te.exists("src/locked.bak"))
	})
}
