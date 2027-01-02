package main

import (
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// fileSystem is the small set of filesystem operations the CLI needs.
// Production uses osFS; tests can use an in-memory implementation.
type fileSystem interface {
	Stat(name string) (os.FileInfo, error)
	MkdirAll(path string, perm os.FileMode) error
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm os.FileMode) error
	CreateExclusive(name string, data []byte, perm os.FileMode) error
	Remove(name string) error
	RemoveAll(path string) error
	Rename(oldpath, newpath string) error
	ReadDir(name string) ([]fs.DirEntry, error)
	WalkDir(root string, fn fs.WalkDirFunc) error
}

type osFS struct{}

func (osFS) Stat(name string) (os.FileInfo, error)        { return os.Stat(name) }
func (osFS) MkdirAll(path string, perm os.FileMode) error { return os.MkdirAll(path, perm) }
func (osFS) ReadFile(name string) ([]byte, error)         { return os.ReadFile(name) }
func (osFS) WriteFile(name string, data []byte, perm os.FileMode) error {
	return os.WriteFile(name, data, perm)
}
func (osFS) CreateExclusive(name string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(name)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(name)
		return closeErr
	}
	return nil
}
func (osFS) Remove(name string) error                     { return os.Remove(name) }
func (osFS) RemoveAll(path string) error                  { return os.RemoveAll(path) }
func (osFS) Rename(oldpath, newpath string) error         { return os.Rename(oldpath, newpath) }
func (osFS) ReadDir(name string) ([]fs.DirEntry, error)   { return os.ReadDir(name) }
func (osFS) WalkDir(root string, fn fs.WalkDirFunc) error { return filepath.WalkDir(root, fn) }

// app holds the OS dependencies used by the CLI. Production code uses newApp;
// tests replace fields with fakes or an in-memory filesystem.
type app struct {
	fs               fileSystem
	getenv           func(string) string
	lookPath         func(string) (string, error)
	runCmd           func(name string, args ...string) error
	runOutput        func(name string, args ...string) ([]byte, error)
	httpGet          func(url string) ([]byte, error)
	processAlive     func(pid int) bool
	homeDir          func() (string, error)
	now              func() time.Time
	getwd            func() (string, error)
	getppid          func() int
	goos             string
	stdin            io.Reader
	stdout           io.Writer
	stderr           io.Writer
	mcpClientName    string
	mcpClientVersion string
}

// writeFileAtomic writes data to a temporary file next to path and renames it
// into place, so readers never see a partial write.
func (a *app) writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := a.fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		suffix = [6]byte{}
	}
	tmp := fmt.Sprintf("%s.icm-tmp.%x", path, suffix)
	if err := a.fs.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := a.renameIntoPlace(tmp, path); err != nil {
		_ = a.fs.Remove(tmp)
		return err
	}
	return nil
}

// renameIntoPlace replaces path with tmp. On Windows, replacing a file that
// another process is reading fails with access denied or sharing violation, so
// retry briefly while the reader closes its handle.
func (a *app) renameIntoPlace(tmp, path string) error {
	err := a.fs.Rename(tmp, path)
	if err == nil || a.goos != "windows" {
		return err
	}
	for delay := 20 * time.Millisecond; delay <= 320*time.Millisecond && err != nil; delay *= 2 {
		time.Sleep(delay)
		err = a.fs.Rename(tmp, path)
	}
	return err
}

// appNow is the default clock. ICM_NOW (RFC 3339) pins the time for
// deterministic tests and screenshots. Invalid values are ignored.
func appNow() time.Time {
	if v := strings.TrimSpace(os.Getenv("ICM_NOW")); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
	}
	return time.Now()
}

func newApp() *app {
	return &app{
		fs:       osFS{},
		getenv:   os.Getenv,
		lookPath: exec.LookPath,
		runCmd: func(name string, args ...string) error {
			return exec.Command(name, args...).Run()
		},
		runOutput: func(name string, args ...string) ([]byte, error) {
			return exec.Command(name, args...).Output()
		},
		processAlive: isProcessAlive,
		homeDir:      os.UserHomeDir,
		now:          appNow,
		getwd:        os.Getwd,
		getppid:      os.Getppid,
		goos:         runtime.GOOS,
		stdin:        os.Stdin,
		stdout:       os.Stdout,
		stderr:       os.Stderr,
	}
}
