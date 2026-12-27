package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetectFromEnv(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"claude env", map[string]string{"CLAUDECODE": "1"}, "claude"},
		{"claude entrypoint", map[string]string{"CLAUDE_CODE_ENTRYPOINT": "cli"}, "claude"},
		{"claude code", map[string]string{"CLAUDE_CODE": "1"}, "claude"},
		{"cursor trace", map[string]string{"CURSOR_TRACE_ID": "abc"}, "cursor"},
		{"cursor agent", map[string]string{"CURSOR_AGENT": "1"}, "cursor"},
		{"cursor term", map[string]string{"TERM_PROGRAM": "cursor"}, "cursor"},
		{"cursor term case-insensitive", map[string]string{"TERM_PROGRAM": "Cursor"}, "cursor"},
		{"codex home", map[string]string{"CODEX_HOME": "/tmp/x"}, "codex"},
		{"codex sandbox", map[string]string{"CODEX_SANDBOX": "1"}, "codex"},
		{"codex thread", map[string]string{"CODEX_THREAD_ID": "t"}, "codex"},
		{"codex npm", map[string]string{"CODEX_MANAGED_BY_NPM": "1"}, "codex"},
		{"gemini cli", map[string]string{"GEMINI_CLI": "1"}, "gemini"},
		{"gemini version", map[string]string{"GEMINI_CLI_VERSION": "1"}, "gemini"},
		{"gemini session", map[string]string{"GCLI_SESSION_ID": "s"}, "gemini"},
		{"vscode term", map[string]string{"TERM_PROGRAM": "vscode"}, "vscode"},
		{"vscode term case-insensitive", map[string]string{"TERM_PROGRAM": "VSCode"}, "vscode"},
		{"vscode pid", map[string]string{"VSCODE_PID": "123"}, "vscode"},
		{"vscode ipc hook", map[string]string{"VSCODE_IPC_HOOK": "/tmp/x"}, "vscode"},
		{"vscode ipc hook cli", map[string]string{"VSCODE_IPC_HOOK_CLI": "/tmp/x"}, "vscode"},
		{"vscode cwd", map[string]string{"VSCODE_CWD": "/tmp"}, "vscode"},
		{"no hints", map[string]string{}, ""},
		{"unrelated env", map[string]string{"TERM_PROGRAM": "iTerm.app"}, ""},
		{"claude wins over cursor", map[string]string{"CLAUDECODE": "1", "CURSOR_TRACE_ID": "x"}, "claude"},
		{"cursor wins over codex", map[string]string{"CURSOR_TRACE_ID": "x", "CODEX_HOME": "/x"}, "cursor"},
		{"codex wins over gemini", map[string]string{"CODEX_HOME": "/x", "GEMINI_CLI": "1"}, "codex"},
		{"cursor wins over vscode", map[string]string{"TERM_PROGRAM": "vscode", "CURSOR_TRACE_ID": "x"}, "cursor"},
		{"gemini wins over vscode", map[string]string{"TERM_PROGRAM": "vscode", "GEMINI_CLI": "1"}, "gemini"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := detectFromEnv(func(k string) string { return c.env[k] })
			assert.Equal(t, c.want, got)
		})
	}
}

func TestDetectProcessHintPosix(t *testing.T) {
	te := newTestEnv(t)
	te.app.goos = "linux"
	te.app.getppid = func() int { return 200 }
	te.app.runOutput = func(name string, args ...string) ([]byte, error) {
		require.Equal(t, "ps", name)
		joined := strings.Join(args, " ")
		switch joined {
		case "-o comm= -p 200":
			return []byte("node\n"), nil
		case "-o ppid= -p 200":
			return []byte("100\n"), nil
		case "-o comm= -p 100":
			return []byte("/Applications/Claude.app/Contents/MacOS/claude\n"), nil
		}
		return nil, errors.New("unexpected ps call: " + joined)
	}
	assert.Equal(t, "claude", te.app.detectProcessHint())
}

func TestDetectProcessHintWindows(t *testing.T) {
	te := newTestEnv(t)
	te.app.goos = "windows"
	te.app.getppid = func() int { return 42 }
	te.app.runOutput = func(name string, args ...string) ([]byte, error) {
		require.Equal(t, "tasklist", name)
		assert.Equal(t, []string{"/FI", "PID eq 42", "/FO", "CSV", "/NH"}, args)
		return []byte("\"codex.exe\",\"1234\",\"Console\",\"1\",\"10,000 K\"\n"), nil
	}
	assert.Equal(t, "codex", te.app.detectProcessHint())
}

