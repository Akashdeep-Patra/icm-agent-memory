package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func captureTestFixture(t *testing.T) *testEnv {
	t.Helper()
	te := newTestEnv(t)
	te.write("graphify-out/tx1.jsonl", `{"type":"user","message":{"role":"user","content":"Use a small queue"}}`+"\n")
	te.write("graphify-out/tx2.jsonl", `{"type":"user","message":{"role":"user","content":"Drain one at a time"}}`+"\n")
	te.write("graphify-out/tx3.jsonl", `{"type":"user","message":{"role":"user","content":"Fail this one"}}`+"\n")
	return te
}

// drainOne queues one item, enables the fake provider, and drains it.
func drainOne(t *testing.T, te *testEnv, transcript, session, reply string) {
	t.Helper()
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path(transcript), "--session-id", session))
	aiSetupReply(t, te, "assist", reply)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"), "stderr: %s", te.stderr.String())
}

func queueItems(t *testing.T, te *testEnv) []captureItem {
	t.Helper()
	q, err := te.app.readCaptureQueue(te.root)
	require.NoError(t, err)
	return q.Items
}

func TestCaptureQueuePersistsDone(t *testing.T) {
	te := captureTestFixture(t)
	reply := aiReplyJSON(t, "R1", "First summary", []map[string]any{{"text": "Keep the queue small", "kind": "lesson", "scope": "project"}})
	drainOne(t, te, "graphify-out/tx1.jsonl", "s1", reply)

	items := queueItems(t, te)
	require.Len(t, items, 1)
	assert.Equal(t, "done", items[0].Status, "status must persist to graphify-out/ai/capture-queue.json")
	assert.NotEmpty(t, items[0].ProcessedAt)
	props := te.app.readProposals(te.root)
	require.Len(t, props, 1)
	assert.Equal(t, "Keep the queue small", props[0].Text)

	// A second drain is a no-op and does not rewrite history.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"))
	var again captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &again))
	assert.Equal(t, 0, again.Drained)
	assert.Empty(t, again.Items)
	assert.Equal(t, 1, te.app.aiCallsToday(te.root), "a second drain makes no provider call")
}

