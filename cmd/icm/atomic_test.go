package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type flakyRenameFS struct {
	fileSystem
	fails int
	calls int
}

func (f *flakyRenameFS) Rename(oldpath, newpath string) error {
	f.calls++
	if f.calls <= f.fails {
		return errors.New("Access is denied.")
	}
	return f.fileSystem.Rename(oldpath, newpath)
}

func TestWriteFileAtomicRetriesRenameOnWindows(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "LESSONS.md")
	fs := &flakyRenameFS{fileSystem: osFS{}, fails: 2}
	a := &app{fs: fs, goos: "windows"}
	require.NoError(t, a.writeFileAtomic(path, []byte("hello\n"), 0o644))
	require.Equal(t, 3, fs.calls)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "hello\n", string(data))
}

func TestWriteFileAtomicNoRenameRetryOffWindows(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "LESSONS.md")
	fs := &flakyRenameFS{fileSystem: osFS{}, fails: 1}
	a := &app{fs: fs, goos: "linux"}
	require.Error(t, a.writeFileAtomic(path, []byte("hello\n"), 0o644))
	require.Equal(t, 1, fs.calls)
}