func TestDetectProcessHintNoMatchAndStops(t *testing.T) {
	t.Run("stops on cycle", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "linux"
		te.app.getppid = func() int { return 50 }
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			if strings.Contains(strings.Join(args, " "), "comm=") {
				return []byte("sh\n"), nil
			}
			return []byte("50\n"), nil
		}
		assert.Equal(t, "", te.app.detectProcessHint())
	})

	t.Run("stops at init", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "linux"
		te.app.getppid = func() int { return 50 }
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			if strings.Contains(strings.Join(args, " "), "comm=") {
				return []byte("sh\n"), nil
			}
			return []byte("1\n"), nil
		}
		assert.Equal(t, "", te.app.detectProcessHint())
	})

	t.Run("only walks five parents", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "linux"
		te.app.getppid = func() int { return 10 }
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			joined := strings.Join(args, " ")
			if strings.Contains(joined, "comm=") {
				if strings.HasSuffix(joined, " 5") {
					return []byte("claude\n"), nil
				}
				return []byte("sh\n"), nil
			}
			fields := strings.Fields(joined)
			pid, err := strconv.Atoi(fields[len(fields)-1])
			if err != nil {
				return nil, err
			}
			return []byte(strconv.Itoa(pid-1) + "\n"), nil
		}
		assert.Equal(t, "", te.app.detectProcessHint())
	})

	t.Run("output errors are ignored", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "linux"
		te.app.getppid = func() int { return 50 }
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return nil, os.ErrPermission
		}
		assert.Equal(t, "", te.app.detectProcessHint())
	})
}

func TestDetectProcessHintVSCode(t *testing.T) {
	cases := []struct {
		name    string
		goos    string
		process string
		want    string
	}{
		{"macos app", "darwin", "/Applications/Visual Studio Code.app/Contents/MacOS/Code", "vscode"},
		{"macos helper", "darwin", "/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/Code Helper", "vscode"},
		{"linux code", "linux", "/usr/share/code/code", "vscode"},
		{"linux insiders", "linux", "code-insiders", "vscode"},
		{"windows code", "windows", "Code.exe", "vscode"},
		{"opencode is not vscode", "linux", "opencode", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			te := newTestEnv(t)
			te.app.goos = c.goos
			te.app.getppid = func() int { return 200 }
			if c.goos == "windows" {
				te.app.runOutput = func(name string, args ...string) ([]byte, error) {
					require.Equal(t, "tasklist", name)
					return []byte("\"" + c.process + "\",\"1234\",\"Console\",\"1\",\"10,000 K\"\n"), nil
				}
			} else {
				te.app.runOutput = func(name string, args ...string) ([]byte, error) {
					require.Equal(t, "ps", name)
					joined := strings.Join(args, " ")
					switch joined {
					case "-o comm= -p 200":
						return []byte(c.process + "\n"), nil
					case "-o ppid= -p 200":
						return []byte("1\n"), nil
					}
					return nil, errors.New("unexpected ps call: " + joined)
				}
			}
			assert.Equal(t, c.want, te.app.detectProcessHint())
		})
	}
}

func TestProcessNameAndParentPID(t *testing.T) {
	t.Run("posix values", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "linux"
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return []byte("  /usr/bin/cursor  \n"), nil
		}
		assert.Equal(t, "/usr/bin/cursor", te.app.processName(7))

		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return []byte(" 123 \n"), nil
		}
		assert.Equal(t, 123, te.app.parentPID(7))

		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return []byte("not-a-number\n"), nil
		}
		assert.Equal(t, 0, te.app.parentPID(7))

		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return nil, errors.New("ps failed")
		}
		assert.Equal(t, "", te.app.processName(7))
		assert.Equal(t, 0, te.app.parentPID(7))
	})

	t.Run("windows values", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "windows"
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return []byte("\"Claude.exe\",\"1\",\"Console\",\"1\",\"1 K\"\n"), nil
		}
		assert.Equal(t, "Claude.exe", te.app.processName(7))
		assert.Equal(t, 0, te.app.parentPID(7))

		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return []byte("INFO: No tasks are running which match the specified criteria.\n"), nil
		}
		assert.Equal(t, "", te.app.processName(7))

		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return []byte(""), nil
		}
		assert.Equal(t, "", te.app.processName(7))

		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			return nil, errors.New("tasklist failed")
		}
		assert.Equal(t, "", te.app.processName(7))
	})
}

