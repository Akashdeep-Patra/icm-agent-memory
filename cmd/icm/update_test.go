package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sampleReleasesJSON = `[
  {"tag_name":"extension-v0.9.0","draft":false,"prerelease":false},
  {"tag_name":"v1.6.0","draft":true,"prerelease":false},
  {"tag_name":"v1.5.0-rc.1","draft":false,"prerelease":true},
  {"tag_name":"v1.5.0","draft":false,"prerelease":false},
  {"tag_name":"v1.4.0","draft":false,"prerelease":false}
]`

func TestPickLatestCLIRelease(t *testing.T) {
	tag, err := pickLatestCLIRelease([]byte(sampleReleasesJSON))
	require.NoError(t, err)
	assert.Equal(t, "v1.5.0", tag)

	_, err = pickLatestCLIRelease([]byte(`[{"tag_name":"extension-v0.4.0"},{"tag_name":"v1.5.0","prerelease":true}]`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no stable CLI release")

	_, err = pickLatestCLIRelease([]byte(`not json`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot parse")

	tag, err = pickLatestCLIRelease([]byte(`[]`))
	assert.Error(t, err)
	assert.Empty(t, tag)
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.4.0", "1.5.0", -1},
		{"1.5.0", "1.5.0", 0},
		{"v1.5.0", "1.5.0", 0},
		{"1.5.1", "1.5.0", 1},
		{"1.10.0", "1.9.0", 1},
		{"2.0.0", "1.99.99", 1},
		{"1.5.0-rc.1", "1.5.0", -1},
		{"1.5.0-rc.2", "1.5.0-rc.1", 1},
		{"0.0.0-dev", "1.5.0", -1},
		{"0.0.0-dev", "0.0.0", -1},
		{"integration-test", "1.5.0", -1},
		{"1.5", "1.5.0", 0},
		{"", "1.0.0", -1},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, compareVersions(tc.a, tc.b), "compareVersions(%q, %q)", tc.a, tc.b)
	}
}

func TestCmdCheckUpdateUnits(t *testing.T) {
	t.Run("update available text", func(t *testing.T) {
		te := newTestEnv(t)
		var requested string
		te.app.httpGet = func(url string) ([]byte, error) {
			requested = url
			return []byte(sampleReleasesJSON), nil
		}
		te.app.getenv = func(k string) string {
			if k == updateEnvURL {
				return "https://mirror.example/releases"
			}
			return te.env[k]
		}
		require.Equal(t, 0, te.run("check-update"))
		assert.Equal(t, "https://mirror.example/releases", requested)
		assert.Contains(t, te.stdout.String(), "current: "+effectiveVersion())
		assert.Contains(t, te.stdout.String(), "latest: 1.5.0")
		assert.Contains(t, te.stdout.String(), "update available")
		assert.Contains(t, te.stdout.String(), "releases/tag/v1.5.0")
	})

	t.Run("json output", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.httpGet = func(string) ([]byte, error) { return []byte(sampleReleasesJSON), nil }
		require.Equal(t, 0, te.run("check-update", "--json"))
		var got updateCheckResult
		require.NoError(t, jsonUnmarshalForTest(te.stdout.String(), &got))
		assert.Equal(t, "1.5.0", got.Latest)
		assert.Equal(t, "v1.5.0", got.ReleaseTag)
		assert.Equal(t, "https://github.com/Akashdeep-Patra/icm-agent-memory/releases/tag/v1.5.0", got.ReleaseURL)
	})

	t.Run("default getter uses env override and default URL", func(t *testing.T) {
		assert.Equal(t, updateReleasesURL, updateAPIURL(func(string) string { return "" }))
		assert.Equal(t, "http://127.0.0.1:1/x", updateAPIURL(func(k string) string {
			if k == updateEnvURL {
				return " http://127.0.0.1:1/x "
			}
			return ""
		}))
		assert.Equal(t, updateReleasesURL, updateAPIURL(nil))
	})

	t.Run("fetch error exits 1", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.httpGet = func(string) ([]byte, error) { return nil, errors.New("offline") }
		require.Equal(t, 1, te.run("check-update"))
		assert.Contains(t, te.stderr.String(), "update check failed")
		assert.Contains(t, te.stderr.String(), "offline")
	})

	t.Run("bad payload exits 1", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.httpGet = func(string) ([]byte, error) { return []byte("<html>"), nil }
		require.Equal(t, 1, te.run("check-update"))
		assert.Contains(t, te.stderr.String(), "update check failed")
	})

	t.Run("help and usage errors", func(t *testing.T) {
		te := newTestEnv(t)
		require.Equal(t, 0, te.run("check-update", "--help"))
		assert.Contains(t, te.stdout.String(), "Usage: icm check-update")
		te.clearOutput()
		require.Equal(t, 2, te.run("check-update", "--bogus"))
		assert.Contains(t, te.stderr.String(), "unknown argument")
	})

	t.Run("graph alias uses same command", func(t *testing.T) {
		te := newTestEnv(t)
		te.app.httpGet = func(string) ([]byte, error) { return []byte(`[{"tag_name":"v0.0.1"}]`), nil }
		require.Equal(t, 0, te.run("graph", "check-update"))
		assert.Contains(t, te.stdout.String(), "current:")
		assert.Contains(t, te.stdout.String(), "latest: 0.0.1")
	})
}

func TestDefaultHTTPGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			assert.Contains(t, r.Header.Get("Accept"), "github")
			assert.True(t, strings.HasPrefix(r.Header.Get("User-Agent"), "icm-agent-memory/"))
			_, _ = w.Write([]byte(`[{"tag_name":"v1.5.0"}]`))
		case "/fail":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte(strings.Repeat("a", updateMaxResponseBytes+10)))
		}
	}))
	defer srv.Close()

	data, err := defaultHTTPGet(srv.URL + "/ok")
	require.NoError(t, err)
	assert.Contains(t, string(data), "v1.5.0")

	_, err = defaultHTTPGet(srv.URL + "/fail")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 500")

	_, err = defaultHTTPGet(srv.URL + "/huge")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "larger than")

	for _, bad := range []string{"", "file:///etc/passwd", "ftp://example.com/x", "not a url"} {
		_, err = defaultHTTPGet(bad)
		require.Error(t, err, "url %q", bad)
	}
}

func TestIntegrationCheckUpdate(t *testing.T) {
	c := newCLIRunner(t)
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleReleasesJSON))
	}))
	defer srv.Close()

	res := c.run(c.repo, map[string]string{updateEnvURL: srv.URL}, "check-update", "--json")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Equal(t, int64(1), atomic.LoadInt64(&hits))
	var got updateCheckResult
	require.NoError(t, jsonUnmarshalForTest(res.stdout, &got))
	assert.Equal(t, "integration-test", got.Current)
	assert.Equal(t, "1.5.0", got.Latest)
	assert.True(t, got.UpdateAvailable)

	res = c.run(c.repo, map[string]string{updateEnvURL: srv.URL}, "check-update")
	require.Equal(t, 0, res.exitCode, res.stderr)
	assert.Contains(t, res.stdout, "update available: integration-test -> 1.5.0")

	// Unreachable endpoint reports a clear failure and exit code 1.
	res = c.run(c.repo, map[string]string{updateEnvURL: "http://127.0.0.1:1/releases"}, "check-update")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "update check failed")

	// A non-2xx answer is a failure too.
	srvErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusForbidden)
	}))
	defer srvErr.Close()
	res = c.run(c.repo, map[string]string{updateEnvURL: srvErr.URL}, "check-update")
	assert.Equal(t, 1, res.exitCode)
	assert.Contains(t, res.stderr, "HTTP 403")
}
