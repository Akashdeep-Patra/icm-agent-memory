package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	autoConfigRelPath       = "icm/auto.json"
	autoLockRelPath         = "graphify-out/auto.lock"
	autoLockMaxAge          = 10 * time.Minute
	autoAuditMaxBytes       = 256 * 1024
	autoAuditBackups        = 3
	autoAuditDefault        = "graphify-out/auto/audit.log"
	autoLockTokenBytes      = 8
	autoAuditFieldMaxBytes  = 2048
	lessonLockRetryAttempts = 100
	lessonLockRetryWait     = 10 * time.Millisecond
)

var (
	errLockBusy      = errors.New("another icm run is in progress")
	createLockFileMu sync.Mutex
)

func (a *app) createExclusive(path string, data []byte, perm os.FileMode) error {
	createLockFileMu.Lock()
	defer createLockFileMu.Unlock()
	return a.fs.CreateExclusive(path, data, perm)
}

type autoConfig struct {
	Version  int               `json:"version"`
	Enabled  bool              `json:"enabled"`
	Memory   autoMemoryConfig  `json:"memory"`
	Cleanup  autoCleanupConfig `json:"cleanup"`
	Hooks    autoHooksConfig   `json:"hooks"`
	AuditLog string            `json:"audit_log"`
}

type autoMemoryConfig struct {
	Enabled      bool              `json:"enabled"`
	Sources      []string          `json:"sources"`
	Patterns     []string          `json:"patterns"`
	StageMap     map[string]string `json:"stage_map"`
	DefaultStage string            `json:"default_stage"`
	MaxLines     int               `json:"max_lines"`
	RefreshGraph bool              `json:"refresh_graph"`
	DecayDays    int               `json:"decay_days"`
}

type autoCleanupConfig struct {
	Enabled         bool     `json:"enabled"`
	Patterns        []string `json:"patterns"`
	MinAgeMinutes   int      `json:"min_age_minutes"`
	Exclude         []string `json:"exclude"`
	RemoveEmptyDirs bool     `json:"remove_empty_dirs"`
}

type autoHooksConfig struct {
	PostCommit bool `json:"post_commit"`
	PostMerge  bool `json:"post_merge"`
	PrePush    bool `json:"pre_push"`
}

func autoConfigPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(autoConfigRelPath))
}

func defaultAutoConfig() autoConfig {
	return autoConfig{
		Version: 1,
		Enabled: true,
		Memory: autoMemoryConfig{
			Enabled:  true,
			Sources:  []string{"commit_message"},
			Patterns: []string{`(?i)^\s*Lesson:\s*(.+)$`},
			StageMap: map[string]string{
				"problem":   "01-problem",
				"plan":      "02-planning",
				"implement": "03-implementation",
				"test":      "04-testing",
				"reflect":   "05-reflection",
			},
			DefaultStage: "05-reflection",
			MaxLines:     100,
			DecayDays:    0,
			RefreshGraph: true,
		},
		Cleanup: autoCleanupConfig{

			Enabled:         true,
			Patterns:        resolveCleanupPatterns(nil),
			MinAgeMinutes:   0,
			Exclude:         append([]string{}, defaultAutoExclude...),
			RemoveEmptyDirs: true,
		},
		Hooks: autoHooksConfig{
			PostCommit: true,
		},
		AuditLog: autoAuditDefault,
	}
}

