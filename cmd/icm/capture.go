package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Capture state is harness independent. An adapter only reports a client, a
// session id, and a transcript path. The core queues that path. The core never
// reads or parses a transcript in the hook.

const (
	captureQueueRelPath = "graphify-out/ai/capture-queue.json"
	captureLockRelPath  = "graphify-out/ai/capture.lock"
	captureLockMaxAge   = 5 * time.Minute
	captureStatePending = "pending"
	captureStateDone    = "done"
	captureStateFailed  = "failed"
	captureStateChanged = "changed"
	captureStateSkipped = "skipped"
)

type captureItem struct {
	ID               string `json:"id"`
	Client           string `json:"client"`
	SessionID        string `json:"session_id,omitempty"`
	Transcript       string `json:"transcript"`
	TranscriptSHA256 string `json:"transcript_sha256,omitempty"`
	QueuedAt         string `json:"queued_at"`
	Status           string `json:"status"`
	Attempts         int    `json:"attempts,omitempty"`
	LastError        string `json:"last_error,omitempty"`
	ProcessedAt      string `json:"processed_at,omitempty"`
	Source           string `json:"source,omitempty"` // hook, manual, import, drain-start
}

type captureQueue struct {
	Version int           `json:"version"`
	Items   []captureItem `json:"items"`
}

type captureDrainResult struct {
	Queued   int           `json:"queued"`
	Drained  int           `json:"drained"`
	Skipped  int           `json:"skipped"`
	Failed   int           `json:"failed"`
	Changed  int           `json:"changed"`
	Items    []captureItem `json:"items"`
	Warnings []string      `json:"warnings,omitempty"`
	Errors   []string      `json:"errors,omitempty"`
}

func captureQueuePath(root string) string {
	return filepath.Join(root, filepath.FromSlash(captureQueueRelPath))
}

func captureLockPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(captureLockRelPath))
}

func normalizeClient(client string) string {
	return strings.ToLower(strings.TrimSpace(client))
}

// validCaptureClient accepts the harness names we support plus a generic label.
// The list stays small so typos fail instead of silently writing to the queue.
func validCaptureClient(client string) bool {
	switch normalizeClient(client) {
	case "claude", "codex", "gemini", "cursor", "vscode", "agents", "generic", "manual", "unknown":
		return true
	}
	return false
}

// transcriptSHA256 returns the content hash used for duplicate detection.
func transcriptSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newCaptureID(client, sessionID, transcript, digest string) string {
	seed := strings.Join([]string{normalizeClient(client), sessionID, transcript, digest}, "\x00")
	return "c" + memHash(seed)[:8]
}

// readCaptureQueue returns a normalized queue. A missing file is empty. A
// corrupt queue is backed up and replaced so capture cannot block forever.
func (a *app) readCaptureQueue(root string) (captureQueue, error) {
	q := captureQueue{Version: 1, Items: []captureItem{}}
	data, err := a.fs.ReadFile(captureQueuePath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return q, nil
		}
		return q, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return q, nil
	}
	if err := json.Unmarshal(data, &q); err != nil {
		backup := captureQueuePath(root) + ".corrupt." + a.now().Format("20060102T150405")
		_ = a.writeFileAtomic(backup, data, 0o644)
		q = captureQueue{Version: 1, Items: []captureItem{}}
		return q, nil
	}
	if q.Version != 1 {
		// A newer queue is left alone: dropping it would lose entries. Report it
		// so the user can upgrade before a drain runs.
		return q, fmt.Errorf("unsupported capture queue version %d", q.Version)
	}
	if q.Items == nil {
		q.Items = []captureItem{}
	}
	return q, nil
}

func (a *app) writeCaptureQueue(root string, q captureQueue) error {
	if q.Version == 0 {
		q.Version = 1
	}
	if q.Items == nil {
		q.Items = []captureItem{}
	}
	// Sort a copy so the caller's slice keeps the original order.
	items := append([]captureItem(nil), q.Items...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].QueuedAt < items[j].QueuedAt })
	q.Items = items
	data, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return err
	}
	if err := a.writeFileAtomic(captureQueuePath(root), append(data, '\n'), 0o644); err != nil {
		return err
	}
	return nil
}

// queueCapture validates the transcript and appends one item. It is idempotent
// on (client, session, transcript, sha). It never starts a provider call.
func (a *app) queueCapture(root, client, sessionID, transcript, source string) (captureItem, bool, error) {
	client = normalizeClient(client)
	if client == "" {
		client = "unknown"
	}
	if !validCaptureClient(client) {
		return captureItem{}, false, fmt.Errorf("unknown client %q (use a harness name or generic)", client)
	}
	if strings.TrimSpace(transcript) == "" {
		return captureItem{}, false, fmt.Errorf("transcript path is required")
	}
	abs, err := filepath.Abs(transcript)
	if err != nil {
		return captureItem{}, false, fmt.Errorf("cannot resolve transcript path")
	}
	data, err := a.fs.ReadFile(abs)
	if err != nil {
		return captureItem{}, false, fmt.Errorf("cannot read transcript %s: %w", abs, err)
	}
	if info, statErr := a.fs.Stat(abs); statErr == nil && info.IsDir() {
		return captureItem{}, false, fmt.Errorf("transcript is a directory: %s", abs)
	}
	digest := transcriptSHA256(data)
	q, err := a.readCaptureQueue(root)
	if err != nil {
		return captureItem{}, false, err
	}
	for _, it := range q.Items {
		// Idempotency key: same client, session and transcript. A retry with the
		// same ids does not add a second item. A different session that sends the
		// same file is a different capture and is still queued. A transcript that
		// changed is queued again, because a stale entry would never drain.
		if it.Transcript == abs {
			// Same file: one item per client and session. A changed file is a
			// new capture, so a caller that rewrites the transcript gets a new
			// item and the old one can be drained or pruned by its own hash.
			if it.Client == client && it.SessionID == sessionID && it.TranscriptSHA256 == digest {
				return it, false, nil
			}
			if it.Client == client && it.SessionID == "" && it.TranscriptSHA256 == digest {
				// Older entries may not carry a session id.
				return it, false, nil
			}
		}
	}
	now := a.now().Format("2006-01-02 15:04:05")
	item := captureItem{
		ID:               newCaptureID(client, sessionID, abs, digest),
		Client:           client,
		SessionID:        sessionID,
		Transcript:       abs,
		TranscriptSHA256: digest,
		QueuedAt:         now,
		Status:           captureStatePending,
		Source:           source,
	}
	q.Items = append(q.Items, item)
	if err := a.writeCaptureQueue(root, q); err != nil {
		return captureItem{}, false, err
	}
	return item, true, nil
}

