package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AI summary settings. User settings live in $ICM_HOME/config.json (default
// ~/.icm/config.json). A repo file icm/ai.json may only lower the mode; every
// other field in it is ignored so repo files can never pick a program or key.

const (
	aiModeOff    = "off"
	aiModeAssist = "assist"
	aiModeAuto   = "auto"
	aiDefaultCap = 50
)

var aiProviders = map[string]bool{
	"claude-code": true, "codex": true, "anthropic": true, "openai": true, "google": true, "command": true,
}

type userAIConfig struct {
	Mode       string   `json:"mode,omitempty"`
	Provider   string   `json:"provider,omitempty"`
	Model      string   `json:"model,omitempty"`
	Command    string   `json:"command,omitempty"`
	Args       []string `json:"args,omitempty"`
	DailyLimit int      `json:"daily_limit,omitempty"`
}

type aiConfig struct {
	Mode       string
	Provider   string
	Model      string
	Command    string
	Args       []string
	DailyLimit int
	KeyPresent bool
}

func aiModeRank(mode string) int {
	switch mode {
	case aiModeAuto:
		return 2
	case aiModeAssist:
		return 1
	case aiModeOff:
		return 0
	}
	return -1
}

func (a *app) userConfigPath() string {
	return filepath.Join(a.globalMemoryRoot(), "config.json")
}

func (a *app) readUserAIConfig() userAIConfig {
	var root struct {
		AI userAIConfig `json:"ai"`
	}
	data, err := a.fs.ReadFile(a.userConfigPath())
	if err != nil {
		return userAIConfig{}
	}
	_ = json.Unmarshal(data, &root)
	return root.AI
}

func (a *app) writeUserAIConfig(cfg userAIConfig) error {
	return a.writeFileAtomic(a.userConfigPath(), []byte(memJSON(map[string]any{"ai": cfg})+"\n"), 0o600)
}

// repoAIMode reads icm/ai.json and returns only its mode. Unknown fields,
// providers, commands, and keys are ignored on purpose.
func (a *app) repoAIMode(root string) string {
	data, err := a.fs.ReadFile(filepath.Join(root, "icm", "ai.json"))
	if err != nil {
		return ""
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return ""
	}
	mode, _ := raw["mode"].(string)
	if aiModeRank(mode) < 0 {
		return ""
	}
	return mode
}

// effectiveAIConfig merges defaults, user settings, the repo mode ceiling,
// and ICM_AI=0 (force off for one process).
func (a *app) effectiveAIConfig(root string) aiConfig {
	u := a.readUserAIConfig()
	cfg := aiConfig{
		Mode:       strings.ToLower(strings.TrimSpace(u.Mode)),
		Provider:   strings.ToLower(strings.TrimSpace(u.Provider)),
		Model:      strings.TrimSpace(u.Model),
		Command:    strings.TrimSpace(u.Command),
		Args:       u.Args,
		DailyLimit: u.DailyLimit,
	}
	if aiModeRank(cfg.Mode) < 0 {
		cfg.Mode = aiModeOff
	}
	if cfg.DailyLimit <= 0 {
		cfg.DailyLimit = aiDefaultCap
	}
	if repoMode := a.repoAIMode(root); repoMode != "" && aiModeRank(repoMode) < aiModeRank(cfg.Mode) {
		cfg.Mode = repoMode
	}
	switch strings.ToLower(strings.TrimSpace(a.getenv("ICM_AI"))) {
	case "0", "false", "off", "no", "disabled":
		cfg.Mode = aiModeOff
	}
	cfg.Provider, cfg.Model, cfg.KeyPresent = a.providerKeyState(cfg.Provider, cfg.Model)
	return cfg
}

func aiDefaultModel(provider string) string {
	switch provider {
	case "claude-code":
		return "haiku"
	case "anthropic":
		return "claude-3-5-haiku-latest"
	case "openai":
		return "gpt-4o-mini"
	case "google":
		return "gemini-2.0-flash"
	}
	return ""
}

func aiKeyEnv(provider string) string {
	switch provider {
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "openai":
		return "OPENAI_API_KEY"
	case "google":
		return "GEMINI_API_KEY"
	}
	return ""
}

// providerKeyState fills the default model and reports whether the provider's
// required credential or program is present. It never returns a key value.
func (a *app) providerKeyState(provider, model string) (string, string, bool) {
	if model == "" {
		model = aiDefaultModel(provider)
	}
	switch provider {
	case "anthropic", "openai", "google":
		env := aiKeyEnv(provider)
		return provider, model, strings.TrimSpace(a.getenv(env)) != ""
	case "claude-code":
		_, err := a.lookPath("claude")
		return provider, model, err == nil
	case "codex":
		_, err := a.lookPath("codex")
		return provider, model, err == nil
	case "command":
		return provider, model, true
	}
	return provider, model, false
}

func (a *app) aiReady(cfg aiConfig) error {
	if cfg.Mode == aiModeOff {
		return errAIOff()
	}
	if !aiProviders[cfg.Provider] {
		return errText("no AI provider set; run 'icm ai setup --provider <name> --mode assist'")
	}
	if cfg.Provider == "command" && cfg.Command == "" {
		return errText("provider 'command' needs --command <program>; run 'icm ai setup --provider command --command <program>'")
	}
	if !cfg.KeyPresent {
		return errText("provider " + cfg.Provider + " is not ready: missing credential or program")
	}
	return nil
}

type aiError string

func (e aiError) Error() string { return string(e) }
func errText(s string) error    { return aiError(s) }
func errAIOff() error {
	return errText("AI mode is off (enable with 'icm ai enable' or ICM_AI=0 is set)")
}

// aiCallsToday counts provider calls recorded in the audit log for today.
func (a *app) aiCallsToday(root string) int {
	return a.aiCallsOn(root, a.now().Format("2006-01-02"))
}

func (a *app) aiCallsOn(root, day string) int {
	data, err := a.fs.ReadFile(a.aiAuditPath(root))
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e struct {
			Time string `json:"time"`
			Job  string `json:"job"`
		}
		if json.Unmarshal([]byte(line), &e) == nil && strings.HasPrefix(e.Time, day) && e.Job != "" {
			n++
		}
	}
	return n
}

