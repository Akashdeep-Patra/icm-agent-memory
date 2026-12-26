package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	updateReleasesURL      = "https://api.github.com/repos/Akashdeep-Patra/icm-agent-memory/releases?per_page=50"
	updateReleasePageBase  = "https://github.com/Akashdeep-Patra/icm-agent-memory/releases/tag/"
	updateTimeout          = 5 * time.Second
	updateMaxResponseBytes = 2 * 1024 * 1024
	updateEnvURL           = "ICM_UPDATE_API_URL"
)

var cliReleaseTagPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

type releaseEntry struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

type updateCheckResult struct {
	Current         string `json:"current"`
	Latest          string `json:"latest"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseTag      string `json:"release_tag,omitempty"`
	ReleaseURL      string `json:"release_url,omitempty"`
}

func (a *app) env(key string) string {
	if a.getenv == nil {
		return ""
	}
	return a.getenv(key)
}

// updateAPIURL returns the release list endpoint. ICM_UPDATE_API_URL exists for
// local tests and mirrors; it changes only where the update check reads JSON.
func updateAPIURL(getenv func(string) string) string {
	if getenv != nil {
		if raw := strings.TrimSpace(getenv(updateEnvURL)); raw != "" {
			return raw
		}
	}
	return updateReleasesURL
}

func defaultHTTPGet(rawURL string) ([]byte, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid update URL: %q", rawURL)
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "icm-agent-memory/"+effectiveVersion())
	client := &http.Client{Timeout: updateTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, updateMaxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > updateMaxResponseBytes {
		return nil, fmt.Errorf("release list response is larger than %d bytes", updateMaxResponseBytes)
	}
	return data, nil
}

func (a *app) updateFetch(rawURL string) ([]byte, error) {
	if a.httpGet != nil {
		return a.httpGet(rawURL)
	}
	return defaultHTTPGet(rawURL)
}

// pickLatestCLIRelease picks the newest stable CLI tag from the GitHub releases
// list. Extension releases (extension-vX.Y.Z), drafts, and prereleases are
// skipped, matching install.sh and the VS Code extension.
func pickLatestCLIRelease(data []byte) (string, error) {
	var releases []releaseEntry
	if err := json.Unmarshal(data, &releases); err != nil {
		return "", fmt.Errorf("cannot parse the release list: %w", err)
	}
	for _, r := range releases {
		if r.Draft || r.Prerelease {
			continue
		}
		if cliReleaseTagPattern.MatchString(r.TagName) {
			return r.TagName, nil
		}
	}
	return "", fmt.Errorf("no stable CLI release (vX.Y.Z) was found in the release list")
}

// parseVersionParts splits a version into numeric parts and a prerelease flag.
// A missing or non-numeric core is treated as 0.0.0.
func parseVersionParts(v string) (parts [3]int, prerelease string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		prerelease = v[idx+1:]
		v = v[:idx]
	}
	for i, raw := range strings.SplitN(v, ".", 3) {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			parts[i] = n
		}
	}
	return parts, prerelease
}

// compareVersions returns -1 when a is older than b, 0 when equal, and 1 when
// a is newer. A prerelease or development build (for example 0.0.0-dev) is
// older than the matching release.
func compareVersions(a, b string) int {
	ap, apre := parseVersionParts(a)
	bp, bpre := parseVersionParts(b)
	for i := 0; i < 3; i++ {
		if ap[i] < bp[i] {
			return -1
		}
		if ap[i] > bp[i] {
			return 1
		}
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	case apre < bpre:
		return -1
	default:
		return 1
	}
}

func updateUsage() string {
	return `Usage: icm check-update [--json]

Check GitHub Releases for the newest stable CLI release (vX.Y.Z tag) and
compare it with this binary. Extension releases are skipped. This is the only
command other than 'icm graph clone' that uses the network, and only when you
run it. Set ICM_UPDATE_API_URL to read the release list from another mirror.

Exit codes: 0 when the check ran (even if an update is available), 1 when the
check failed, 2 on usage errors.
`
}

func (a *app) cmdCheckUpdate(args []string) int {
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		case "help", "-h", "--help":
			fmt.Fprint(a.stdout, updateUsage())
			return 0
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			fmt.Fprint(a.stderr, updateUsage())
			return 2
		}
	}
	current := effectiveVersion()
	data, err := a.updateFetch(updateAPIURL(a.getenv))
	if err != nil {
		fmt.Fprintln(a.stderr, "error: update check failed:", err)
		return 1
	}
	tag, err := pickLatestCLIRelease(data)
	if err != nil {
		fmt.Fprintln(a.stderr, "error: update check failed:", err)
		return 1
	}
	latest := strings.TrimPrefix(tag, "v")
	res := updateCheckResult{
		Current:         current,
		Latest:          latest,
		UpdateAvailable: compareVersions(current, latest) < 0,
		ReleaseTag:      tag,
		ReleaseURL:      updateReleasePageBase + tag,
	}
	if asJSON {
		out, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, string(out))
		return 0
	}
	fmt.Fprintf(a.stdout, "current: %s\nlatest: %s\n", res.Current, res.Latest)
	if res.UpdateAvailable {
		fmt.Fprintf(a.stdout, "update available: %s -> %s\n", res.Current, res.Latest)
		fmt.Fprintf(a.stdout, "release: %s\n", res.ReleaseURL)
	} else {
		fmt.Fprintln(a.stdout, "up to date")
	}
	return 0
}