func defaultAutoConfigJSON() ([]byte, error) {
	data, err := json.MarshalIndent(defaultAutoConfig(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func validateAutoConfig(cfg *autoConfig) error {
	if cfg.Version != 1 {
		return fmt.Errorf("unsupported auto config version: %d (expected 1)", cfg.Version)
	}
	for _, src := range cfg.Memory.Sources {
		if src != "commit_message" {
			return fmt.Errorf("unknown memory source: %s (supported: commit_message)", src)
		}
	}
	for _, pat := range cfg.Memory.Patterns {
		if _, err := regexp.Compile(pat); err != nil {
			return fmt.Errorf("invalid memory pattern %q: %w", pat, err)
		}
	}
	if cfg.Memory.MaxLines <= 0 {
		cfg.Memory.MaxLines = 100
	}
	if cfg.Memory.MaxLines > 100 {
		cfg.Memory.MaxLines = 100
	}
	if cfg.Memory.MaxLines < 3 {
		cfg.Memory.MaxLines = 3
	}
	if cfg.Memory.DecayDays < 0 {
		return fmt.Errorf("memory decay_days must be 0 or more")
	}
	if cfg.Cleanup.MinAgeMinutes < 0 {
		return fmt.Errorf("cleanup min_age_minutes must be 0 or more")
	}
	for _, pat := range cfg.Cleanup.Patterns {
		if pat == "" || strings.ContainsAny(pat, `/\`) || strings.Contains(pat, "..") {
			return fmt.Errorf("cleanup pattern must be a simple file or directory name pattern: %q", pat)
		}
		if _, err := filepath.Match(pat, "x"); err != nil {
			return fmt.Errorf("invalid cleanup pattern %q: %w", pat, err)
		}
	}
	cfg.Cleanup.Patterns = resolveCleanupPatterns(cfg.Cleanup.Patterns)
	for _, ex := range cfg.Cleanup.Exclude {
		if err := validateRelativePath(ex, "cleanup exclude"); err != nil {
			return err
		}
	}
	if err := validateRelativePath(cfg.AuditLog, "audit_log"); err != nil {
		return err
	}
	return nil
}

func validateRelativePath(p, field string) error {
	if strings.TrimSpace(p) == "" {
		return fmt.Errorf("%s path is required", field)
	}
	slashed := filepath.ToSlash(p)
	if filepath.IsAbs(p) || filepath.VolumeName(p) != "" || strings.HasPrefix(slashed, "/") || strings.Contains(slashed, "..") {
		return fmt.Errorf("%s must be a relative path inside the project: %q", field, p)
	}
	return nil
}

func (a *app) loadAutoConfig(root string) (autoConfig, error) {
	cfg := defaultAutoConfig()
	data, err := a.fs.ReadFile(autoConfigPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("invalid %s: %w", autoConfigRelPath, err)
	}
	if err := validateAutoConfig(&cfg); err != nil {
		return cfg, fmt.Errorf("invalid %s: %w", autoConfigRelPath, err)
	}
	return cfg, nil
}

func (a *app) saveAutoConfig(root string, cfg autoConfig) error {
	if err := validateAutoConfig(&cfg); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return a.writeFileAtomic(autoConfigPath(root), data, 0o644)
}

func (a *app) ensureAutoConfig(root string) (bool, error) {
	data, err := defaultAutoConfigJSON()
	if err != nil {
		return false, err
	}
	return a.writeIfMissing(autoConfigPath(root), data, 0o644)
}

func autoEnvDisabled(getenv func(string) string) bool {
	disable := strings.ToLower(strings.TrimSpace(getenv("ICM_AUTO_DISABLE")))
	if disable == "1" || disable == "true" || disable == "yes" || disable == "on" {
		return true
	}
	v := strings.ToLower(strings.TrimSpace(getenv("ICM_AUTO")))
	switch v {
	case "0", "false", "off", "no", "disabled":
		return true
	}
	return false
}

func autoEnabled(a *app, cfg autoConfig) bool {
	return cfg.Enabled && !autoEnvDisabled(a.getenv)
}

type autoSkipped struct {
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

type autoRunResult struct {
	Trigger  string        `json:"trigger"`
	DryRun   bool          `json:"dry_run"`
	Enabled  bool          `json:"enabled"`
	Saved    []string      `json:"saved"`
	Skipped  []autoSkipped `json:"skipped"`
	Removed  []string      `json:"removed"`
	Warnings []string      `json:"warnings,omitempty"`
	Errors   []string      `json:"errors,omitempty"`
}

type autoAuditEntry struct {
	Time      string        `json:"time"`
	Trigger   string        `json:"trigger"`
	Saved     []string      `json:"saved"`
	Removed   []string      `json:"removed"`
	Skipped   []autoSkipped `json:"skipped,omitempty"`
	Warnings  []string      `json:"warnings,omitempty"`
	Errors    []string      `json:"errors,omitempty"`
	Truncated bool          `json:"truncated,omitempty"`
}

func autoUsage() string {
	return `Usage: icm auto <command> [args]

Commands:
  run [--trigger manual|post-commit|post-merge|pre-push] [--dry-run] [--yes] [--json]
                        Extract lessons from the commit message and clean stale files
                        Custom cleanup.patterns are skipped unless --yes is given
  status [--json]       Show automatic memory and cleanup state
  enable                Enable automatic memory and cleanup in icm/auto.json
  disable               Disable automatic memory and cleanup in icm/auto.json
  help                  Show this help
`
}

func (a *app) cmdAuto(root string, args []string) int {
	sub := ""
	rest := []string{}
	if len(args) > 0 {
		sub = args[0]
		rest = args[1:]
	}
	switch sub {
	case "run":
		return a.cmdAutoRun(root, rest)
	case "status":
		return a.cmdAutoStatus(root, rest)
	case "enable":
		return a.cmdAutoSetEnabled(root, true)
	case "disable":
		return a.cmdAutoSetEnabled(root, false)
	case "help", "-h", "--help":
		fmt.Fprint(a.stdout, autoUsage())
		return 0
	default:
		if sub != "" {
			fmt.Fprintf(a.stderr, "error: unknown auto command: %s\n", sub)
		}
		fmt.Fprint(a.stderr, autoUsage())
		return 2
	}
}

func validAutoTrigger(trigger string) bool {
	switch trigger {
	case "manual", "post-commit", "post-merge", "pre-push":
		return true
	}
	return false
}

func (a *app) cmdAutoRun(root string, args []string) int {
	trigger := "manual"
	dryRun := false
	asJSON := false
	yes := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--trigger" && i+1 < len(args):
			trigger = args[i+1]
			i++
		case strings.HasPrefix(arg, "--trigger="):
			trigger = strings.TrimPrefix(arg, "--trigger=")
		case arg == "--dry-run":
			dryRun = true
		case arg == "--yes":
			yes = true
		case arg == "--json":
			asJSON = true
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			fmt.Fprint(a.stderr, autoUsage())
			return 2
		}
	}
	if !validAutoTrigger(trigger) {
		fmt.Fprintf(a.stderr, "error: unknown trigger: %s\n", trigger)
		fmt.Fprint(a.stderr, autoUsage())
		return 2
	}

	cfg, err := a.loadAutoConfig(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}

	result := autoRunResult{
		Trigger: trigger,
		DryRun:  dryRun,
		Enabled: autoEnabled(a, cfg),
		Saved:   []string{},
		Skipped: []autoSkipped{},
		Removed: []string{},
	}

	if !result.Enabled {
		return a.outputAutoRun(result, asJSON)
	}

	if !dryRun {
		lock, lockErr := a.acquireAutoLock(root)
		if lockErr != nil {
			fmt.Fprintln(a.stderr, "error:", lockErr)
			return 1
		}
		defer a.releaseAutoLock(lock)
	}

	var repoLock autoLock
	var repoLockErr error
	if !dryRun {
		repoLock, repoLockErr = a.acquireRepoMutationLock(root)
		if repoLockErr != nil {
			result.Errors = append(result.Errors, repoLockErr.Error())
		}
	}
	if repoLockErr == nil {
		if cfg.Memory.Enabled {
			if err := a.autoMemory(root, cfg, trigger, dryRun, &result); err != nil {
				result.Errors = append(result.Errors, err.Error())
			}
		}
		if !dryRun && len(result.Saved) > 0 && cfg.Memory.RefreshGraph && a.getenv("ICM_SKIP_GRAPH") != "1" {
			if err := a.refreshGraphChecked(root); err != nil {
				result.Errors = append(result.Errors, "graph refresh: "+err.Error())
			}
		}
	}
	if repoLockErr == nil && !dryRun {
		a.releaseAutoLock(repoLock)
	}

	if cfg.Cleanup.Enabled {
		patterns := resolveCleanupPatterns(cfg.Cleanup.Patterns)
		if custom := customCleanupPatterns(patterns); len(custom) > 0 && !yes {
			result.Warnings = append(result.Warnings, cleanupReviewWarning(custom))
		} else {
			opts := a.cleanupOptionsFromConfig(root, cfg, dryRun)
			removed, cleanupErrs, err := a.cleanRootWithOptions(root, opts)
			if err != nil {
				result.Errors = append(result.Errors, err.Error())
			} else {
				result.Removed = append(result.Removed, removed...)
			}
			result.Errors = append(result.Errors, cleanupErrs...)
		}
	}

	if !dryRun {
		if err := a.appendAutoAudit(root, cfg, result); err != nil {
			result.Errors = append(result.Errors, "audit log: "+err.Error())
		}
	}

	code := a.outputAutoRun(result, asJSON)
	if len(result.Errors) > 0 && code == 0 {
		return 1
	}
	return code
}

func (a *app) outputAutoRun(result autoRunResult, asJSON bool) int {
	if asJSON {
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, string(data))
		for _, w := range result.Warnings {
			fmt.Fprintln(a.stderr, "warning:", w)
		}
		for _, e := range result.Errors {
			fmt.Fprintln(a.stderr, "error:", e)
		}
		return 0
	}
	if !result.Enabled {
		fmt.Fprintln(a.stdout, "auto: disabled")
		return 0
	}
	prefix := ""
	if result.DryRun {
		prefix = "(dry-run) "
	}
	fmt.Fprintf(a.stdout, "auto: %strigger=%s\n", prefix, result.Trigger)
	if len(result.Saved) == 0 {
		fmt.Fprintln(a.stdout, "lessons saved: 0")
	} else {
		fmt.Fprintf(a.stdout, "lessons saved: %d\n", len(result.Saved))
		for _, s := range result.Saved {
			fmt.Fprintf(a.stdout, "  - %s\n", s)
		}
	}
	if len(result.Skipped) > 0 {
		fmt.Fprintf(a.stdout, "lessons skipped: %d\n", len(result.Skipped))
		for _, s := range result.Skipped {
			fmt.Fprintf(a.stdout, "  - %s (%s)\n", s.Text, s.Reason)
		}
	}
	if len(result.Removed) == 0 {
		fmt.Fprintln(a.stdout, "cleanup removed: 0")
	} else {
		fmt.Fprintf(a.stdout, "cleanup removed: %d\n", len(result.Removed))
		for _, p := range result.Removed {
			fmt.Fprintf(a.stdout, "  - %s\n", p)
		}
	}
	for _, w := range result.Warnings {
		fmt.Fprintln(a.stderr, "warning:", w)
	}
	for _, e := range result.Errors {
		fmt.Fprintln(a.stderr, "error:", e)
	}
	return 0
}

func (a *app) autoMemory(root string, cfg autoConfig, trigger string, dryRun bool, result *autoRunResult) error {
	hasSource := false
	for _, src := range cfg.Memory.Sources {
		if src == "commit_message" {
			hasSource = true
		}
	}
	if !hasSource {
		return nil
	}
	message := a.commitMessageForTrigger(root, trigger)
	if strings.TrimSpace(message) == "" {
		return nil
	}
	lessons := extractLessons(cfg, message)
	if len(lessons) == 0 {
		return nil
	}

	existing := map[string]bool{}
	if dryRun {
		if data, err := a.fs.ReadFile(lessonsPath(root)); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if text, _, ok := parseLessonLine(line); ok {
					existing[text] = true
				}
			}
		}
	}

	var firstErr error
	for _, lesson := range lessons {
		text := sanitizeLessonField(lesson)
		if text == "" {
			continue
		}
		stage := stageForLesson(cfg, text)
		if dryRun {
			if existing[text] {
				result.Skipped = append(result.Skipped, autoSkipped{Text: text, Reason: "duplicate"})
				continue
			}
			result.Saved = append(result.Saved, text)
			existing[text] = true
			continue
		}
		// appendAutoLessonMax reads, deduplicates by text, trims, and writes
		// while it holds the shared lesson lock.
		_, saved, err := a.appendAutoLessonMax(root, text, stage, cfg.Memory.MaxLines, cfg.Memory.DecayDays)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if !saved {
			result.Skipped = append(result.Skipped, autoSkipped{Text: text, Reason: "duplicate"})
			continue
		}
		result.Saved = append(result.Saved, text)
	}
	return firstErr
}

func (a *app) commitMessageForTrigger(root, trigger string) string {
	gitDir := a.hookGitDir(root)
	names := []string{"COMMIT_EDITMSG"}
	if trigger == "post-merge" {
		names = []string{"MERGE_MSG", "COMMIT_EDITMSG"}
	}
	for _, name := range names {
		if data, err := a.fs.ReadFile(filepath.Join(gitDir, name)); err == nil {
			return string(data)
		}
	}
	return ""
}

func extractLessons(cfg autoConfig, message string) []string {
	var patterns []*regexp.Regexp
	for _, pat := range cfg.Memory.Patterns {
		if re, err := regexp.Compile(pat); err == nil {
			patterns = append(patterns, re)
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, raw := range strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, "\r")
		for _, re := range patterns {
			m := re.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			text := ""
			if len(m) > 1 {
				text = m[1]
			} else {
				text = m[0]
			}
			text = sanitizeLessonField(text)
			if text == "" || seen[text] {
				continue
			}
			seen[text] = true
			out = append(out, text)
			break
		}
	}
	return out
}

func stageForLesson(cfg autoConfig, text string) string {
	lower := strings.ToLower(text)
	keys := make([]string, 0, len(cfg.Memory.StageMap))
	for k := range cfg.Memory.StageMap {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		kw := strings.ToLower(strings.TrimSpace(k))
		if kw != "" && strings.Contains(lower, kw) {
			return cfg.Memory.StageMap[k]
		}
	}
	return cfg.Memory.DefaultStage
}

type autoLock struct {
	path  string
	token string
}

type autoLockOwner struct {
	pid     int
	started time.Time
	token   string
}

func newAutoLockToken(now time.Time) string {
	var b [autoLockTokenBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d-%d", os.Getpid(), now.UnixNano())
	}
	return fmt.Sprintf("%d-%d-%x", os.Getpid(), now.UnixNano(), b)
}

func encodeAutoLockOwner(pid int, started time.Time, token string) []byte {
	return []byte(fmt.Sprintf("pid=%d\nstarted=%s\ntoken=%s\n", pid, started.UTC().Format(time.RFC3339Nano), token))
}

func parseAutoLockOwner(data []byte) (autoLockOwner, bool) {
	var owner autoLockOwner
	for _, raw := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(raw), "=")
		if !ok {
			continue
		}
		switch key {
		case "pid":
			if pid, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && pid > 0 {
				owner.pid = pid
			}
		case "started", "time":
			v := strings.TrimSpace(value)
			if ts, err := time.Parse(time.RFC3339Nano, v); err == nil {
				owner.started = ts
			} else if ts, err := time.Parse(time.RFC3339, v); err == nil {
				owner.started = ts
			}
		case "token":
			owner.token = strings.TrimSpace(value)
		}
	}
	return owner, owner.pid > 0
}

// autoLockIsStale reports whether an automatic-run lock belongs to a dead
// process or is older than autoLockMaxAge. Corrupt or legacy lock files fall
// back to mtime.
func (a *app) autoLockIsStale(data []byte, info os.FileInfo) bool {
	return a.lockIsStale(data, info, autoLockMaxAge)
}

func (a *app) lockIsStale(data []byte, info os.FileInfo, maxAge time.Duration) bool {
	owner, ok := parseAutoLockOwner(data)
	base := time.Time{}
	if ok && !owner.started.IsZero() {
		base = owner.started
	} else if info != nil {
		base = info.ModTime()
	}
	if !base.IsZero() && a.now().Sub(base) > maxAge {
		return true
	}
	if !ok {
		return false
	}
	if owner.pid > 0 && (a.processAlive == nil || !a.processAlive(owner.pid)) {
		return true
	}
	return false
}

// acquireLock creates a lock file atomically with O_CREATE|O_EXCL. If an
// existing lock is stale, it is moved aside and re-verified before removal, so
// concurrent reclaimers cannot both acquire the lock.
func (a *app) acquireLock(root, relPath string, maxAge time.Duration) (autoLock, error) {
	path := filepath.Join(root, filepath.FromSlash(relPath))
	if err := a.fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return autoLock{}, err
	}
	now := a.now()
	token := newAutoLockToken(now)
	lock := autoLock{path: path, token: token}
	content := encodeAutoLockOwner(os.Getpid(), now, token)
	busyErr := fmt.Errorf("%w (lock file %s)", errLockBusy, path)

	for attempt := 0; attempt < 4; attempt++ {
		err := a.createExclusive(path, content, 0o644)
		if err == nil {
			return lock, nil
		}
		if !os.IsExist(err) {
			return autoLock{}, err
		}
		data, readErr := a.fs.ReadFile(path)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			return autoLock{}, readErr
		}
		info, statErr := a.fs.Stat(path)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				continue
			}
			return autoLock{}, statErr
		}
		if !a.lockIsStale(data, info, maxAge) {
			return autoLock{}, busyErr
		}

		// Move the stale lock out of the way. If a fresh lock appeared after our
		// read, the moved bytes will not match and we restore it.
		quarantine := fmt.Sprintf("%s.stale.%s", path, token)
		if err := a.fs.Rename(path, quarantine); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return autoLock{}, err
		}
		moved, movedErr := a.fs.ReadFile(quarantine)
		if movedErr != nil || string(moved) != string(data) {
			if movedErr == nil {
				_ = a.createExclusive(path, moved, 0o644)
			}
			_ = a.fs.Remove(quarantine)
			return autoLock{}, busyErr
		}
		_ = a.fs.Remove(quarantine)
	}
	return autoLock{}, busyErr
}

// acquireAutoLock takes the exclusive automatic-run lock without waiting.
func (a *app) acquireAutoLock(root string) (autoLock, error) {
	return a.acquireLock(root, autoLockRelPath, autoLockMaxAge)
}

// acquireLessonLock serializes every LESSONS.md writer. It waits briefly for
// another save or automatic run to release the lock.
func (a *app) acquireLessonLock(root string) (autoLock, error) {
	var lastErr error
	for attempt := 0; attempt < lessonLockRetryAttempts; attempt++ {
		lock, err := a.acquireLock(root, lessonsLockRelPath, autoLockMaxAge)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, errLockBusy) {
			return autoLock{}, err
		}
		lastErr = err
		if attempt+1 < lessonLockRetryAttempts {
			time.Sleep(lessonLockRetryWait)
		}
	}
	return autoLock{}, lastErr
}

// releaseAutoLock removes the lock only when it still holds this run's token.
// On Windows a concurrent reader can briefly block removal, so retry a few
// times instead of leaving a live lock behind.
func (a *app) releaseAutoLock(lock autoLock) {
	data, err := a.fs.ReadFile(lock.path)
	if err != nil {
		return
	}
	owner, ok := parseAutoLockOwner(data)
	if !ok || owner.token != lock.token {
		return
	}
	for attempt := 0; attempt < 50; attempt++ {
		err = a.fs.Remove(lock.path)
		if err == nil || os.IsNotExist(err) {
			return
		}
		if _, statErr := a.fs.Stat(lock.path); os.IsNotExist(statErr) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (a *app) rotateAuditLog(path string) error {
	for i := autoAuditBackups; i >= 1; i-- {
		target := fmt.Sprintf("%s.%d", path, i)
		if i == autoAuditBackups {
			if err := a.fs.Remove(target); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		prev := path
		if i > 1 {
			prev = fmt.Sprintf("%s.%d", path, i-1)
		}
		if err := a.fs.Rename(prev, target); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func truncateAuditString(s string, maxBytes int) string {
	s = strings.ToValidUTF8(s, "")
	if len(s) <= maxBytes {
		return s
	}
	const suffix = "... [truncated]"
	if maxBytes <= len(suffix) {
		return suffix[:maxBytes]
	}
	limit := maxBytes - len(suffix)
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + suffix
}

// compactAuditLine builds one JSON line that fits in maxBytes. Oversized
// entries are truncated and marked with truncated=true so one huge field or
// list cannot break the audit size bound.
func compactAuditLine(entry autoAuditEntry, maxBytes int) ([]byte, error) {
	data, err := json.Marshal(entry)
	if err != nil {
		return nil, err
	}
	if len(data)+1 <= maxBytes {
		return append(data, '\n'), nil
	}
	entry.Truncated = true
	entry.Saved = append([]string(nil), entry.Saved...)
	entry.Removed = append([]string(nil), entry.Removed...)
	entry.Skipped = append([]autoSkipped(nil), entry.Skipped...)
	entry.Warnings = append([]string(nil), entry.Warnings...)
	entry.Errors = append([]string(nil), entry.Errors...)
	for i := range entry.Warnings {
		entry.Warnings[i] = truncateAuditString(entry.Warnings[i], autoAuditFieldMaxBytes)
	}
	for i := range entry.Saved {
		entry.Saved[i] = truncateAuditString(entry.Saved[i], autoAuditFieldMaxBytes)
	}
	for i := range entry.Removed {
		entry.Removed[i] = truncateAuditString(entry.Removed[i], autoAuditFieldMaxBytes)
	}
	for i := range entry.Skipped {
		entry.Skipped[i].Text = truncateAuditString(entry.Skipped[i].Text, autoAuditFieldMaxBytes)
	}
	for i := range entry.Errors {
		entry.Errors[i] = truncateAuditString(entry.Errors[i], autoAuditFieldMaxBytes)
	}
	for {
		data, err = json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		if len(data)+1 <= maxBytes {
			return append(data, '\n'), nil
		}
		switch {
		case len(entry.Removed) > 0:
			entry.Removed = entry.Removed[:len(entry.Removed)-1]
		case len(entry.Skipped) > 0:
			entry.Skipped = entry.Skipped[:len(entry.Skipped)-1]
		case len(entry.Warnings) > 0:
			entry.Warnings = entry.Warnings[:len(entry.Warnings)-1]
		case len(entry.Errors) > 0:
			entry.Errors = entry.Errors[:len(entry.Errors)-1]
		case len(entry.Saved) > 0:
			entry.Saved = entry.Saved[:len(entry.Saved)-1]
		default:
			return nil, fmt.Errorf("audit entry exceeds %d bytes after compaction", maxBytes)
		}
	}
}

func (a *app) appendAutoAudit(root string, cfg autoConfig, result autoRunResult) error {
	p := filepath.Join(root, filepath.FromSlash(cfg.AuditLog))
	entry := autoAuditEntry{
		Time:     a.now().Format(time.RFC3339),
		Trigger:  result.Trigger,
		Saved:    result.Saved,
		Removed:  result.Removed,
		Skipped:  result.Skipped,
		Warnings: result.Warnings,
		Errors:   result.Errors,
	}
	line, err := compactAuditLine(entry, autoAuditMaxBytes)
	if err != nil {
		return err
	}
	if err := a.fs.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	content := []byte{}
	if data, readErr := a.fs.ReadFile(p); readErr == nil {
		content = data
	}
	if len(content) > 0 && len(content)+len(line) > autoAuditMaxBytes {
		if err := a.rotateAuditLog(p); err != nil {
			return err
		}
		content = nil
	}
	if len(content) > 0 && !strings.HasSuffix(string(content), "\n") {
		content = append(content, '\n')
	}
	content = append(content, line...)
	return a.writeFileAtomic(p, content, 0o644)
}

func (a *app) cmdAutoSetEnabled(root string, enable bool) int {
	cfg, err := a.loadAutoConfig(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	cfg.Enabled = enable
	if err := a.saveAutoConfig(root, cfg); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if enable {
		fmt.Fprintln(a.stdout, "auto: enabled")
	} else {
		fmt.Fprintln(a.stdout, "auto: disabled")
	}
	return 0
}

func (a *app) cmdAutoStatus(root string, args []string) int {
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			fmt.Fprint(a.stderr, autoUsage())
			return 2
		}
	}
	cfg, err := a.loadAutoConfig(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	envDisabled := autoEnvDisabled(a.getenv)
	effective := autoEnabled(a, cfg)
	hooks := map[string]string{}
	gitDir := a.hookGitDir(root)
	for _, event := range []string{"post-commit", "post-merge", "pre-push"} {
		state := "absent"
		if data, err := a.fs.ReadFile(hookEventPath(gitDir, event)); err == nil && strings.Contains(string(data), hookMarker) {
			state = "installed"
		}
		hooks[event] = state
	}
	lessonCount := 0
	if data, err := a.fs.ReadFile(lessonsPath(root)); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "- [") {
				lessonCount++
			}
		}
	}
	if asJSON {
		out := map[string]any{
			"enabled":         effective,
			"config_enabled":  cfg.Enabled,
			"env_disabled":    envDisabled,
			"config":          autoConfigRelPath,
			"memory_enabled":  cfg.Memory.Enabled,
			"cleanup_enabled": cfg.Cleanup.Enabled,
			"hooks":           hooks,
			"audit_log":       cfg.AuditLog,
			"lessons":         lessonCount,
		}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, string(data))
		return 0
	}
	state := "disabled"
	if effective {
		state = "enabled"
	}
	if cfg.Enabled && envDisabled {
		state = "disabled (ICM_AUTO env override)"
	}
	fmt.Fprintf(a.stdout, "auto: %s\n", state)
	fmt.Fprintf(a.stdout, "config: %s\n", autoConfigPath(root))
	fmt.Fprintf(a.stdout, "memory: %s (sources=%s, patterns=%d, max_lines=%d)\n", onOff(cfg.Memory.Enabled), strings.Join(cfg.Memory.Sources, ","), len(cfg.Memory.Patterns), cfg.Memory.MaxLines)
	fmt.Fprintf(a.stdout, "cleanup: %s (patterns=%d, min_age_minutes=%d)\n", onOff(cfg.Cleanup.Enabled), len(cfg.Cleanup.Patterns), cfg.Cleanup.MinAgeMinutes)
	fmt.Fprintf(a.stdout, "hooks: post-commit=%s post-merge=%s pre-push=%s\n", hooks["post-commit"], hooks["post-merge"], hooks["pre-push"])
	fmt.Fprintf(a.stdout, "lessons: %d\n", lessonCount)
	fmt.Fprintf(a.stdout, "audit log: %s\n", cfg.AuditLog)
	return 0
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}