func TestDetectHarnessRuntime(t *testing.T) {
	t.Run("env wins over process", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "linux"
		te.env["CLAUDECODE"] = "1"
		te.app.getppid = func() int { return 50 }
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			if strings.Contains(strings.Join(args, " "), "comm=") {
				return []byte("cursor\n"), nil
			}
			return []byte("1\n"), nil
		}
		assert.Equal(t, "claude", te.app.detectHarnessRuntime())
	})

	t.Run("process hint when env empty", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.goos = "linux"
		te.app.getppid = func() int { return 50 }
		te.app.runOutput = func(name string, args ...string) ([]byte, error) {
			if strings.Contains(strings.Join(args, " "), "comm=") {
				return []byte("gemini\n"), nil
			}
			return []byte("1\n"), nil
		}
		assert.Equal(t, "gemini", te.app.detectHarnessRuntime())
	})

	t.Run("unknown fallback", func(t *testing.T) {
		te := newTestEnv(t)
		assert.Equal(t, "unknown", te.app.detectHarnessRuntime())
	})
}

func TestRuleFileFor(t *testing.T) {
	cases := map[string]string{
		"claude":  "CLAUDE.md",
		"gemini":  "GEMINI.md",
		"cursor":  cursorRulePath,
		"codex":   "AGENTS.md",
		"vscode":  copilotInstructionsPath,
		"agents":  "AGENTS.md",
		"unknown": "AGENTS.md",
		"":        "AGENTS.md",
	}
	for harness, want := range cases {
		assert.Equal(t, want, ruleFileFor(harness), harness)
	}
}

func TestWriteIfMissing(t *testing.T) {
	te := newTestEnv(t)
	p := te.path("nested/dir/file.txt")

	created, err := te.app.writeIfMissing(p, []byte("one"), 0o644)
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, "one", te.read("nested/dir/file.txt"))

	created, err = te.app.writeIfMissing(p, []byte("two"), 0o644)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, "one", te.read("nested/dir/file.txt"))

	t.Run("write error", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		_, err := te.app.writeIfMissing(te.path("x.txt"), []byte("x"), 0o644)
		assert.Error(t, err)
	})
}

func TestEnsureRuleFiles(t *testing.T) {
	te := newTestEnv(t)
	created, err := te.app.ensureRuleFiles(te.root)
	require.NoError(t, err)
	assert.Equal(t, []string{"AGENTS.md", "ICM_RULES.md", "CLAUDE.md", "GEMINI.md", "SKILL.md", "HARNESSES.md", cursorRulePath, copilotInstructionsPath}, created)
	for _, rel := range created {
		assert.True(t, te.exists(rel), rel)
	}
	created, err = te.app.ensureRuleFiles(te.root)
	require.NoError(t, err)
	assert.Empty(t, created)
}

