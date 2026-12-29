package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// CLI for AI summaries: icm ai ... and icm summarize.

type aiQueueItem struct {
	ID         string `json:"id"`
	Client     string `json:"client"`
	Transcript string `json:"transcript"`
	Created    string `json:"created"`
	Status     string `json:"status"` // pending, done, failed
	Session    string `json:"session,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (a *app) readAIQueue(root string) []aiQueueItem {
	data, err := a.fs.ReadFile(a.aiQueuePath(root))
	if err != nil {
		return nil
	}
	var q []aiQueueItem
	_ = json.Unmarshal(data, &q)
	return q
}

func (a *app) writeAIQueue(root string, q []aiQueueItem) error {
	if q == nil {
		q = []aiQueueItem{}
	}
	return a.writeFileAtomic(a.aiQueuePath(root), []byte(memJSON(q)+"\n"), 0o644)
}

func (a *app) aiStatusMap(root string) map[string]any {
	cfg := a.effectiveAIConfig(root)
	pending := 0
	for _, p := range a.readProposals(root) {
		if p.Status == "pending" {
			pending++
		}
	}
	queued := 0
	for _, q := range a.readAIQueue(root) {
		if q.Status == "pending" {
			queued++
		}
	}
	keyEnv := aiKeyEnv(cfg.Provider)
	out := map[string]any{
		"mode":            cfg.Mode,
		"provider":        cfg.Provider,
		"model":           cfg.Model,
		"key_present":     cfg.KeyPresent,
		"key_env":         keyEnv,
		"calls_today":     a.aiCallsToday(root),
		"daily_limit":     cfg.DailyLimit,
		"pending":         pending,
		"queue_pending":   queued,
		"has_command":     cfg.Command != "",
		"command_set":     cfg.Command != "",
		"off_for_process": strings.ToLower(strings.TrimSpace(a.getenv("ICM_AI"))) == "0" || strings.EqualFold(a.getenv("ICM_AI"), "off"),
		"notes":           "No key values are ever shown. Keys come from environment variables only.",
	}
	if cfg.Provider == "command" {
		out["key_present"] = cfg.Command != ""
		out["key_env"] = ""
	}
	return out
}

func (a *app) cmdAI(root string, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(a.stdout, `usage: icm ai <command>

Commands:
  status [--json]                 Mode, provider, model, key presence, calls today, pending
  setup --provider P [--model M] [--mode assist|auto|off] [--command PROG] [--arg A] [--daily-limit N]
                                  Save user settings (keys stay in environment variables)
  enable | disable                Set mode assist or off
  test                            One fixed provider call; reports latency
  summarize <file> [--client C] [--dry-run] [--keep-transcript] [--json]
                                  Summarize a transcript and save or queue memory records
  queue [--status pending|approved|rejected] [--json]
  approve <proposal-id...> | reject <proposal-id...>
  undo <batch-id>                 Archive records saved by one AI batch
  capture --client C --transcript FILE [--drain [--limit N]] [--json]
                                  Add a transcript to the queue and exit (for hooks).
  list [--json]                   Show capture queue entries.
  drain [--limit N] [--dry-run] [--json]
                                  Drain queued transcripts with the AI pipeline.
  adapters [--json]               Show the harness adapter table.
  hook install|uninstall|status|print
                                  Install or remove a managed capture hook.
  run [--dry-run] [--limit N] [--from-git RANGE] [--json]
                                  Process queued sessions, or summarize git commits in a range
  import --client codex [--since 7d]
                                  Queue recent Codex session files
  hook                            Print a Claude Code SessionEnd hook snippet

Providers: claude-code, codex, anthropic, openai, google, command
Show the active mode with 'icm ai status'. Set ICM_AI=0 to turn AI off for one process.`)
		return 0
	}
	switch args[0] {
	case "status":
		m := a.aiStatusMap(root)
		if hasArg(args[1:], "--json") {
			fmt.Fprintln(a.stdout, memJSON(m))
			return 0
		}
		fmt.Fprintf(a.stdout, "mode: %s\nprovider: %s\nmodel: %s\nkey present: %v\ncalls today: %v of %v\npending proposals: %v\nqueued transcripts: %v\n",
			m["mode"], orDash(m["provider"].(string)), orDash(m["model"].(string)), m["key_present"], m["calls_today"], m["daily_limit"], m["pending"], m["queue_pending"])
		if m["mode"] == aiModeOff {
			fmt.Fprintln(a.stdout, "AI summaries are off. Turn on with: icm ai setup --provider <name> --mode assist")
		}
		return 0
	case "setup":
		return a.cmdAISetup(args[1:])
	case "enable", "disable":
		cfg := a.readUserAIConfig()
		if args[0] == "enable" {
			if cfg.Provider == "" {
				fmt.Fprintln(a.stderr, "error: set a provider first: icm ai setup --provider <name> --mode assist")
				return 1
			}
			cfg.Mode = aiModeAssist
		} else {
			cfg.Mode = aiModeOff
		}
		if err := a.writeUserAIConfig(cfg); err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "AI mode: %s\n", cfg.Mode)
		return 0
	case "test":
		return a.cmdAITest(root)
	case "summarize":
		return a.cmdSummarize(root, args[1:])
	case "queue":
		filter := ""
		wantJSON := false
		for i := 1; i < len(args); i++ {
			if v, ni, ok, err := flagValue(args, i, "status"); ok {
				if err != nil {
					fmt.Fprintln(a.stderr, "error:", err)
					return 2
				}
				filter, i = v, ni
			} else if args[i] == "--json" {
				wantJSON = true
			}
		}
		var pending []aiProposal
		all := a.readProposals(root)
		for _, p := range all {
			if filter == "" && p.Status != "pending" {
				continue
			}
			if filter != "" && p.Status != filter {
				continue
			}
			pending = append(pending, p)
		}
		if pending == nil {
			pending = []aiProposal{}
		}
		if wantJSON {
			fmt.Fprintln(a.stdout, memJSON(map[string]any{"count": len(pending), "proposals": pending}))
			return 0
		}
		if len(pending) == 0 {
			fmt.Fprintln(a.stdout, "(no pending proposals)")
			return 0
		}
		for _, p := range pending {
			fmt.Fprintf(a.stdout, "%s  [%s/%s]  %s\n", p.ID, p.Scope, p.Kind, p.Text)
		}
		return 0
	case "approve", "reject":
		if len(args) < 2 {
			fmt.Fprintf(a.stderr, "error: icm ai %s needs at least one proposal id\n", args[0])
			return 2
		}
		for _, pid := range args[1:] {
			if args[0] == "approve" {
				rec, err := a.approveProposal(root, pid)
				if err != nil {
					fmt.Fprintln(a.stderr, "error:", err)
					return 1
				}
				fmt.Fprintf(a.stdout, "Approved %s -> %s\n", pid, rec.ID)
			} else {
				if err := a.rejectProposal(root, pid); err != nil {
					fmt.Fprintln(a.stderr, "error:", err)
					return 1
				}
				fmt.Fprintf(a.stdout, "Rejected %s\n", pid)
			}
		}
		return 0
	case "undo":
		if len(args) < 2 {
			fmt.Fprintln(a.stderr, "error: usage: icm ai undo <batch-id>")
			return 2
		}
		n, err := a.undoAIBatch(root, args[1])
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintf(a.stdout, "Archived %d record(s) from batch %s\n", n, args[1])
		return 0
	case "capture":
		if a.getenv("ICM_CAPTURE_WORKER") == "1" && len(args) == 1 && (args[0] == "drain" || args[0] == "capture") {
			return a.cmdICMCaptureBackground(root)
		}
		if len(args) == 1 {
			fmt.Fprintln(a.stdout, "usage: icm ai capture [--client C --transcript FILE | list | drain]")
			fmt.Fprintln(a.stdout, "  --drain drains queued entries after queueing. Use --background to spawn a detached worker.")
			return 0
		}
		if len(args) > 1 && args[1] == "list" {
			return a.cmdCaptureList(root, args[2:])
		}
		if len(args) > 1 && args[1] == "drain" {
			return a.cmdAIDrain(root, args[2:])
		}
		if len(args) > 1 && args[1] == "background" {
			return a.cmdAIDrainBackground(root, args[2:])
		}
		return a.cmdICMCapture(root, args[1:])
	case "list", "capture list":
		rest := args[1:]
		if args[0] == "capture list" {
			rest = args[2:]
		}
		return a.cmdCaptureList(root, rest)
	case "drain", "capture drain":
		rest := args[1:]
		if args[0] == "capture drain" {
			rest = args[2:]
		}
		return a.cmdAIDrain(root, rest)
	case "run":
		return a.cmdAIRun(root, args[1:])
	case "import":
		return a.cmdAIImport(root, args[1:])
	case "adapters":
		return a.cmdAICaptureAdapters(hasArg(args[1:], "--json"))
	case "hook":
		if len(args) > 1 && (args[1] == "install" || args[1] == "uninstall" || args[1] == "status" || args[1] == "print") {
			return a.cmdAIHook(root, args[1:])
		}
		fmt.Fprintln(a.stdout, "Print a Claude Code SessionEnd snippet (opt-in). It only queues the transcript and returns at once:")
		fmt.Fprintln(a.stdout)
		fmt.Fprintln(a.stdout, string(captureHookJSON("claude")))
		fmt.Fprintln(a.stdout)
		fmt.Fprintln(a.stdout, "Install it with: icm ai hook install --client claude")
		fmt.Fprintln(a.stdout, "Queue one transcript with: icm ai capture --client claude --transcript FILE")
		return 0
	default:
		fmt.Fprintf(a.stderr, "error: unknown ai command: %s\n", args[0])
		return 2
	}
}

func (a *app) cmdAISetup(args []string) int {
	cfg := a.readUserAIConfig()
	argsSet := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case strings.HasPrefix(arg, "--provider"):
			v, ni, ok, err := flagValue(args, i, "provider")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --provider needs a value")
				return 2
			}
			v = strings.ToLower(strings.TrimSpace(v))
			if !aiProviders[v] {
				fmt.Fprintf(a.stderr, "error: unknown provider %q (use claude-code, codex, anthropic, openai, google, or command)\n", v)
				return 2
			}
			cfg.Provider, i = v, ni
		case strings.HasPrefix(arg, "--model"):
			v, ni, _, err := flagValue(args, i, "model")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			cfg.Model, i = v, ni
		case strings.HasPrefix(arg, "--mode"):
			v, ni, _, err := flagValue(args, i, "mode")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			v = strings.ToLower(strings.TrimSpace(v))
			if aiModeRank(v) < 0 {
				fmt.Fprintln(a.stderr, "error: --mode must be off, assist, or auto")
				return 2
			}
			cfg.Mode, i = v, ni
		case strings.HasPrefix(arg, "--command"):
			v, ni, _, err := flagValue(args, i, "command")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			cfg.Command, i = strings.TrimSpace(v), ni
		case strings.HasPrefix(arg, "--arg"):
			v, ni, _, err := flagValue(args, i, "arg")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			if !argsSet {
				cfg.Args = nil
				argsSet = true
			}
			cfg.Args = append(cfg.Args, v)
			i = ni
		case strings.HasPrefix(arg, "--daily-limit"):
			v, ni, _, err := flagValue(args, i, "daily-limit")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			n := 0
			if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n <= 0 || n > 10000 {
				fmt.Fprintln(a.stderr, "error: --daily-limit must be between 1 and 10000")
				return 2
			}
			cfg.DailyLimit, i = n, ni
		default:
			fmt.Fprintf(a.stderr, "error: unknown flag: %s\n", arg)
			return 2
		}
	}
	if cfg.Provider == "" {
		fmt.Fprintln(a.stderr, "error: --provider is required: claude-code, codex, anthropic, openai, google, or command")
		return 2
	}
	if cfg.Provider == "command" && cfg.Command == "" {
		fmt.Fprintln(a.stderr, "error: provider 'command' needs --command <program>")
		return 2
	}
	if aiModeRank(cfg.Mode) < 0 {
		cfg.Mode = aiModeAssist
	}
	if err := a.writeUserAIConfig(cfg); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	eff := a.effectiveAIConfig("")
	fmt.Fprintf(a.stdout, "Saved AI settings: provider=%s model=%s mode=%s daily_limit=%d key_present=%v\n", eff.Provider, eff.Model, eff.Mode, eff.DailyLimit, eff.KeyPresent)
	if !eff.KeyPresent && eff.Provider != "command" {
		fmt.Fprintf(a.stdout, "Credential not found. Set %s in your environment (never in repo files).\n", aiKeyEnv(eff.Provider))
	}
	return 0
}

func (a *app) cmdAITest(root string) int {
	cfg := a.effectiveAIConfig(root)
	if err := a.aiReady(cfg); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if calls := a.aiCallsToday(root); calls >= cfg.DailyLimit {
		fmt.Fprintf(a.stderr, "error: daily AI call limit reached (%d of %d)\n", calls, cfg.DailyLimit)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	start := time.Now()
	text, usage, err := a.aiComplete(ctx, cfg, "test", "You are a connection test. Reply with OK.", aiFixedTestPrompt)
	entry := aiAuditEntry{Job: "test", Provider: cfg.Provider, Model: cfg.Model, CharsSent: len(aiFixedTestPrompt), PromptTok: usage.PromptTokens, OutputTok: usage.CompletionTokens, DurationMS: time.Since(start).Milliseconds()}
	if err != nil {
		entry.Status = "error"
		entry.Error = aiTrim(err.Error())
		_ = a.appendAIAudit(root, entry)
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	entry.Status = "ok"
	_ = a.appendAIAudit(root, entry)
	fmt.Fprintf(a.stdout, "Provider %s (%s) answered in %d ms: %s\n", cfg.Provider, cfg.Model, entry.DurationMS, aiTrim(scrubAISecrets(text)))
	return 0
}

func (a *app) cmdSummarize(root string, args []string) int {
	opts := aiSummarizeOpts{}
	wantJSON := false
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dry-run":
			opts.DryRun = true
		case arg == "--keep-transcript":
			opts.KeepTranscript = true
		case arg == "--json":
			wantJSON = true
		case arg == "--client" || strings.HasPrefix(arg, "--client="):
			v, ni, _, err := flagValue(args, i, "client")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			opts.ClientLabel, i = v, ni
		case arg == "--text" || strings.HasPrefix(arg, "--text="):
			v, ni, _, err := flagValue(args, i, "text")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			opts.Text, i = v, ni
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(a.stderr, "error: unknown flag: %s\n", arg)
			return 2
		default:
			pos = append(pos, arg)
		}
	}
	if opts.TranscriptPath == "" && len(pos) > 0 {
		opts.TranscriptPath = pos[0]
	}
	if opts.TranscriptPath == "" && opts.Text == "" {
		fmt.Fprintln(a.stderr, "error: usage: icm summarize <transcript-file> [--client C] [--dry-run] [--json]")
		return 2
	}
	res, err := a.aiSummarize(root, opts)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if wantJSON {
		fmt.Fprintln(a.stdout, memJSON(res))
		return 0
	}
	if res.DryRun {
		fmt.Fprintf(a.stdout, "Dry run: would send %d characters to provider %s with %d related record(s). No provider call was made.\n", res.CharsSent, res.Mode, res.RelatedCount)
		return 0
	}
	fmt.Fprintf(a.stdout, "Session %s (%s)\nSummary: %s\n", res.SessionID, res.SessionFile, res.Title)
	for _, r := range res.Saved {
		fmt.Fprintf(a.stdout, "  saved %s [%s/%s] %s\n", r.ID, r.Scope, r.Kind, r.Text)
	}
	for _, p := range res.Proposals {
		fmt.Fprintf(a.stdout, "  proposed %s [%s/%s] %s\n", p.ID, p.Scope, p.Kind, p.Text)
	}
	if len(res.Proposals) > 0 {
		fmt.Fprintln(a.stdout, "Approve with: icm ai approve <id>   Reject with: icm ai reject <id>")
	}
	if len(res.Saved) > 0 {
		fmt.Fprintf(a.stdout, "Undo this batch with: icm ai undo %s\n", res.BatchID)
	}
	if res.SkippedDup > 0 {
		fmt.Fprintf(a.stdout, "Skipped %d duplicate record(s).\n", res.SkippedDup)
	}
	return 0
}

func (a *app) cmdAICapture(root string, args []string) int {
	client, transcript := "", ""
	for i := 0; i < len(args); i++ {
		if v, ni, ok, err := flagValue(args, i, "client"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			client, i = v, ni
		} else if v, ni, ok, err := flagValue(args, i, "transcript"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			transcript, i = v, ni
		}
	}
	if client == "" {
		client = "unknown"
	}
	abs, err := a.aiValidateTranscriptPath(root, transcript)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if info, statErr := a.fs.Stat(abs); statErr != nil || info.IsDir() {
		fmt.Fprintf(a.stderr, "error: cannot read transcript: %s\n", abs)
		return 1
	}
	q := a.readAIQueue(root)
	for _, it := range q {
		if it.Transcript == abs && it.Status == "pending" {
			fmt.Fprintf(a.stdout, "Already queued: %s\n", it.ID)
			return 0
		}
	}
	now := a.now()
	item := aiQueueItem{ID: "q" + memHash(now.Format(time.RFC3339Nano) + "|" + abs)[:8], Client: client, Transcript: abs, Created: now.Format("2006-01-02 15:04:05"), Status: "pending"}
	q = append(q, item)
	if err := a.writeAIQueue(root, q); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Queued %s\n", item.ID)
	return 0
}

func (a *app) cmdAIRun(root string, args []string) int {
	dry, wantJSON := false, false
	limit := 1
	fromGit := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dry-run":
			dry = true
		case arg == "--json":
			wantJSON = true
		case arg == "--limit" || strings.HasPrefix(arg, "--limit="):
			v, ni, _, err := flagValue(args, i, "limit")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			n := 0
			if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n <= 0 {
				fmt.Fprintln(a.stderr, "error: --limit must be a positive integer")
				return 2
			}
			limit, i = n, ni
		case arg == "--from-git" || strings.HasPrefix(arg, "--from-git="):
			v, ni, _, err := flagValue(args, i, "from-git")
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			fromGit, i = v, ni
		default:
			fmt.Fprintf(a.stderr, "error: unknown flag: %s\n", arg)
			return 2
		}
	}
	if fromGit != "" {
		out, err := a.runOutput("git", "log", "--format=%h %s%n%b", fromGit)
		if err != nil || strings.TrimSpace(string(out)) == "" {
			fmt.Fprintln(a.stderr, "error: cannot read git commits for range", fromGit)
			return 1
		}
		res, err := a.aiSummarize(root, aiSummarizeOpts{Text: string(out), ClientLabel: "git"})
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		if wantJSON {
			fmt.Fprintln(a.stdout, memJSON(res))
		} else {
			fmt.Fprintf(a.stdout, "Session %s: %d saved, %d proposed\n", res.SessionID, len(res.Saved), len(res.Proposals))
		}
		return 0
	}
	cfg := a.effectiveAIConfig(root)
	if cfg.Mode == aiModeOff {
		fmt.Fprintln(a.stderr, "error:", errAIOff())
		return 1
	}
	if dry {
		// Dry run only reports the queue, never calls a provider.
		var pending []aiQueueItem
		for _, it := range a.readAIQueue(root) {
			if it.Status == "pending" {
				pending = append(pending, it)
			}
		}
		// The capture queue is a second entry point. A dry run reports both so the
		// total is honest, and a real run drains it after the old queue.
		capPending := 0
		if capQ, err := a.readCaptureQueue(root); err == nil {
			for _, it := range capQ.Items {
				if it.Status == captureStatePending {
					capPending++
				}
			}
		}
		fmt.Fprintf(a.stdout, "Dry run: %d queued transcript(s), mode %s. No provider call was made.\n", len(pending)+capPending, cfg.Mode)
		if capPending > 0 {
			fmt.Fprintf(a.stdout, "capture: %d queued transcript(s)\n", capPending)
		}
		return 0
	}
	// One worker at a time. The lock is the existing lock helper.
	lock, err := a.acquireLock(root, "graphify-out/ai/worker.lock", autoLockMaxAge)
	if err != nil {
		fmt.Fprintln(a.stderr, "error: another AI worker is running")
		return 1
	}
	defer a.releaseAutoLock(lock)
	q := a.readAIQueue(root)
	processed := 0
	var lastErr error
	for i := range q {
		if processed >= limit {
			break
		}
		if q[i].Status != "pending" {
			continue
		}
		res, err := a.aiSummarize(root, aiSummarizeOpts{TranscriptPath: q[i].Transcript, ClientLabel: q[i].Client})
		if err != nil {
			q[i].Status = "failed"
			q[i].Error = aiTrim(err.Error())
			lastErr = err
		} else {
			q[i].Status = "done"
			q[i].Session = res.SessionID
		}
		processed++
	}
	if err := a.writeAIQueue(root, q); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if lastErr != nil {
		fmt.Fprintln(a.stderr, "error:", lastErr)
		return 1
	}
	fmt.Fprintf(a.stdout, "Processed %d queued transcript(s).\n", processed)
	// Drain the capture queue as well so a transcript queued by a hook is not
	// left pending. The capture drainer takes its own lock, so the two workers
	// can run side by side without blocking each other.
	if capQ, err := a.readCaptureQueue(root); err == nil {
		pending := 0
		for _, it := range capQ.Items {
			if it.Status == captureStatePending {
				pending++
			}
		}
		if pending > 0 {
			capRes, capErr := a.drainCaptureQueue(root, limit, false)
			if capErr != nil {
				fmt.Fprintln(a.stderr, "error:", capErr)
				return 1
			}
			fmt.Fprintf(a.stdout, "Processed %d capture transcript(s).\n", capRes.Drained)
			if capRes.Failed > 0 {
				lastErr = fmt.Errorf("%d capture item(s) failed", capRes.Failed)
			}
		}
	}
	if lastErr != nil {
		fmt.Fprintln(a.stderr, "error:", lastErr)
		return 1
	}
	return 0
}

// parseAISince parses 7d or 24h into a duration.
func parseAISince(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 7 * 24 * time.Hour, nil
	}
	if strings.HasSuffix(s, "d") {
		var d int
		if _, err := fmt.Sscanf(s, "%dd", &d); err != nil || d <= 0 {
			return 0, errText("--since must look like 7d or 24h")
		}
		return time.Duration(d) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, errText("--since must look like 7d or 24h")
	}
	return d, nil
}

func (a *app) cmdAIImport(root string, args []string) int {
	client, since := "codex", "7d"
	for i := 0; i < len(args); i++ {
		if v, ni, ok, err := flagValue(args, i, "client"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			client, i = v, ni
		} else if v, ni, ok, err := flagValue(args, i, "since"); ok {
			if err != nil {
				fmt.Fprintln(a.stderr, "error:", err)
				return 2
			}
			since, i = v, ni
		} else {
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[i])
			return 2
		}
	}
	if client != "codex" {
		fmt.Fprintln(a.stderr, "error: import supports --client codex")
		return 2
	}
	window, err := parseAISince(since)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 2
	}
	home, err := a.homeDir()
	if err != nil || home == "" {
		fmt.Fprintln(a.stderr, "error: cannot find home folder")
		return 1
	}
	base := filepath.Join(home, ".codex", "sessions")
	cutoff := a.now().Add(-window)
	q := a.readAIQueue(root)
	queued := map[string]bool{}
	for _, it := range q {
		queued[it.Transcript] = true
	}
	added := 0
	_ = a.fs.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().Before(cutoff) {
			return nil
		}
		abs, _ := filepath.Abs(path)
		if queued[abs] {
			return nil
		}
		now := a.now()
		q = append(q, aiQueueItem{ID: "q" + memHash(now.Format(time.RFC3339Nano) + "|" + abs + fmt.Sprint(added))[:8], Client: client, Transcript: abs, Created: now.Format("2006-01-02 15:04:05"), Status: "pending"})
		queued[abs] = true
		added++
		return nil
	})
	if err := a.writeAIQueue(root, q); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "Queued %d %s session file(s) from the last %s.\n", added, client, since)
	return 0
}