func (a *app) aiDir(root string) string {
	return filepath.Join(root, "graphify-out", "ai")
}
func (a *app) aiAuditPath(root string) string {
	return filepath.Join(a.aiDir(root), "audit.log")
}
func (a *app) aiProposalsPath(root string) string {
	return filepath.Join(a.aiDir(root), "proposals.json")
}
func (a *app) aiQueuePath(root string) string {
	return filepath.Join(a.aiDir(root), "queue.json")
}
func (a *app) aiBatchesPath(root string) string {
	return filepath.Join(a.aiDir(root), "batches.json")
}
func (a *app) sessionsDir(scope, root string) string {
	if scope == scopeGlobal {
		return filepath.Join(a.globalMemoryRoot(), "sessions")
	}
	return filepath.Join(root, "graphify-out", "sessions")
}

// aiAuditEntry is one JSON line in the AI audit log. No transcript or memory
// text is stored here.
type aiAuditEntry struct {
	Time       string `json:"time"`
	Job        string `json:"job"`
	Session    string `json:"session,omitempty"`
	Provider   string `json:"provider,omitempty"`
	Model      string `json:"model,omitempty"`
	CharsSent  int    `json:"chars_sent,omitempty"`
	PromptTok  int    `json:"prompt_tokens,omitempty"`
	OutputTok  int    `json:"output_tokens,omitempty"`
	Status     string `json:"status"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (a *app) appendAIAudit(root string, e aiAuditEntry) error {
	if e.Time == "" {
		e.Time = a.now().Format("2006-01-02T15:04:05Z07:00")
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	lock, err := a.acquireRepoMutationLock(root)
	if err != nil {
		return err
	}
	defer a.releaseAutoLock(lock)
	p := a.aiAuditPath(root)
	var content string
	if data, err := a.fs.ReadFile(p); err == nil {
		content = string(data)
	} else if !os.IsNotExist(err) {
		return err
	}
	content += string(line) + "\n"
	if len(content) > 128*1024 {
		lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
		if len(lines) > 500 {
			content = strings.Join(lines[len(lines)-500:], "\n") + "\n"
		}
	}
	return a.writeFileAtomic(p, []byte(content), 0o644)
}

// aiToday is shared by tests.
func (a *app) aiToday() string { return a.now().Format("2006-01-02") }

var _ = time.Now