// captureDrainResult is printed by icm capture --drain.
func (a *app) drainCaptureQueue(root string, limit int, dryRun bool) (captureDrainResult, error) {
	res := captureDrainResult{Items: []captureItem{}}
	lock, err := a.acquireLock(root, captureLockRelPath, captureLockMaxAge)
	if err != nil {
		if dryRun {
			// A dry run reports the queue even when another drainer holds the lock.
			q, qErr := a.readCaptureQueue(root)
			if qErr != nil {
				return res, qErr
			}
			for _, it := range q.Items {
				if it.Status != captureStatePending {
					continue
				}
				if limit > 0 && res.Drained+res.Skipped+res.Failed+res.Changed >= limit {
					break
				}
				item := it
				if _, err := a.fs.Stat(item.Transcript); err != nil {
					item.LastError = "transcript missing"
					res.Failed++
				} else if info, _ := a.fs.Stat(item.Transcript); info != nil {
					data, _ := a.fs.ReadFile(item.Transcript)
					if transcriptSHA256(data) != item.TranscriptSHA256 {
						item.LastError = "transcript changed"
						res.Changed++
					}
				} else {
					res.Skipped++
				}
				res.Items = append(res.Items, item)
			}
			res.Warnings = append(res.Warnings, "capture queue busy; dry run only")
			return res, nil
		}
		return res, err
	}
	defer a.releaseAutoLock(lock)

	q, err := a.readCaptureQueue(root)
	if err != nil {
		return res, err
	}
	// A dry run must not need a provider or a lock. It only reports what a real
	// drain would do, so it works while AI mode is off and writes nothing.
	if dryRun {
		q, qErr := a.readCaptureQueue(root)
		if qErr != nil {
			return res, qErr
		}
		for i := range q.Items {
			it := &q.Items[i]
			if it.Status != captureStatePending {
				continue
			}
			if limit > 0 && res.Drained+res.Skipped+res.Failed+res.Changed >= limit {
				break
			}
			item := *it
			content, readErr := a.fs.ReadFile(item.Transcript)
			if readErr != nil {
				item.LastError = "transcript missing"
				res.Failed++
				res.Items = append(res.Items, item)
				continue
			}
			if transcriptSHA256(content) != item.TranscriptSHA256 {
				item.LastError = "transcript changed"
				res.Changed++
				res.Items = append(res.Items, item)
				continue
			}
			// Pending and unchanged: a real drain would summarize it.
			res.Items = append(res.Items, item)
			res.Drained++
		}
		res.Warnings = append(res.Warnings, "dry run: queue not written")
		return res, nil
	}

	// The lock makes concurrent drains safe. AI off still leaves the queue
	// untouched so nothing is lost, but the report says so.
	if cfg := a.effectiveAIConfig(root); cfg.Mode == aiModeOff {
		res.Warnings = append(res.Warnings, "AI mode is off; queue left untouched")
		for _, it := range q.Items {
			if it.Status == captureStatePending {
				item := it
				item.Source = "drain-skipped-off"
				res.Items = append(res.Items, item)
				res.Skipped++
			}
		}
		return res, nil
	}
	cfg := a.effectiveAIConfig(root)
	if cfg.Mode == aiModeOff {
		res.Warnings = append(res.Warnings, "AI mode is off; queue left untouched")
		for _, it := range q.Items {
			if it.Status == captureStatePending {
				item := it
				item.Source = "drain-skipped-off"
				res.Items = append(res.Items, item)
				res.Skipped++
			}
		}
		return res, nil
	}

	processed := 0
	for i := range q.Items {
		it := &q.Items[i]
		if it.Status != captureStatePending {
			continue
		}
		if limit > 0 && processed >= limit {
			break
		}
		processed++
		item := *it
		data, err := a.fs.Stat(item.Transcript)
		if err != nil || data.IsDir() {
			item.Status = captureStateFailed
			item.LastError = transcriptMissingMessage(item.Transcript)
			item.Attempts++
			item.ProcessedAt = a.now().Format("2006-01-02 15:04:05")
			if err := a.writeCaptureQueue(root, q); err != nil {
				res.Errors = append(res.Errors, item.ID+": write: "+err.Error())
				return res, err
			}
			q.Items[i] = item
			res.Failed++
			res.Items = append(res.Items, item)
			if err := a.writeCaptureQueue(root, q); err != nil {
				res.Errors = append(res.Errors, item.ID+": write: "+err.Error())
				return res, err
			}
			continue
		}
		content, err := a.fs.ReadFile(item.Transcript)
		if err != nil {
			item.Status = captureStateFailed
			item.LastError = transcriptMissingMessage(item.Transcript)
			item.Attempts++
			item.ProcessedAt = a.now().Format("2006-01-02 15:04:05")
			if err := a.writeCaptureQueue(root, q); err != nil {
				res.Errors = append(res.Errors, item.ID+": write: "+err.Error())
				return res, err
			}
			q.Items[i] = item
			res.Failed++
			res.Items = append(res.Items, item)
			continue
		}
		if transcriptSHA256(content) != item.TranscriptSHA256 {
			item.TranscriptSHA256 = transcriptSHA256(content)
			item.LastError = "transcript changed before drain"
			if item.Attempts >= 2 {
				// The file kept changing while we worked. Fail it so a hook cannot
				// loop forever on a transcript that is still being written.
				item.Status = captureStateFailed
				item.ProcessedAt = a.now().Format("2006-01-02 15:04:05")
				res.Failed++
				res.Items = append(res.Items, item)
				continue
			}
			// Re-queue once: the entry keeps the new hash and stays pending, so
			// the next pass summarizes the newest content instead of an old
			// snapshot.
			item.Status = captureStatePending
			item.Attempts++
			res.Changed++
			res.Items = append(res.Items, item)
			// Persist before moving on so the new hash is not lost if this run
			// ends.
			if err := a.writeCaptureQueue(root, q); err != nil {
				res.Errors = append(res.Errors, item.ID+": write: "+err.Error())
				return res, err
			}
			q.Items[i] = item
			continue
		}
		// Run the real pipeline. A provider failure is not retried inside the
		// same drain: the item stays pending and the next drain retries it, but
		// the attempt and the error are persisted so a failing transcript is
		// visible and cannot loop silently.
		if _, sumErr := a.aiSummarize(root, aiSummarizeOpts{
			TranscriptPath: item.Transcript,
			ClientLabel:    item.Client,
		}); sumErr != nil {
			item.Attempts++
			item.LastError = aiTrim(sumErr.Error())
			// A persistent provider failure is marked failed once it has been
			// attempted, so a hook cannot retry the same broken transcript
			// forever without a person looking at it.
			item.Status = captureStateFailed
			item.ProcessedAt = a.now().Format("2006-01-02 15:04:05")
			q.Items[i] = item
			if err := a.writeCaptureQueue(root, q); err != nil {
				res.Errors = append(res.Errors, item.ID+": write: "+err.Error())
				return res, err
			}
			res.Errors = append(res.Errors, item.ID+": "+item.LastError)
			res.Items = append(res.Items, item)
			res.Failed++
			continue
		}
		item.Status = captureStateDone
		item.ProcessedAt = a.now().Format("2006-01-02 15:04:05")
		item.LastError = ""
		q.Items[i] = item
		if err := a.writeCaptureQueue(root, q); err != nil {
			res.Errors = append(res.Errors, item.ID+": write: "+err.Error())
			return res, err
		}
		res.Drained++
		res.Items = append(res.Items, item)
	}
	if dryRun {
		res.Warnings = append(res.Warnings, "dry run: queue not written")
	}
	return res, nil
}

