package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/require"
)

// fileInfoDirEntry adapts os.FileInfo to fs.DirEntry for the afero adapter.
type fileInfoDirEntry struct{ os.FileInfo }

func (e fileInfoDirEntry) Type() fs.FileMode          { return e.Mode().Type() }
func (e fileInfoDirEntry) Info() (fs.FileInfo, error) { return e.FileInfo, nil }

// aferoFS adapts afero.Fs to the CLI's fileSystem interface.
type aferoFS struct{ fs afero.Fs }

func (a aferoFS) Stat(name string) (os.FileInfo, error)        { return a.fs.Stat(name) }
func (a aferoFS) MkdirAll(path string, perm os.FileMode) error { return a.fs.MkdirAll(path, perm) }
func (a aferoFS) ReadFile(name string) ([]byte, error)         { return afero.ReadFile(a.fs, name) }
func (a aferoFS) WriteFile(name string, data []byte, perm os.FileMode) error {
	return afero.WriteFile(a.fs, name, data, perm)
}
func (a aferoFS) CreateExclusive(name string, data []byte, perm os.FileMode) error {
	f, err := a.fs.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = a.fs.Remove(name)
		return writeErr
	}
	if closeErr != nil {
		_ = a.fs.Remove(name)
		return closeErr
	}
	return nil
}
func (a aferoFS) Remove(name string) error    { return a.fs.Remove(name) }
func (a aferoFS) RemoveAll(path string) error { return a.fs.RemoveAll(path) }
func (a aferoFS) Rename(oldpath, newpath string) error {
	// Rename on afero needs both paths in the same in-memory filesystem. Copy
	// the bytes first so a rename never silently leaves the old file behind.
	// Keep the source mode, as a real rename does.
	data, err := afero.ReadFile(a.fs, oldpath)
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if info, statErr := a.fs.Stat(oldpath); statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := a.fs.MkdirAll(filepath.Dir(newpath), 0o755); err != nil {
		return err
	}
	if err := afero.WriteFile(a.fs, newpath, data, mode); err != nil {
		return err
	}
	_ = a.fs.Remove(oldpath)
	return nil
}
func (a aferoFS) ReadDir(name string) ([]fs.DirEntry, error) {
	infos, err := afero.ReadDir(a.fs, name)
	if err != nil {
		return nil, err
	}
	entries := make([]fs.DirEntry, len(infos))
	for i, info := range infos {
		entries[i] = fileInfoDirEntry{info}
	}
	return entries, nil
}
func (a aferoFS) WalkDir(root string, fn fs.WalkDirFunc) error {
	return afero.Walk(a.fs, root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return fn(path, nil, err)
		}
		return fn(path, fileInfoDirEntry{info}, nil)
	})
}

type recordedCommand struct {
	name string
	args []string
}

type testEnv struct {
	t        *testing.T
	app      *app
	stdout   *bytes.Buffer
	stderr   *bytes.Buffer
	root     string
	home     string
	env      map[string]string
	commands []recordedCommand
}

// aiSetupCommandWith configures the command provider and adds fixed provider
// arguments such as a reply and a prompt file.
func aiSetupCommandWith(t *testing.T, te *testEnv, mode string, providerArgs []string) {
	t.Helper()
	te.clearOutput()
	argv := []string{"ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", mode}
	argv = append(argv, providerArgs...)
	require.Equal(t, 0, te.run(argv...), "setup failed: %s", te.stderr.String())
}

// aiSetupReply configures the command provider with a fixed reply.
func aiSetupReply(t *testing.T, te *testEnv, mode, reply string) {
	t.Helper()
	// The CLI forwards provider flags through --arg, so the fake provider sees
	// --reply and the reply text in that order.
	aiSetupCommandWith(t, te, mode, []string{"--arg", "--reply", "--arg", reply})
}

type testEnvOption func(*testEnv)

// newTestEnv builds an app backed by an in-memory filesystem and deterministic
// time, environment, home directory, and command output.
func newTestEnv(t *testing.T, opts ...testEnvOption) *testEnv {
	t.Helper()
	base := t.TempDir()
	te := &testEnv{
		t:      t,
		root:   filepath.Join(base, "repo"),
		home:   filepath.Join(base, "home"),
		env:    map[string]string{"ICM_SKIP_GRAPH": "1"},
		stdout: &bytes.Buffer{},
		stderr: &bytes.Buffer{},
	}
	te.app = &app{
		fs:       aferoFS{afero.NewMemMapFs()},
		getenv:   func(k string) string { return te.env[k] },
		lookPath: func(string) (string, error) { return "", os.ErrNotExist },
		runCmd: func(name string, args ...string) error {
			te.commands = append(te.commands, recordedCommand{name, append([]string(nil), args...)})
			return nil
		},
		runOutput: func(name string, args ...string) ([]byte, error) {
			te.commands = append(te.commands, recordedCommand{name, append([]string(nil), args...)})
			if name == "git" && len(args) >= 2 && args[len(args)-2] == "ls-files" {
				return nil, nil
			}
			return nil, os.ErrNotExist
		},
		processAlive: func(pid int) bool { return pid == 1 || pid == os.Getpid() },
		homeDir:      func() (string, error) { return te.home, nil },
		now:          func() time.Time { return time.Date(2026, 12, 16, 10, 30, 0, 0, time.UTC) },
		getwd:        func() (string, error) { return te.root, nil },
		getppid:      func() int { return 1 },
		goos:         runtime.GOOS,
		stdout:       te.stdout,
		stderr:       te.stderr,
	}
	for _, opt := range opts {
		opt(te)
	}
	return te
}

func (te *testEnv) path(rel string) string {
	if filepath.IsAbs(rel) {
		return filepath.Clean(rel)
	}
	return filepath.Join(te.root, filepath.FromSlash(rel))
}

func (te *testEnv) mkdir(rel string) {
	te.t.Helper()
	require.NoError(te.t, te.app.fs.MkdirAll(te.path(rel), 0o755))
}

func (te *testEnv) write(rel, content string) {
	te.writeMode(rel, content, 0o644)
}

func (te *testEnv) writeMode(rel, content string, mode os.FileMode) {
	te.t.Helper()
	p := te.path(rel)
	require.NoError(te.t, te.app.fs.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(te.t, te.app.fs.WriteFile(p, []byte(content), mode))
}

func (te *testEnv) read(rel string) string {
	te.t.Helper()
	data, err := te.app.fs.ReadFile(te.path(rel))
	require.NoError(te.t, err)
	return string(data)
}

func (te *testEnv) exists(rel string) bool {
	_, err := te.app.fs.Stat(te.path(rel))
	return err == nil
}

func (te *testEnv) run(args ...string) int {
	return te.app.run(args)
}

func (te *testEnv) clearOutput() {
	te.stdout.Reset()
	te.stderr.Reset()
}

func (te *testEnv) commandsNamed(name string) []recordedCommand {
	var out []recordedCommand
	for _, c := range te.commands {
		if c.name == name {
			out = append(out, c)
		}
	}
	return out
}