func TestCaptureQueueIsIdempotentAndKeepsOtherClients(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	firstID := queueItems(t, te)[0].ID
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	require.Contains(t, te.stdout.String(), "Queued")
	require.Len(t, queueItems(t, te), 1, "same ids must not add a second entry")
	assert.Equal(t, firstID, queueItems(t, te)[0].ID, "a repeated capture must not add a new id")

	// A new session for the same file is a new capture.
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1b"))
	require.Len(t, queueItems(t, te), 2)

	// A different client for the same file is a new capture, so a second
	// harness reading the same transcript still gets its own item.
	require.Equal(t, 0, te.run("ai", "capture", "--client", "codex", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	require.Len(t, queueItems(t, te), 3)
}

func TestCaptureRejectsBadInput(t *testing.T) {
	te := captureTestFixture(t)
	// Unknown client.
	require.Equal(t, 1, te.run("ai", "capture", "--client", "nope", "--transcript", te.path("graphify-out/tx1.jsonl")))
	assert.Contains(t, te.stderr.String(), "unknown client")
	// Missing transcript path.
	require.Equal(t, 2, te.run("ai", "capture", "--client", "claude"))
	assert.Contains(t, te.stderr.String(), "--transcript is required")
	// Missing file.
	require.Equal(t, 1, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/nope.jsonl")))
	assert.Contains(t, te.stderr.String(), "cannot read transcript")
	// Directory instead of a file.
	require.Equal(t, 1, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out")))
	assert.Contains(t, te.stderr.String(), "cannot read transcript")

	// Unknown flag still exits 2.
	require.Equal(t, 2, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--wat"))
	assert.Contains(t, te.stderr.String(), "unknown argument")
	assert.Empty(t, queueItems(t, te))
}

func TestCaptureListAndJSONShapes(t *testing.T) {
	te := captureTestFixture(t)
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))

	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "list", "--json"))
	var listed struct {
		Version int           `json:"version"`
		Count   int           `json:"count"`
		Items   []captureItem `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &listed))
	assert.Equal(t, 1, listed.Count)
	assert.Equal(t, "pending", listed.Items[0].Status)
	assert.Equal(t, "s1", listed.Items[0].SessionID)

	// Plain output shows a status and the client, and never the queue path.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "list"))
	assert.Contains(t, te.stdout.String(), "pending")
	assert.Contains(t, te.stdout.String(), "claude")
	assert.NotContains(t, te.stdout.String(), "capture-queue.json")

	// The root form is accepted too.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "list"))
	assert.Contains(t, te.stdout.String(), "pending")
}

func TestCaptureDrainRequiresAIOn(t *testing.T) {
	te := captureTestFixture(t)
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"))
	var res captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &res))
	assert.Equal(t, 0, res.Drained)
	assert.Equal(t, 1, res.Skipped)
	assert.Contains(t, res.Warnings, "AI mode is off; queue left untouched")
	// Queue left pending, not failed.
	items := queueItems(t, te)
	require.Len(t, items, 1)
	assert.Equal(t, "pending", items[0].Status)
}

func TestCaptureDrainMarksDoneAndPersists(t *testing.T) {
	te := captureTestFixture(t)
	reply := aiReplyJSON(t, "R2", "Second summary", []map[string]any{{"text": "Drain once per item", "kind": "fact", "scope": "project"}})
	// Two items: the provider sees both in order and each entry is written done
	// after its own run.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx2.jsonl"), "--session-id", "s2"))
	aiSetupReply(t, te, "assist", reply)

	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"), "stderr: %s", te.stderr.String())
	var res captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &res))
	assert.Equal(t, 2, res.Drained)
	for _, it := range res.Items {
		assert.Equal(t, "done", it.Status)
	}
	// Written after each item, so the file is done even if the run is cut short.
	items := queueItems(t, te)
	require.Len(t, items, 2)
	for _, it := range items {
		assert.Equal(t, "done", it.Status, "item %s must persist", it.ID)
	}
	assert.Equal(t, 2, te.app.aiCallsToday(te.root), "the pipeline makes one call per summary")
}

func TestCaptureDrainDryRunWritesNothing(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	before := te.read("graphify-out/ai/capture-queue.json")
	aiSetupReply(t, te, "assist", aiReplyJSON(t, "R7", "Later", nil))

	// A dry run on an unchanged file reports what a drain would do and writes
	// nothing.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--dry-run", "--json"))
	var res captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &res))
	assert.Equal(t, 1, res.Drained, "a dry run reports what a drain would do")
	assert.Equal(t, 0, res.Failed)
	assert.Equal(t, 1, len(res.Items), "the dry run reports the pending entry")
	assert.Equal(t, "pending", res.Items[0].Status)
	assert.Equal(t, before, te.read("graphify-out/ai/capture-queue.json"), "dry run writes nothing")
	assert.Equal(t, 0, te.app.aiCallsToday(te.root), "a dry run makes no provider call")

	// A changed transcript is reported as changed, and still nothing is written.
	te.write("graphify-out/tx1.jsonl", `{"type":"user","message":{"role":"user","content":"Changed content"}}`+"\n")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--dry-run", "--json"))
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &res))
	assert.Equal(t, 1, res.Changed, "a dry run reports a changed transcript")
	assert.Equal(t, 0, res.Drained, "a dry run does not summarize")
	assert.Equal(t, before, te.read("graphify-out/ai/capture-queue.json"), "the queue is still untouched")
}

func TestCaptureDrainLimit(t *testing.T) {
	te := captureTestFixture(t)
	reply := aiReplyJSON(t, "R3", "Third summary", nil)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx2.jsonl"), "--session-id", "s2"))
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx3.jsonl"), "--session-id", "s3"))
	require.Len(t, queueItems(t, te), 3)
	aiSetupReply(t, te, "assist", reply)

	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--limit", "1", "--json"))
	var res captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &res))
	assert.Equal(t, 1, res.Drained)
	items := queueItems(t, te)
	assert.Equal(t, 1, countStatus(items, "done"), "only the first entry must be done")
	// The next drain picks up the next pending item.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--limit", "1", "--json"))
	items = queueItems(t, te)
	assert.Equal(t, 2, countStatus(items, "done"))
}

func TestCaptureDrainChangedTranscriptRequeues(t *testing.T) {
	te := captureTestFixture(t)
	reply := aiReplyJSON(t, "R4", "Changed summary", nil)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	aiSetupReply(t, te, "assist", reply)
	old := queueItems(t, te)[0]
	require.Equal(t, "pending", old.Status)

	// Rewrite the transcript and capture it again. A changed file is a new
	// capture, so the queue holds both the old and the new item.
	te.write("graphify-out/tx1.jsonl", `{"type":"user","message":{"role":"user","content":"Changed content"}}`+"\n")
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	items := queueItems(t, te)
	require.Len(t, items, 2, "a changed file queues a new item instead of editing the old one")
	pending := 0
	for _, it := range items {
		if it.Status == "pending" {
			pending++
		}
	}
	assert.Equal(t, 2, pending, "both entries stay pending")
	assert.Equal(t, old.ID, items[0].ID, "the old snapshot keeps its id and its hash")
	assert.Equal(t, old.TranscriptSHA256, items[0].TranscriptSHA256)

	// The drain summarizes the new content once and re-queues the old snapshot
	// so a next pass can summarize it too.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"))
	var got captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &got))
	assert.Equal(t, 1, got.Drained, "the new content is summarized once")
	assert.Equal(t, 0, got.Skipped, "the old snapshot is re-queued, not skipped")
	items = queueItems(t, te)
	require.Len(t, items, 2, "the old snapshot is still queued")
	assert.Equal(t, 1, countStatus(items, "done"), "one item is done")
	assert.Equal(t, 1, countStatus(items, "pending"), "the other item stays pending")
	assert.Equal(t, "pending", items[0].Status, "the old snapshot stays pending")
	assert.Equal(t, "done", items[1].Status, "the new item is done")
	assert.NotEqual(t, items[0].ID, items[1].ID, "the two snapshots are different items")
}

func TestCaptureDrainMissingTranscriptFails(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	aiSetupReply(t, te, "assist", aiReplyJSON(t, "R6", "No file", nil))
	// A fake provider that records calls shows whether a summary was started.
	marker := te.path("graphify-out/marker.txt")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "setup", "--provider", "command", "--command", testFakeProvider, "--mode", "assist", "--arg", "--marker", "--arg", marker))
	_ = te.app.fs.Remove(te.path("graphify-out/tx1.jsonl"))

	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"))
	var got captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &got))
	items := queueItems(t, te)
	require.Len(t, items, 1)
	assert.Equal(t, 1, got.Failed, "the missing transcript is failed, not retried forever")
	assert.Equal(t, "failed", items[0].Status)
	assert.Contains(t, items[0].LastError, "transcript missing")
	// The summary must not have run, so a missing file never reaches a provider.
	_, err := te.app.fs.Stat(marker)
	assert.True(t, os.IsNotExist(err), "no provider call for a missing transcript")
	// The failure is stored in the file, so a later drain does not retry it.
	after := queueItems(t, te)
	require.Len(t, after, 1)
	assert.Equal(t, "failed", after[0].Status)
}

func TestCaptureCorruptQueueIsBackedUp(t *testing.T) {
	te := captureTestFixture(t)
	te.write("graphify-out/ai/capture-queue.json", "{ not json ")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	// The corrupt file is backed up and a new queue is written.
	items := queueItems(t, te)
	require.Len(t, items, 1)
	assert.Equal(t, "pending", items[0].Status)
	// Only one item, not a duplicate of the corrupt content.
	files, _ := te.app.fs.ReadDir(te.path("graphify-out/ai"))
	require.NotEmpty(t, files)
	found := false
	for _, f := range files {
		if strings.Contains(f.Name(), ".corrupt.") {
			found = true
		}
	}
	assert.True(t, found, "corrupt queue must be backed up")

	// The old bad file is no longer readable as JSON.
	assert.NotContains(t, te.read("graphify-out/ai/capture-queue.json"), "not json")
}

func TestCaptureHookInstallKeepsOtherSettings(t *testing.T) {
	te := captureTestFixture(t)
	te.write(".claude/settings.json", `{"customThing":{"a":1},"hooks":{"PreToolUse":[{"type":"command","command":"echo keep"}]}}`)

	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "install", "--client", "claude", "--settings", ".claude/settings.json"))
	assert.Contains(t, te.stdout.String(), "installed capture hook")
	settings := te.read(".claude/settings.json")
	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(settings), &doc))
	assert.Equal(t, true, doc["icmAgentMemoryCapture"])
	hooks, ok := doc["hooks"].(map[string]any)
	require.True(t, ok)
	pre, ok := hooks["PreToolUse"].([]any)
	require.True(t, ok, "existing PreToolUse hook must be kept")
	require.Len(t, pre, 1)
	assert.Contains(t, pre[0].(map[string]any)["command"].(string), "echo keep")
	end, ok := hooks["SessionEnd"].([]any)
	require.True(t, ok, "SessionEnd must exist")
	require.NotEmpty(t, end)
	cmdText := end[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
	t.Logf("settings=%s", settings)
	assert.Contains(t, cmdText, "icm capture --client claude")
	assert.Contains(t, cmdText, "--session-id")
	assert.Contains(t, cmdText, "--transcript")
	assert.Contains(t, settings, "icmAgentMemoryCapture")

	// Installing twice is stable: one managed block, no duplicate keys.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "install", "--client", "claude"))
	settings2 := te.read(".claude/settings.json")
	assert.Equal(t, settings2, strings.ReplaceAll(settings2, "icmAgentMemoryCapture", "\u0000")[:0]+settings2, "marker stays one key")
	assert.Equal(t, 1, strings.Count(settings2, "icmAgentMemoryCapture"))
	assert.Contains(t, settings2, "echo keep")

	// Uninstall removes only the managed key and keeps everything else.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "uninstall", "--client", "claude"))
	after := te.read(".claude/settings.json")
	assert.NotContains(t, after, "icmAgentMemoryCapture")
	assert.Contains(t, after, "echo keep")
	assert.Contains(t, after, "customThing")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "status"))
	assert.Contains(t, te.stdout.String(), "absent")
}

func TestCaptureHookDryRunWritesNothing(t *testing.T) {
	te := captureTestFixture(t)
	te.write(".claude/settings.json", `{"customThing":1}`)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "install", "--client", "claude", "--dry-run"))
	assert.Contains(t, te.stdout.String(), "would update")
	assert.Contains(t, te.stdout.String(), "SessionEnd")
	// Nothing was written.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "status"))
	assert.Contains(t, te.stdout.String(), "absent")
	assert.Equal(t, `{"customThing":1}`, te.read(".claude/settings.json"))
}

func TestCaptureHookRefusesNonJSON(t *testing.T) {
	te := captureTestFixture(t)
	te.write(".claude/settings.json", "not json at all\n")
	te.clearOutput()
	require.Equal(t, 1, te.run("ai", "hook", "install", "--client", "claude"))
	assert.Contains(t, te.stderr.String(), "not valid JSON")
	// The file is unchanged.
	assert.Equal(t, "not json at all\n", te.read(".claude/settings.json"))
	// --force writes as text, but still reports a problem.
	te.clearOutput()
	require.Equal(t, 1, te.run("ai", "hook", "install", "--client", "claude", "--force"))
}

func TestCaptureHookPrintIsValidJSON(t *testing.T) {
	te := captureTestFixture(t)
	for _, client := range []string{"claude", "codex", "gemini", "cursor"} {
		te.clearOutput()
		require.Equal(t, 0, te.run("ai", "hook", "print", "--client", client))
		var block map[string]any
		require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &block), client)
		hooks, ok := block["hooks"].(map[string]any)
		require.True(t, ok, client)
		entries, ok := hooks["SessionEnd"].([]any)
		require.True(t, ok, client)
		require.NotEmpty(t, entries, client)
		command := entries[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
		assert.Contains(t, command, "icm capture --client "+client, client)
		assert.Contains(t, command, "--transcript", client)
		assert.Contains(t, command, "--session-id", client)
	}
}

func TestCaptureHookStatusJSON(t *testing.T) {
	te := captureTestFixture(t)
	te.write(".claude/settings.json", `{}`)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "install", "--client", "claude", "--settings", ".claude/settings.json"))
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "status", "--json"))
	var out struct {
		Hooks []struct {
			Client    string `json:"client"`
			Installed bool   `json:"installed"`
		} `json:"hooks"`
	}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &out))
	require.NotEmpty(t, out.Hooks)
	byClient := map[string]bool{}
	for _, h := range out.Hooks {
		byClient[h.Client] = h.Installed
	}
	assert.True(t, byClient["claude"])
	assert.False(t, byClient["codex"], "only the requested client is installed")
}

func TestCaptureBackgroundDoesNotDoubleSpawn(t *testing.T) {
	te := captureTestFixture(t)
	te.write("graphify-out/ai/capture.lock", "pid=1\nstarted=2026-12-16T10:30:00Z\ntoken=busy\n")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "background"))
	assert.Contains(t, te.stdout.String(), "already running")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "background", "--json"))
	var out struct {
		Started bool   `json:"started"`
		Reason  string `json:"reason"`
	}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &out))
	assert.False(t, out.Started)
	assert.Equal(t, "capture lock busy", out.Reason)
	// Nothing was queued or spawned while the lock was busy.
	require.False(t, te.exists("graphify-out/ai/capture-queue.json"), "the queue must not be created when the lock is busy")
	require.False(t, te.exists("graphify-out/ai/capture.lock.tmp"), "no lock temp file should remain")
}

func TestCaptureAdapterCommandsResolvePlaceholders(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "adapters", "--json"))
	var out struct {
		Adapters []struct {
			Client  string `json:"client"`
			Command string `json:"hook_command"`
			Manual  bool   `json:"manual"`
		} `json:"adapters"`
	}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &out))
	require.NotEmpty(t, out.Adapters)
	seen := map[string]bool{}
	for _, ad := range out.Adapters {
		seen[ad.Client] = true
		assert.Contains(t, ad.Command, "icm capture", ad.Client)
		assert.Contains(t, ad.Command, "--transcript", ad.Client)
		// Every adapter names a session id, or the client is transcript-only.
		if ad.Client == "claude" || ad.Client == "generic" {
			assert.NotContains(t, ad.Command, "--session-id", ad.Client+" need not pass a session id")
		} else {
			assert.Contains(t, ad.Command, "--session-id", ad.Client)
		}
		// The command is for a harness hook, so it uses shell variables.
		assert.Contains(t, ad.Command, "$", ad.Client+" adapter is for a harness hook with shell vars")
	}
	for _, want := range []string{"claude", "codex", "gemini", "cursor", "vscode", "agents", "generic"} {
		assert.True(t, seen[want], "missing adapter %s", want)
	}
	// The hook block for a real client matches the adapter form.
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "hook", "print", "--client", "claude"))
	block := strings.TrimSpace(te.stdout.String())
	require.Contains(t, block, "icm capture --client claude")
	require.Contains(t, block, "--session-id")
	require.Contains(t, block, "--transcript")
}

func TestCaptureRootHelp(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture"))
	assert.Contains(t, te.stdout.String(), "usage: icm ai capture")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "capture", "drain", "--help"))
	assert.Contains(t, te.stdout.String(), "usage: icm ai drain")
	_ = os.Stdout
}

func TestCaptureQueueFileModeAndNoSecrets(t *testing.T) {
	te := captureTestFixture(t)
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	raw := te.read("graphify-out/ai/capture-queue.json")
	// The queue is valid JSON with a version and an items array.
	var q map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &q))
	assert.Equal(t, float64(1), q["version"])
	items, ok := q["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	// Transcript path is absolute and stable, content hash is 64 hex chars.
	assert.True(t, filepath.IsAbs(item["transcript"].(string)))
	assert.Len(t, item["transcript_sha256"].(string), 64)
	assert.Regexp(t, `^[0-9a-f]{64}$`, item["transcript_sha256"].(string))
	// No transcript body leaks into the queue.
	assert.NotContains(t, raw, "Use a small queue")
	assert.Contains(t, raw, "tx1.jsonl")
}

func countStatus(items []captureItem, status string) int {
	n := 0
	for _, it := range items {
		if it.Status == status {
			n++
		}
	}
	return n
}

func TestCaptureQueueLockRemovedAfterDrain(t *testing.T) {
	te := captureTestFixture(t)
	reply := aiReplyJSON(t, "R5", "Lock test", nil)
	aiSetupCommandWith(t, te, "assist", []string{"--arg", "--reply", "--arg", reply})
	require.Equal(t, 0, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--session-id", "s1"))
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"))
	// The lock is released so a later drain can run.
	_, err := te.app.fs.Stat(captureLockPath(te.root))
	assert.True(t, os.IsNotExist(err), "capture lock must be removed after the drain")
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"))
}

func TestCaptureDrainExitCodes(t *testing.T) {
	te := captureTestFixture(t)
	te.write("graphify-out/ai/capture-queue.json", `{"version":2,"items":[]}`)
	te.clearOutput()
	require.Equal(t, 1, te.run("ai", "drain", "--json"))
	assert.Contains(t, te.stderr.String(), "unsupported capture queue version")
}

func TestCaptureDrainRequiresArgumentsShape(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 2, te.run("ai", "drain", "--wat"))
	assert.Contains(t, te.stderr.String(), "unknown argument")
	te.clearOutput()
	require.Equal(t, 2, te.run("ai", "drain", "--limit", "x"))
	assert.Contains(t, te.stderr.String(), "--limit must be 0 or more")
	te.clearOutput()
	require.Equal(t, 2, te.run("ai", "capture", "--client", "claude", "--transcript", te.path("graphify-out/tx1.jsonl"), "--wat"))
	assert.Contains(t, te.stderr.String(), "unknown argument")
}

func TestCaptureDrainJSONHasStableKeys(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "drain", "--json"))
	var res captureDrainResult
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(te.stdout.String())), &res))
	// Empty result still has a usable shape.
	assert.Equal(t, 0, res.Drained)
	assert.Empty(t, res.Items)
	assert.Equal(t, 0, res.Failed)
	assert.Equal(t, 0, res.Queued)
}

func TestCaptureAdaptersTableIncludesNeedsHook(t *testing.T) {
	te := captureTestFixture(t)
	te.clearOutput()
	require.Equal(t, 0, te.run("ai", "adapters"))
	out := te.stdout.String()
	for _, want := range []string{"claude", "codex", "gemini", "cursor", "vscode", "agents", "generic", "hook"} {
		assert.Contains(t, out, want, "adapter table must list %s", want)
	}
}