// hookPayload is the JSON a harness sends to a capture hook. Claude Code and
// Gemini CLI send it on standard input. Codex notify passes it as the last
// argument. Cursor and other harnesses are accepted when they carry a
// transcript path.
type hookPayload struct {
	SessionID            string
	TranscriptPath       string
	LastAssistantMessage string
	InputMessages        []string
}

// parseHookPayload accepts snake_case and camelCase keys because harnesses
// differ. Unknown fields are ignored.
func parseHookPayload(raw string) (hookPayload, bool) {
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return hookPayload{}, false
	}
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	p := hookPayload{
		SessionID:            str("session_id", "sessionId", "conversation_id", "conversationId", "thread-id", "thread_id", "threadId"),
		TranscriptPath:       str("transcript_path", "transcriptPath"),
		LastAssistantMessage: str("last-assistant-message", "last_assistant_message", "lastAssistantMessage"),
	}
	for _, key := range []string{"input-messages", "input_messages", "inputMessages"} {
		if list, ok := m[key].([]any); ok {
			for _, it := range list {
				if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
					p.InputMessages = append(p.InputMessages, strings.TrimSpace(s))
				}
			}
		}
	}
	if len(p.InputMessages) == 0 {
		if s := str("prompt", "text"); s != "" {
			p.InputMessages = []string{s}
		}
	}
	return p, true
}

// readHookInput reads the hook payload on standard input. A terminal or nil
// reader returns empty, so a human running the command is never blocked.
func (a *app) readHookInput() string {
	if a.stdin == nil {
		return ""
	}
	if f, ok := a.stdin.(*os.File); ok {
		if info, err := f.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			return ""
		}
	}
	data, err := io.ReadAll(io.LimitReader(a.stdin, 1<<20))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// findCodexTranscript locates the Codex rollout file for a thread id under
// the user's Codex sessions folder. Codex notify carries no transcript path.
func (a *app) findCodexTranscript(threadID string) string {
	threadID = strings.TrimSpace(threadID)
	if threadID == "" {
		return ""
	}
	home, err := a.homeDir()
	if err != nil || home == "" {
		return ""
	}
	base := filepath.Join(home, ".codex", "sessions")
	found := ""
	_ = a.fs.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if found == "" && strings.HasSuffix(d.Name(), ".jsonl") && strings.Contains(d.Name(), threadID) {
			found = path
		}
		return nil
	})
	return found
}

// writeSyntheticTranscript saves the turn text from a notify payload as a
// small transcript, so a harness with no transcript file still captures.
func (a *app) writeSyntheticTranscript(root, client, sessionID string, p hookPayload) string {
	lines := []string{}
	for _, m := range p.InputMessages {
		lines = append(lines, "User: "+m)
	}
	if p.LastAssistantMessage != "" {
		lines = append(lines, "Assistant: "+p.LastAssistantMessage)
	}
	if len(lines) == 0 {
		return ""
	}
	id := sessionID
	if id == "" {
		id = "notify"
	}
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, id)
	if len(safe) > 60 {
		safe = safe[:60]
	}
	path := filepath.Join(root, "graphify-out", "ai", "inbox", normalizeClient(client)+"-"+safe+".txt")
	if err := a.writeFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return ""
	}
	return path
}

