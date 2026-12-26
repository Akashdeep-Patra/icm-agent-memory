package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func jsonUnmarshalForTest(data string, v any) error {
	return json.Unmarshal([]byte(data), v)
}

func TestPinnedLessonIsNotDuplicatedByAutoCapture(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"pinned with stage", "# Lessons Learned\n\n- [2026-12-15 10:00:00] [05-reflection] [pinned] always run tests\n"},
		{"pinned without stage", "# Lessons Learned\n\n- [2026-12-15 10:00:00] [pinned] always run tests\n"},
		{"case variant marker", "# Lessons Learned\n\n- [2026-12-15 10:00:00] [05-reflection] [PINNED] always run tests\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			te := newTestEnv(t)
			te.mkdir(".")
			te.write("graphify-out/memory/LESSONS.md", tc.content)
			_, saved, err := te.app.appendAutoLessonMax(te.root, "always run tests", "01-problem", 100, 0)
			require.NoError(t, err)
			assert.False(t, saved)
			assert.Equal(t, 1, strings.Count(strings.ToLower(te.read("graphify-out/memory/LESSONS.md")), "always run tests"))
		})
	}
}

func TestUninstallHookSurfacesReadErrors(t *testing.T) {
	t.Run("read error is not treated as no hook", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".git")
		te.mkdir(".git/hooks")
		te.write(".git/hooks/post-commit", "x")
		te.app.fs = failingReadFS{te.app.fs.(aferoFS)}
		require.Equal(t, 1, te.app.cmdHook(te.root, []string{"uninstall"}))
		assert.Contains(t, te.stderr.String(), "permission denied")
	})

	t.Run("missing hook still exits 0", func(t *testing.T) {
		te := newTestEnv(t)
		te.mkdir(".git")
		require.Equal(t, 0, te.app.cmdHook(te.root, []string{"uninstall"}))
		assert.Contains(t, te.stdout.String(), "nothing to remove")
	})
}

type failingReadFS struct{ aferoFS }

func (f failingReadFS) ReadFile(name string) ([]byte, error) {
	if strings.HasSuffix(name, "post-commit") {
		return nil, os.ErrPermission
	}
	return f.aferoFS.ReadFile(name)
}

func TestTruncateLabelIsUTF8Safe(t *testing.T) {
	label := "日本語のラベルと絵文字😀テスト"
	for _, max := range []int{1, 2, 3, 4, 5, 8, 12} {
		got := truncateLabel(label, max)
		assert.True(t, json.Valid([]byte(fmt.Sprintf("%q", got))), "max %d", max)
		assert.Equal(t, len([]rune(got)), len([]rune(got)), "valid rune count")
		runes := []rune(got)
		assert.LessOrEqual(t, len(runes), max, "max %d", max)
		if max > 3 {
			assert.True(t, strings.HasSuffix(got, "..."), "max %d got %q", max, got)
		}
	}
	assert.Equal(t, "", truncateLabel("abc", 0))
	assert.Equal(t, "a b c", truncateLabel("  a   b  c ", 10))
	assert.Equal(t, "日本語", truncateLabel("日本語", 3))
}

func TestMCPProtocolVersionNegotiation(t *testing.T) {
	assert.Equal(t, "2025-06-18", negotiateMCPProtocolVersion("2025-06-18"))
	assert.Equal(t, "2025-03-26", negotiateMCPProtocolVersion("2025-03-26"))
	assert.Equal(t, "2024-11-05", negotiateMCPProtocolVersion("2024-11-05"))
	assert.Equal(t, mcpDefaultProtocolVersion, negotiateMCPProtocolVersion("2099-01-01"))
	assert.Equal(t, mcpDefaultProtocolVersion, negotiateMCPProtocolVersion(""))

	te := newTestEnv(t)
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2099-01-01"}}` + "\n"
	te.app.stdin = strings.NewReader(input)
	require.Equal(t, 0, te.run("mcp"))
	resps := parseMCPLines(t, te.stdout.String())
	require.Len(t, resps, 1)
	var initResult struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	require.NoError(t, json.Unmarshal(resps[0].Result, &initResult))
	assert.Equal(t, mcpDefaultProtocolVersion, initResult.ProtocolVersion)
}

func TestCmdGraphCloneSeparatesFlagsFromPositionals(t *testing.T) {
	te := newTestEnv(t)
	require.Equal(t, 0, te.run("graph", "clone", "--no-graph", "--", "--upload-pack=x", "dest"))
	cmds := te.commandsNamed("git")
	require.Len(t, cmds, 1)
	assert.Equal(t, []string{"clone", "--", "--upload-pack=x", "dest"}, cmds[0].args)
	assert.Contains(t, te.stdout.String(), "Cloned --upload-pack=x to dest")
}

func TestCmdGraphWorkMemorySerializesConcurrentSaves(t *testing.T) {
	te := newTestEnv(t)
	te.mkdir(".")
	const writers = 12
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if code := te.app.cmdGraphWorkMemory(te.root, "save-result", []string{fmt.Sprintf("result-%02d", i)}); code != 0 {
				t.Errorf("save-result %d exited %d: %s", i, code, te.stderr.String())
			}
		}(i)
	}
	wg.Wait()
	content := te.read("graphify-out/memory/RESULTS.md")
	for i := 0; i < writers; i++ {
		assert.Contains(t, content, fmt.Sprintf("result-%02d", i))
	}
	assert.False(t, te.exists("graphify-out/memory/LESSONS.lock"))
}