func TestCmdInit(t *testing.T) {
	t.Run("creates all files for agents", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		assert.Contains(t, te.stdout.String(), "Initialized icm-agent-memory in")
		assert.Contains(t, te.stdout.String(), "Created:")
		for _, f := range icmFolders {
			assert.True(t, te.exists(filepath.ToSlash(filepath.Join("icm", f.name, "CONTEXT.md"))))
		}
		for _, rel := range []string{"graphify-out/memory/LESSONS.md", "AGENTS.md", "ICM_RULES.md", "CLAUDE.md", "GEMINI.md", "SKILL.md", "HARNESSES.md", cursorRulePath, copilotInstructionsPath} {
			assert.True(t, te.exists(rel), rel)
		}
		embedded, err := embeddedAsset("AGENTS.md")
		require.NoError(t, err)
		assert.Equal(t, string(embedded), te.read("AGENTS.md"))
		assert.Contains(t, te.stdout.String(), "Next: run 'icm doctor'")
	})

	t.Run("is idempotent and never overwrites", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		te.write("AGENTS.md", "custom content")

		te.clearOutput()
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness=agents"}))
		assert.Equal(t, "custom content", te.read("AGENTS.md"))
		assert.Contains(t, te.stdout.String(), "All files already exist. Nothing overwritten.")
	})

	t.Run("auto harness uses env and skips claude skill without ~/.claude", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		te.env["CLAUDECODE"] = "1"
		require.Equal(t, 0, te.app.cmdInit(te.root, nil))
		assert.Contains(t, te.stdout.String(), "connected: claude")
		assert.Contains(t, te.stdout.String(), "global skill: skipped")
		assert.False(t, te.exists(filepath.Join(te.home, ".claude")))
	})

	t.Run("claude init skips global skill even when ~/.claude exists", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		te.write(filepath.Join(te.home, ".claude", "existing"), "yes")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "claude"}))
		skill := te.path(filepath.Join(te.home, ".claude", "skills", "icm-guide", "SKILL.md"))
		assert.False(t, te.exists(skill))
		assert.Contains(t, te.stdout.String(), "global skill: skipped")
	})

	t.Run("auto falls back to agents when unknown", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "auto"}))
		assert.Contains(t, te.stdout.String(), "connected: agents")
	})

	t.Run("unknown argument", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 2, te.app.cmdInit(te.root, []string{"--bogus"}))
		assert.Contains(t, te.stderr.String(), "unknown argument: --bogus")
	})

	t.Run("missing harness value", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 2, te.app.cmdInit(te.root, []string{"--harness"}))
	})

	t.Run("unknown harness value", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 2, te.app.cmdInit(te.root, []string{"--harness", "bogus"}))
		assert.Contains(t, te.stderr.String(), "unknown harness: bogus")
		assert.False(t, te.exists("icm/01-problem/CONTEXT.md"), "invalid input must not create files")
	})

	t.Run("does not initialize a nested repo inside an initialized parent", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		te.mkdir("src/auth")
		te.write("src/auth/README.md", "auth docs")
		te.clearOutput()
		require.Equal(t, 0, te.app.cmdInit(te.path("src/auth"), []string{"--harness", "vscode"}))
		assert.Contains(t, te.stdout.String(), "Already initialized icm-agent-memory in")
		assert.False(t, te.exists("src/auth/icm"), "must not create a nested icm folder")
		assert.False(t, te.exists("src/auth/AGENTS.md"))
		assert.False(t, te.exists("src/auth/.github/copilot-instructions.md"))
	})

	t.Run("force re-runs setup without overwriting existing files", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".")
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		te.write("AGENTS.md", "custom content")
		te.clearOutput()
		require.Equal(t, 0, te.app.cmdInit(te.root, []string{"--harness", "agents", "--force"}))
		assert.Equal(t, "custom content", te.read("AGENTS.md"))
		assert.Contains(t, te.stdout.String(), "All files already exist. Nothing overwritten.")
	})

	t.Run("write failure", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		require.Equal(t, 1, te.app.cmdInit(te.root, []string{"--harness", "agents"}))
		assert.NotEmpty(t, te.stderr.String())
	})
}

func TestCmdConnect(t *testing.T) {
	t.Run("cursor creates rule and AGENTS", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"cursor"}, false))
		assert.True(t, te.exists(cursorRulePath))
		assert.True(t, te.exists("AGENTS.md"))
		assert.Contains(t, te.stdout.String(), "connected: cursor")
	})

	t.Run("codex and agents create AGENTS", func(t *testing.T) {
		for _, h := range []string{"codex", "agents"} {
			te := newTestEnv(t)
			require.Equal(t, 0, te.app.cmdConnect(te.root, []string{h}, false))
			assert.True(t, te.exists("AGENTS.md"))
			assert.Contains(t, te.stdout.String(), "connected: "+h)
		}
	})

	t.Run("gemini creates GEMINI", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"gemini"}, false))
		assert.True(t, te.exists("GEMINI.md"))
	})

	t.Run("vscode creates AGENTS and Copilot instructions", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"vscode"}, false))
		assert.True(t, te.exists("AGENTS.md"))
		assert.True(t, te.exists(copilotInstructionsPath))
		embedded, err := embeddedAsset(copilotInstructionsPath)
		require.NoError(t, err)
		assert.Equal(t, string(embedded), te.read(copilotInstructionsPath))
		assert.Contains(t, te.stdout.String(), "connected: vscode")
		assert.Contains(t, te.stdout.String(), filepath.FromSlash(copilotInstructionsPath))
	})

	t.Run("claude skips global skill by default", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"claude"}, false))
		assert.True(t, te.exists("CLAUDE.md"))
		skill := te.path(filepath.Join(te.home, ".claude", "skills", "icm-guide", "SKILL.md"))
		assert.False(t, te.exists(skill))
		assert.Contains(t, te.stdout.String(), "global skill: skipped")
	})

	t.Run("claude copies skill with explicit global opt-in", func(t *testing.T) {
		te := newTestEnv(t)
		te.write(filepath.Join(te.home, ".claude", "existing"), "yes")
		require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"claude", "--with-global"}, false))
		assert.True(t, te.exists("CLAUDE.md"))
		skill := te.path(filepath.Join(te.home, ".claude", "skills", "icm-guide", "SKILL.md"))
		assert.True(t, te.exists(skill))
	})

	t.Run("claude keeps an existing global skill file", func(t *testing.T) {
		te := newTestEnv(t)
		te.write(filepath.Join(te.home, ".claude", "skills", "icm-guide", "SKILL.md"), "custom skill\n")
		require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"claude", "--with-global"}, false))
		skill := te.path(filepath.Join(te.home, ".claude", "skills", "icm-guide", "SKILL.md"))
		assert.Equal(t, "custom skill\n", te.read(skill))
		assert.Contains(t, te.stdout.String(), "existing file kept")
	})

	t.Run("auto uses detected harness", func(t *testing.T) {
		te := newTestEnv(t)
		te.env["GEMINI_CLI"] = "1"
		require.Equal(t, 0, te.app.cmdConnect(te.root, nil, false))
		assert.True(t, te.exists("GEMINI.md"))
		assert.Contains(t, te.stdout.String(), "connected: gemini")
	})

	t.Run("auto unknown falls back to agents", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.app.cmdConnect(te.root, []string{"auto"}, false))
		assert.True(t, te.exists("AGENTS.md"))
	})

	t.Run("unknown harness", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 2, te.app.cmdConnect(te.root, []string{"nope"}, false))
		assert.Contains(t, te.stderr.String(), "unknown harness: nope")
	})

	t.Run("home directory error", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.homeDir = func() (string, error) { return "", os.ErrPermission }
		require.Equal(t, 1, te.app.cmdConnect(te.root, []string{"claude", "--with-global"}, false))
		assert.Contains(t, te.stderr.String(), "error:")
	})

	t.Run("write failure", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.fs = aferoFS{afero.NewReadOnlyFs(afero.NewMemMapFs())}
		require.Equal(t, 1, te.app.cmdConnect(te.root, []string{"agents"}, false))
	})
}