// cmdAICapture implements the hook entry point. Default is queue only.
// --drain drains pending items after queueing. --json prints the result.
func (a *app) cmdICMCapture(root string, args []string) int {

	var client, transcript, sessionID, source, positional string
	drain := false
	limit := 0
	asJSON := false
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(strings.TrimSpace(args[i]), "{") && positional == "" {
			// Codex notify appends its JSON payload as the last argument.
			positional = args[i]
			continue
		}
		switch {
		case strings.HasPrefix(args[i], "--client"):
			v, ni, ok, err := flagValue(args, i, "client")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --client needs a value")
				return 2
			}
			client, i = v, ni
		case strings.HasPrefix(args[i], "--transcript"):
			v, ni, ok, err := flagValue(args, i, "transcript")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --transcript needs a value")
				return 2
			}
			transcript, i = v, ni
		case strings.HasPrefix(args[i], "--session-id"):
			v, ni, ok, err := flagValue(args, i, "session-id")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --session-id needs a value")
				return 2
			}
			sessionID, i = v, ni
		case args[i] == "--drain":
			drain = true
		case strings.HasPrefix(args[i], "--limit"):
			v, ni, _, err := flagValue(args, i, "limit")
			if err != nil {
				fmt.Fprintln(a.stderr, "error: --limit needs a value")
				return 2
			}
			n := 0
			if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 0 {
				fmt.Fprintln(a.stderr, "error: --limit must be 0 or more")
				return 2
			}
			limit, i = n, ni
		case strings.HasPrefix(args[i], "--source"):
			v, ni, ok, err := flagValue(args, i, "source")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --source needs a value")
				return 2
			}
			source, i = v, ni
		case args[i] == "--json":
			asJSON = true
		case args[i] == "--help" || args[i] == "-h":
			fmt.Fprintln(a.stdout, "usage: icm capture --client C [--transcript FILE] [--session-id ID] [--source S] [--drain [--limit N]] [--json]")
			fmt.Fprintln(a.stdout, "Without --transcript, icm reads a hook JSON payload from stdin, or a trailing JSON argument (Codex notify).")
			return 0
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[i])
			return 2
		}
	}
	if client == "" {
		client = "unknown"
	}

	// Hook payloads replace missing flags. Explicit flags still win.
	payloadRaw := strings.TrimSpace(positional)
	if payloadRaw == "" {
		payloadRaw = a.readHookInput()
	}
	sawPayload := false
	if payloadRaw != "" {
		if p, ok := parseHookPayload(payloadRaw); ok {
			sawPayload = true
			if transcript == "" {
				transcript = p.TranscriptPath
			}
			if sessionID == "" {
				sessionID = p.SessionID
			}
			if transcript == "" && normalizeClient(client) == "codex" {
				transcript = a.findCodexTranscript(p.SessionID)
			}
			if transcript == "" {
				transcript = a.writeSyntheticTranscript(root, client, sessionID, p)
			}
		}
	}

	if transcript == "" {
		if sawPayload {
			// A hook must never block the agent. Nothing to capture is a skip.
			if asJSON {
				fmt.Fprintln(a.stdout, memJSON(map[string]any{"queued": false, "skipped": true, "reason": "no transcript path in hook payload"}))
			} else {
				fmt.Fprintln(a.stdout, "Skipped: no transcript path in hook payload")
			}
			return 0
		}
		fmt.Fprintln(a.stderr, "error: --transcript is required")
		return 2
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = "hook"
	}
	item, created, err := a.queueCapture(root, client, sessionID, transcript, source)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if !drain {
		if asJSON {
			fmt.Fprintln(a.stdout, memJSON(map[string]any{"queued": created, "already": !created, "item": item}))
		} else if created {
			fmt.Fprintf(a.stdout, "Queued %s for %s\n", item.ID, item.Client)
		} else {
			fmt.Fprintf(a.stdout, "Already queued %s for %s\n", item.ID, item.Client)
		}
		return 0
	}
	res, err := a.drainCaptureQueue(root, limit, false)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if asJSON {
		fmt.Fprintln(a.stdout, res.JSON())
		return 0
	}
	fmt.Fprintf(a.stdout, "Queued %s. Drained %d, skipped %d, failed %d, changed %d.\n", item.ID, res.Drained, res.Skipped, res.Failed, res.Changed)
	for _, e := range res.Errors {
		fmt.Fprintln(a.stderr, "error:", e)
	}
	return 0
}

// cmdCaptureList prints queue state for status and the UI.
func (a *app) cmdCaptureList(root string, args []string) int {
	asJSON := false
	for _, arg := range args {
		if arg == "--json" {
			asJSON = true
		} else if arg == "list" {
			continue
		} else if arg != "" {
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			return 2
		}
	}
	q, err := a.readCaptureQueue(root)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if asJSON {
		fmt.Fprintln(a.stdout, memJSON(map[string]any{"version": q.Version, "count": len(q.Items), "items": q.Items}))
		return 0
	}
	if len(q.Items) == 0 {
		fmt.Fprintln(a.stdout, "(no capture queue entries)")
		return 0
	}
	for _, it := range q.Items {
		fmt.Fprintf(a.stdout, "%-4s %-10s %-20s %s%s\n", it.Status, it.Client, shortPath(it.Transcript), it.ID, itLastErr(it))
	}
	return 0
}

func itLastErr(it captureItem) string {
	if it.LastError == "" {
		return ""
	}
	return "  last error: " + it.LastError
}

func shortPath(p string) string {
	if len(p) <= 60 {
		return p
	}
	return "..." + p[len(p)-57:]
}

// cmdAIDrain implements icm ai drain and icm auto capture.
func (a *app) cmdAIDrain(root string, args []string) int {
	for i := 0; i < len(args); i++ {
		if args[i] == "--background" || args[i] == "-b" {
			return a.cmdAIDrainBackground(root, args[i+1:])
		}
	}
	return a.drainCommand(root, args, false)
}

// cmdICMCaptureBackground is the worker entry point for
// icm capture --background. It runs one foreground drain and returns its exit
// code, so the starter can tell a busy lock from a real failure.
func (a *app) cmdICMCaptureBackground(root string) int {
	limit := 0
	args := []string{}
	for i := 0; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--limit":
			if i+1 < len(os.Args) {
				if _, err := fmt.Sscanf(os.Args[i+1], "%d", &limit); err == nil {
					args = append(args, "--limit", os.Args[i+1])
				}
				i++
			}
		case "--dry-run":
			args = append(args, "--dry-run")
		}
	}
	if len(args) == 0 {
		args = []string{"--json"}
	}
	return a.drainCommand(root, args, false)
}

// cmdAIDrainBackground starts a detached drain and exits at once. A second
// starter finds the lock already held and exits without spawning another
// worker. The worker needs its own process because a foreground drain would
// wait for the provider while a hook is still running.
func (a *app) cmdAIDrainBackground(root string, rest []string) int {
	jsonOut := false
	for _, arg := range rest {
		if arg == "--json" {
			jsonOut = true
		} else if arg != "--background" && arg != "-b" {
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", arg)
			return 2
		}
	}
	// If another drainer holds the capture lock, this starter does nothing.
	if _, err := a.fs.Stat(captureLockPath(root)); err == nil {
		if jsonOut {
			fmt.Fprintln(a.stdout, memJSON(map[string]any{"started": false, "reason": "capture lock busy"}))
			return 0
		}
		fmt.Fprintln(a.stdout, "capture worker already running; nothing started")
		return 0
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	workDir := root
	cmd := exec.Command(self, "ai", "capture", "drain", "--json")
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "ICM_CAPTURE_WORKER=1")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(a.stderr, "error: cannot start capture worker:", err)
		return 1
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	if jsonOut {
		fmt.Fprintln(a.stdout, memJSON(map[string]any{"started": true, "pid": pid}))
		return 0
	}
	fmt.Fprintf(a.stdout, "capture worker started (pid %d)\n", pid)
	return 0
}

// aiDrainJSON exposes the same drain result for the icm ai capture drain form.
func (a *app) drainCommand(root string, args []string, asJSON bool) int {
	limit := 0
	dry := false
	for i := 0; i < len(args); i++ {
		switch {
		case strings.HasPrefix(args[i], "--limit"):
			v, ni, _, err := flagValue(args, i, "limit")
			if err != nil {
				fmt.Fprintln(a.stderr, "error: --limit needs a value")
				return 2
			}
			n := 0
			if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 0 {
				fmt.Fprintln(a.stderr, "error: --limit must be 0 or more")
				return 2
			}
			limit, i = n, ni
		case args[i] == "--dry-run":
			dry = true
		case args[i] == "--json":
			asJSON = true
		case args[i] == "--help" || args[i] == "-h":
			fmt.Fprintln(a.stdout, "usage: icm ai drain [--limit N] [--dry-run] [--json]")
			return 0
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[i])
			return 2
		}
	}
	res, err := a.drainCaptureQueue(root, limit, dry)
	if err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	if asJSON {
		fmt.Fprintln(a.stdout, res.JSON())
		return 0
	}
	fmt.Fprintf(a.stdout, "capture: drained=%d skipped=%d failed=%d changed=%d\n", res.Drained, res.Skipped, res.Failed, res.Changed)
	if dry {
		fmt.Fprintln(a.stdout, "(dry run: queue not written)")
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(a.stdout, "warning:", w)
	}
	for _, e := range res.Errors {
		fmt.Fprintln(a.stderr, "error:", e)
	}
	return 0
}

// captureAdapter describes one harness without knowing transcript formats.
type captureAdapter struct {
	Client    string   `json:"client"`
	Label     string   `json:"label"`
	Events    []string `json:"events"`
	Command   string   `json:"hook_command"`
	NeedsHook bool     `json:"needs_hook"`
	Manual    bool     `json:"manual"`
	Note      string   `json:"note,omitempty"`
}

func captureAdapters() []captureAdapter {
	return []captureAdapter{
		{
			Client: "claude", Label: "Claude Code",
			Events:    []string{"SessionEnd", "Stop"},
			NeedsHook: true,
			Command:   "icm capture --client claude",
			Note:      "SessionEnd hook: reads the hook JSON on stdin (session_id, transcript_path).",
		},
		{
			Client: "codex", Label: "Codex",
			Events:    []string{"agent-turn-complete"},
			NeedsHook: true,
			Command:   "icm capture --client codex",
			Note:      "notify program: reads the JSON argument and the rollout file for the thread-id, or saves the turn text.",
		},
		{
			Client: "gemini", Label: "Gemini CLI",
			Events:    []string{"SessionEnd"},
			NeedsHook: true,
			Command:   "icm capture --client gemini",
			Note:      "SessionEnd hook: reads the hook JSON on stdin (session_id, transcript_path).",
		},
		{
			Client: "cursor", Label: "Cursor",
			Events:    []string{"sessionEnd", "stop"},
			NeedsHook: true,
			Command:   "icm capture --client cursor",
			Note:      "sessionEnd hook: reads the hook JSON on stdin when it carries transcript_path; otherwise skip.",
		},
		{
			Client: "vscode", Label: "VS Code extension",
			Events:    []string{"extension_session_end"},
			NeedsHook: false,
			Command:   "icm capture --client vscode --transcript FILE",
			Note:      "The extension calls this directly or uses session_save with no provider call.",
		},
		{
			Client: "agents", Label: "AGENTS.md / agents",
			Events:    []string{"manual"},
			NeedsHook: false,
			Command:   "icm capture --client agents --transcript FILE",
			Manual:    true,
			Note:      "Repo convention: explicit capture or the MCP session_save tool.",
		},
		{
			Client: "generic", Label: "Generic",
			Events:    []string{"manual"},
			NeedsHook: false,
			Command:   "icm capture --client generic --transcript FILE",
			Manual:    true,
			Note:      "Works with any harness that can hand over a transcript path or a JSON payload.",
		},
	}
}

func captureAdapterByClient(client string) (captureAdapter, bool) {
	for _, ad := range captureAdapters() {
		if ad.Client == normalizeClient(client) {
			return ad, true
		}
	}
	return captureAdapter{}, false
}

func captureAdapterByClientOr(client string) captureAdapter {
	if ad, ok := captureAdapterByClient(client); ok {
		return ad
	}
	return captureAdapter{Client: normalizeClient(client), Label: client}
}

// cmdAICaptureAdapters prints the adapter table for docs and debugging.
func (r captureDrainResult) JSON() string {
	return string(mustJSONString(r))
}

func mustJSONString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (a *app) cmdAICaptureAdapters(asJSON bool) int {
	adapters := captureAdapters()
	if asJSON {
		fmt.Fprintln(a.stdout, memJSON(map[string]any{"adapters": adapters}))
		return 0
	}
	fmt.Fprintln(a.stdout, "client   harness               events                    hook")
	for _, ad := range adapters {
		fmt.Fprintf(a.stdout, "%-9s %-22s %-24s %v\n", ad.Client, ad.Label, strings.Join(ad.Events, "|"), ad.NeedsHook)
	}
	fmt.Fprintln(a.stdout)
	fmt.Fprintln(a.stdout, "Hook command for each client is printed by: icm ai hook install --dry-run")
	return 0
}

// captureHookCommand is the command a harness hook runs. The hook sends its
// JSON payload on standard input (Claude Code, Gemini CLI, Cursor) or as the
// last argument (Codex notify), so no environment variables are needed.
func captureHookCommand(client string) string {
	return "icm capture --client " + normalizeClient(client)
}

// captureHookBlock builds the settings block for JSON-based harnesses.
// Claude Code and Gemini CLI use the nested SessionEnd shape. Cursor uses
// .cursor/hooks.json with a flat camelCase event list. Codex uses TOML and
// is handled by installCodexNotify.
func captureHookBlock(client string) map[string]any {
	cmd := captureHookCommand(client)
	if normalizeClient(client) == "cursor" {
		return map[string]any{
			"version": 1,
			"hooks": map[string]any{
				"sessionEnd": []any{map[string]any{"command": cmd, "timeout": 30}},
			},
		}
	}
	return map[string]any{
		"hooks": map[string]any{
			"SessionEnd": []any{map[string]any{
				"hooks": []any{map[string]any{
					"type":    "command",
					"command": cmd,
				}},
			}},
		},
	}
}