func TestCmdSession(t *testing.T) {
	t.Run("no lessons yet", func(t *testing.T) {
		te := newTestEnv(t)
		te.write("icm/01-problem/CONTEXT.md", "ctx")
		require.Equal(t, 0, te.app.cmdSession(te.root))
		out := te.stdout.String()
		assert.Contains(t, out, "=== icm session ===")
		assert.Contains(t, out, "harness: unknown")
		assert.Contains(t, out, "rule file: AGENTS.md")
		assert.Contains(t, out, "(no lessons yet)")
		assert.Contains(t, out, "  01-problem/CONTEXT.md")
		assert.NotContains(t, out, "02-planning/CONTEXT.md")
	})

	t.Run("shows detected harness and last thirty lines", func(t *testing.T) {
		te := newTestEnv(t)
		te.env["CURSOR_TRACE_ID"] = "x"
		var b strings.Builder
		for i := 0; i < 40; i++ {
			b.WriteString("line-" + strconv.Itoa(i) + "\n")
		}
		te.write("graphify-out/memory/LESSONS.md", b.String())
		require.Equal(t, 0, te.app.cmdSession(te.root))
		out := te.stdout.String()
		assert.Contains(t, out, "harness: cursor")
		assert.Contains(t, out, "rule file: "+cursorRulePath)
		assert.Contains(t, out, "line-39")
		assert.NotContains(t, out, "line-9\n")
		assert.Contains(t, out, "line-10\n")
	})
}

func TestCmdStatus(t *testing.T) {
	old := version
	version = "9.9.9"
	defer func() { version = old }()

	t.Run("no lessons and no graph", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.app.cmdStatus(te.root))
		out := te.stdout.String()
		assert.Contains(t, out, "project: "+te.root)
		assert.Contains(t, out, "harness: unknown")
		assert.Contains(t, out, "icm: 9.9.9")
		assert.Contains(t, out, "graph: built-in (not built yet; run 'icm graph update')")
		assert.Contains(t, out, "lessons file: not created yet (run 'icm init')")
	})

	t.Run("counts lessons and shows built-in graph", func(t *testing.T) {
		te := newTestEnv(t)
		te.env["CLAUDECODE"] = "1"
		te.write("graphify-out/memory/LESSONS.md", "# Lessons Learned\n\n- [a] one\n- [b] two\nnot a lesson\n")
		te.write("graphify-out/graph.json", "{\"version\":\"1.0\",\"nodes\":[],\"edges\":[]}")
		require.Equal(t, 0, te.app.cmdStatus(te.root))
		out := te.stdout.String()
		assert.Contains(t, out, "harness: claude")
		assert.Contains(t, out, "graph: built-in (0 nodes, 0 edges)")
		assert.Contains(t, out, "(2 lessons)")
	})
}