// managedCaptureMarker marks a settings file that icm owns a hook in. Cursor
// uses a strict schema, so its file is detected by the command text only.
const managedCaptureMarker = "icmAgentMemoryCapture"

const (
	codexBlockBegin = "# >>> icm-agent-memory managed block >>>"
	codexBlockEnd   = "# <<< icm-agent-memory managed block <<<"
)

// codexNotifyBlock is the TOML block for Codex. notify is an argv array and
// Codex appends one JSON argument at run time.
func codexNotifyBlock() string {
	return codexBlockBegin + "\n" +
		`notify = ["icm", "capture", "--client", "codex"]` + "\n" +
		codexBlockEnd + "\n"
}

func captureHookJSON(client string) []byte {
	if normalizeClient(client) == "codex" {
		return []byte(codexNotifyBlock())
	}
	data, _ := json.MarshalIndent(captureHookBlock(client), "", "  ")
	return append(data, '\n')
}

// manualHookMessage explains why a harness has no capture hook and what to
// use instead.
func manualHookMessage(client string) string {
	return fmt.Sprintf("client %s has no capture hook; use MCP session_save or: icm capture --client %s --transcript FILE", client, normalizeClient(client))
}

// cmdAIHook implements install/status/uninstall/dry-run for hook blocks.
func (a *app) cmdAIHook(root string, args []string) int {
	sub := ""
	rest := []string{}
	if len(args) > 0 {
		sub = args[0]
		rest = args[1:]
	}
	switch sub {
	case "install":
		return a.cmdAIHookInstall(root, rest)
	case "uninstall":
		return a.cmdAIHookUninstall(root, rest)
	case "status":
		return a.cmdAIHookStatus(root, rest)
	case "print", "show":
		return a.cmdAIHookPrint(root, rest)
	case "", "help", "-h", "--help":
		fmt.Fprint(a.stdout, aiHookUsage())
		return 0
	default:
		fmt.Fprintf(a.stderr, "error: unknown hook command: %s\n", sub)
		fmt.Fprint(a.stdout, aiHookUsage())
		return 2
	}
}

func aiHookUsage() string {
	return `Usage: icm ai hook <install|uninstall|status|print> [options]

Commands:
  install --client C [--settings PATH] [--dry-run] [--force]
                      Add the managed capture hook for the client.
                      Claude Code, Gemini CLI: JSON settings hook (SessionEnd).
                      Cursor: .cursor/hooks.json (sessionEnd).
                      Codex: notify line in .codex/config.toml.
                      Existing settings and other hooks are kept.
  uninstall --client C [--settings PATH] [--dry-run]
                      Remove only the managed capture hook.
  status [--settings PATH] [--json]
                      Show whether each client has a managed capture hook.
  print --client C     Print the hook block without writing.

Options:
  --client C      claude, codex, gemini, cursor (vscode, agents, generic have no hook)
  --settings P    settings file (default: .claude/settings.json, .gemini/settings.json,
                  .cursor/hooks.json, or .codex/config.toml)
  --dry-run       print the change and write nothing
  --force         kept for compatibility; invalid settings files are still refused
`
}

func defaultSettingsPath(client string) string {
	switch normalizeClient(client) {
	case "claude":
		return filepath.Join(".claude", "settings.json")
	case "codex":
		return filepath.Join(".codex", "config.toml")
	case "gemini":
		return filepath.Join(".gemini", "settings.json")
	case "cursor":
		return filepath.Join(".cursor", "hooks.json")
	default:
		return ""
	}
}

func (a *app) cmdAIHookInstall(root string, args []string) int {
	client, settingsPath, dryRun, force := "", "", false, false
	for i := 0; i < len(args); i++ {
		switch {
		case strings.HasPrefix(args[i], "--client"):
			v, ni, ok, err := flagValue(args, i, "client")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --client needs a value")
				return 2
			}
			client, i = v, ni
		case strings.HasPrefix(args[i], "--settings"):
			v, ni, ok, err := flagValue(args, i, "settings")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --settings needs a value")
				return 2
			}
			settingsPath, i = v, ni
		case args[i] == "--dry-run":
			dryRun = true
		case args[i] == "--force":
			force = true
		case args[i] == "--help" || args[i] == "-h":
			fmt.Fprint(a.stdout, aiHookUsage())
			return 0
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[i])
			return 2
		}
	}
	if client == "" {
		fmt.Fprintln(a.stderr, "error: --client is required")
		return 2
	}
	client = normalizeClient(client)
	if ad, ok := captureAdapterByClient(client); !ok {
		// The adapter table is a convenience, not a permission list. The core
		// still accepts a labelled client so a new harness can queue first.
		if !validCaptureClient(client) {
			fmt.Fprintf(a.stderr, "error: unknown client %q (use a harness name or generic)\n", client)
			return 2
		}
	} else if !ad.NeedsHook {
		fmt.Fprintf(a.stderr, "%s\n", manualHookMessage(client))
		return 2
	}
	if settingsPath == "" {
		settingsPath = defaultSettingsPath(client)
	}
	settingsPath = resolveRootPath(root, settingsPath)
	if client == "codex" {
		return a.installCodexNotify(settingsPath, dryRun)
	}
	block := captureHookJSON(client)
	needle := captureHookCommand(client)

	existing, err := a.fs.ReadFile(settingsPath)
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	text := string(existing)
	if dryRun {
		fmt.Fprintf(a.stdout, "would update %s\n%s\n", settingsPath, block)
		return 0
	}
	doc := map[string]any{}
	if strings.TrimSpace(text) != "" {
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			fmt.Fprintf(a.stderr, "error: %s is not valid JSON; %s\n", settingsPath, forceHint(force))
			return 1
		}
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		doc["hooks"] = hooks
	}
	if client == "cursor" {
		if _, ok := doc["version"]; !ok {
			doc["version"] = 1
		}
		list, _ := hooks["sessionEnd"].([]any)
		kept, _ := keepOtherHookEntries(list, needle)
		kept = append(kept, map[string]any{"command": needle, "timeout": 30})
		hooks["sessionEnd"] = kept
	} else {
		// Keep every other SessionEnd hook. One managed entry per client.
		list, _ := hooks["SessionEnd"].([]any)
		kept, _ := keepOtherHookEntries(list, needle)
		kept = append(kept, map[string]any{
			"hooks": []any{map[string]any{"type": "command", "command": needle}},
		})
		hooks["SessionEnd"] = kept
		doc[managedCaptureMarker] = true
	}
	merged, mErr := json.MarshalIndent(doc, "", "  ")
	if mErr != nil {
		fmt.Fprintln(a.stderr, "error:", mErr)
		return 1
	}
	if err := a.writeFileAtomic(settingsPath, append(merged, '\n'), 0o644); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "installed capture hook for %s in %s\n", client, settingsPath)
	return 0
}

// keepOtherHookEntries returns the hook entries that are not ours, and
// whether one of ours was already in the list.
func keepOtherHookEntries(list []any, needle string) ([]any, bool) {
	kept := make([]any, 0, len(list))
	present := false
	for _, e := range list {
		if hookEntryHasCommand(e, needle) {
			present = true
			continue
		}
		kept = append(kept, e)
	}
	return kept, present
}

// installCodexNotify adds a managed notify block to config.toml. It keeps all
// other lines and refuses to replace a notify setting that icm does not own.
func (a *app) installCodexNotify(settingsPath string, dryRun bool) int {
	existing, err := a.fs.ReadFile(settingsPath)
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	text := string(existing)
	block := codexNotifyBlock()
	if strings.Contains(text, codexBlockBegin) {
		start := strings.Index(text, codexBlockBegin)
		if endRel := strings.Index(text[start:], codexBlockEnd); endRel >= 0 {
			end := start + endRel + len(codexBlockEnd)
			if end < len(text) && text[end] == '\n' {
				end++
			}
			text = text[:start] + block + text[end:]
		} else {
			text = strings.TrimRight(text, "\n") + "\n" + block
		}
	} else {
		if hasNotifyKey(text) {
			fmt.Fprintf(a.stderr, "error: %s already has a notify setting; not changed\n", settingsPath)
			return 1
		}
		if strings.TrimSpace(text) == "" {
			text = block
		} else {
			text = strings.TrimRight(text, "\n") + "\n\n" + block
		}
	}
	if dryRun {
		fmt.Fprintf(a.stdout, "would update %s\n%s\n", settingsPath, block)
		return 0
	}
	if err := a.writeFileAtomic(settingsPath, []byte(text), 0o644); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "installed capture notify for codex in %s\n", settingsPath)
	return 0
}

func hasNotifyKey(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "notify") && strings.Contains(t, "=") {
			return true
		}
	}
	return false
}

// resolveRootPath makes a relative settings path absolute under root. An
// absolute path is kept as is. The hook commands are given paths relative to
// the current directory, but the in-memory and OS filesystems do not share a
// working directory, so paths must be anchored to the resolved root.
func resolveRootPath(root, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, filepath.FromSlash(path))
}

// forceHint explains that --force cannot repair invalid JSON.
func forceHint(force bool) string {
	if force {
		return "--force does not fix invalid JSON"
	}
	return "use a valid JSON settings file"
}

// docWithKeyRemoved re-marshals the settings file without the capture key.
func docWithKeyRemoved(text, key string) map[string]any {
	if strings.TrimSpace(text) == "" {
		return map[string]any{}
	}
	doc := map[string]any{}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return nil
	}
	delete(doc, key)
	if hooks, ok := doc["hooks"].(map[string]any); ok {
		if len(hooks) == 0 {
			delete(doc, "hooks")
		}
	}
	return doc
}

// removeManagedHookEntries removes hook entries that call the capture command
// for one client, so uninstall does not leave a dead hook behind.
func removeManagedHookEntries(doc map[string]any, client string) {
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok {
		return
	}
	needle := "icm capture --client " + normalizeClient(client)
	for event, raw := range hooks {
		list, ok := raw.([]any)
		if !ok {
			continue
		}
		kept := make([]any, 0, len(list))
		for _, entry := range list {
			if hookEntryHasCommand(entry, needle) {
				continue
			}
			kept = append(kept, entry)
		}
		if len(kept) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = kept
		}
	}
	if len(hooks) == 0 {
		delete(doc, "hooks")
	}
}

// hookEntryHasCommand reports whether a hook entry, or a hook nested in its
// hooks list, runs a command that contains needle.
func hookEntryHasCommand(entry any, needle string) bool {
	m, ok := entry.(map[string]any)
	if !ok {
		return false
	}
	if cmd, ok := m["command"].(string); ok && strings.Contains(cmd, needle) {
		return true
	}
	inner, ok := m["hooks"].([]any)
	if !ok {
		return false
	}
	for _, raw := range inner {
		hm, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if cmd, ok := hm["command"].(string); ok && strings.Contains(cmd, needle) {
			return true
		}
	}
	return false
}

func (a *app) cmdAIHookUninstall(root string, args []string) int {
	client, settingsPath, dryRun := "", "", false
	for i := 0; i < len(args); i++ {
		switch {
		case strings.HasPrefix(args[i], "--client"):
			v, ni, ok, err := flagValue(args, i, "client")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --client needs a value")
				return 2
			}
			client, i = v, ni
		case strings.HasPrefix(args[i], "--settings"):
			v, ni, ok, err := flagValue(args, i, "settings")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --settings needs a value")
				return 2
			}
			settingsPath, i = v, ni
		case args[i] == "--dry-run":
			dryRun = true
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[i])
			return 2
		}
	}
	if client == "" {
		fmt.Fprintln(a.stderr, "error: --client is required")
		return 2
	}
	client = normalizeClient(client)
	if ad, ok := captureAdapterByClient(client); ok && !ad.NeedsHook {
		fmt.Fprintln(a.stdout, "not installed: client has no capture hook")
		return 0
	}
	if settingsPath == "" {
		settingsPath = defaultSettingsPath(client)
	}
	if settingsPath == "" {
		fmt.Fprintln(a.stdout, "not installed: client has no capture hook")
		return 0
	}
	settingsPath = resolveRootPath(root, settingsPath)
	if client == "codex" {
		return a.uninstallCodexNotify(settingsPath, dryRun)
	}
	data, err := a.fs.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(a.stdout, "not installed: %s\n", settingsPath)
			return 0
		}
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	text := string(data)
	needle := captureHookCommand(client)
	if !strings.Contains(text, managedCaptureMarker) && !strings.Contains(text, needle) {
		fmt.Fprintf(a.stdout, "not installed: %s\n", settingsPath)
		return 0
	}
	// Remove the marker key and only the hook entries that call our command.
	// Everything else in the file stays as it was.
	updated := ""
	if strings.TrimSpace(text) != "" {
		if doc := docWithKeyRemoved(text, managedCaptureMarker); doc != nil {
			if hooks, ok := doc["hooks"].(map[string]any); ok {
				for event, raw := range hooks {
					list, ok := raw.([]any)
					if !ok {
						continue
					}
					kept, _ := keepOtherHookEntries(list, needle)
					if len(kept) == 0 {
						delete(hooks, event)
					} else {
						hooks[event] = kept
					}
				}
				if len(hooks) == 0 {
					delete(doc, "hooks")
				}
			}
			if data, mErr := json.MarshalIndent(doc, "", "  "); mErr == nil {
				updated = string(data) + "\n"
			}
		}
	}
	if updated == "" {
		updated = strings.TrimRight(text, "\n") + "\n"
	}
	if dryRun {
		fmt.Fprintf(a.stdout, "would update %s (remove managed block)\n", settingsPath)
		return 0
	}
	if err := a.writeFileAtomic(settingsPath, []byte(updated), 0o644); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "uninstalled capture hook for %s from %s\n", client, settingsPath)
	return 0
}

// uninstallCodexNotify removes only the managed notify block from config.toml.
func (a *app) uninstallCodexNotify(settingsPath string, dryRun bool) int {
	data, err := a.fs.ReadFile(settingsPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(a.stdout, "not installed: %s\n", settingsPath)
			return 0
		}
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	text := string(data)
	if !strings.Contains(text, codexBlockBegin) {
		fmt.Fprintf(a.stdout, "not installed: %s\n", settingsPath)
		return 0
	}
	start := strings.Index(text, codexBlockBegin)
	if endRel := strings.Index(text[start:], codexBlockEnd); endRel >= 0 {
		end := start + endRel + len(codexBlockEnd)
		if end < len(text) && text[end] == '\n' {
			end++
		}
		text = strings.TrimRight(text[:start]+text[end:], "\n")
	} else {
		text = strings.TrimRight(text[:start], "\n")
	}
	if text != "" {
		text += "\n"
	}
	if dryRun {
		fmt.Fprintf(a.stdout, "would update %s (remove managed block)\n", settingsPath)
		return 0
	}
	if err := a.writeFileAtomic(settingsPath, []byte(text), 0o644); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	fmt.Fprintf(a.stdout, "uninstalled capture notify for codex from %s\n", settingsPath)
	return 0
}

func (a *app) cmdAIHookStatus(root string, args []string) int {
	asJSON := false
	settingsPath := ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			asJSON = true
		case strings.HasPrefix(args[i], "--settings"):
			v, ni, _, err := flagValue(args, i, "settings")
			if err != nil {
				fmt.Fprintln(a.stderr, "error: --settings needs a value")
				return 2
			}
			settingsPath = v
			i = ni
		default:
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[i])
			return 2
		}
	}
	clients := []string{"claude", "codex", "gemini", "cursor", "vscode", "agents", "generic"}
	out := make([]map[string]any, 0, len(clients))
	for _, client := range clients {
		path := settingsPath
		if path == "" {
			path = defaultSettingsPath(client)
		}
		installed := false
		if path != "" {
			path = resolveRootPath(root, path)
			if data, err := a.fs.ReadFile(path); err == nil {
				text := string(data)
				if client == "codex" {
					installed = strings.Contains(text, codexBlockBegin)
				} else {
					installed = strings.Contains(text, captureHookCommand(client))
				}
			}
		}
		out = append(out, map[string]any{
			"client":    client,
			"settings":  path,
			"installed": installed,
			"label":     captureAdapterByClientOr(client).Label,
		})
	}
	if asJSON {
		fmt.Fprintln(a.stdout, memJSON(map[string]any{"hooks": out}))
		return 0
	}
	for _, row := range out {
		state := "absent"
		if row["installed"].(bool) {
			state = "installed"
		}
		fmt.Fprintf(a.stdout, "%-9s %-22s %s\n", row["client"], row["settings"], state)
	}
	return 0
}

func (a *app) cmdAIHookPrint(root string, args []string) int {
	client := ""
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "--client") {
			v, ni, ok, err := flagValue(args, i, "client")
			if err != nil || !ok {
				fmt.Fprintln(a.stderr, "error: --client needs a value")
				return 2
			}
			client, i = v, ni
		} else if args[i] == "--help" || args[i] == "-h" {
			fmt.Fprint(a.stdout, aiHookUsage())
			return 0
		} else {
			fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[i])
			return 2
		}
	}
	if client == "" {
		fmt.Fprintln(a.stderr, "error: --client is required")
		return 2
	}
	client = normalizeClient(client)
	if _, ok := captureAdapterByClient(client); !ok {
		if !validCaptureClient(client) {
			fmt.Fprintf(a.stderr, "error: unknown client %q (use a harness name or generic)\n", client)
			return 2
		}
	} else if ad, _ := captureAdapterByClient(client); !ad.NeedsHook {
		fmt.Fprintln(a.stderr, manualHookMessage(client))
		return 2
	}
	fmt.Fprint(a.stdout, string(captureHookJSON(client)))
	return 0
}

// captureStatusMap is used by icm ai status and by the UI. It reports counts
// only and never transcript contents or paths.
func (a *app) captureStatusMap(root string) map[string]any {
	q, err := a.readCaptureQueue(root)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	counts := map[string]int{}
	for _, it := range q.Items {
		counts[it.Status]++
	}
	return map[string]any{
		"count":   len(q.Items),
		"pending": counts[captureStatePending],
		"done":    counts[captureStateDone],
		"failed":  counts[captureStateFailed],
		"changed": counts[captureStateChanged],
		"skipped": counts[captureStateSkipped],
	}
}

// transcriptMissingMessage names a transcript that vanished after it was queued.
// The user sees this text when they list the queue.
func transcriptMissingMessage(path string) string {
	return "transcript missing: " + path
}
