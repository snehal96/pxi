package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A Codex session: the hook sees an apply_patch, the rollout records the file
// change, and the review endpoint shows that file only.
func TestPxiAgentCodexSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, _, _ := wtRepo(t)
	root = evalPath(root)
	const id = "019a0b1c-2d3e-7f40-8a5b-6c7d8e9f0a1b"
	ctx := context.Background()
	tr := filepath.Join(t.TempDir(), "rollout-2026-12-03T10-00-00-"+id+".jsonl")
	in := pxiSessHookIn{SessionID: id, Cwd: root, TranscriptPath: tr}
	if err := pxiSessHook(ctx, "codex", "start", in); err != nil {
		t.Fatal(err)
	}
	in.ToolName = "apply_patch"
	in.ToolInput, _ = json.Marshal(map[string]string{"command": "*** Begin Patch\n*** Add File: notes/new.txt\n+hi\n*** Update File: README.md\n@@\n-x\n+y\n*** End Patch"})
	if err := pxiSessHook(ctx, "codex", "touch", in); err != nil {
		t.Fatal(err)
	}
	rec, err := pxiSessLoad(id)
	if err != nil || rec.Agent != "codex" || len(rec.Repos) != 1 || rec.Repos[0].Root != root {
		t.Fatalf("record %+v %v", rec, err)
	}
	if got := pxiAgentEditPaths("codex", root, in.ToolInput); len(got) != 2 || got[0] != filepath.Join(root, "notes/new.txt") {
		t.Fatalf("patch paths %v", got)
	}
	// The session adds a file; something else changes another.
	os.MkdirAll(filepath.Join(root, "notes"), 0o755)
	os.WriteFile(filepath.Join(root, "notes/new.txt"), []byte("hi\n"), 0o644)
	os.WriteFile(filepath.Join(root, "other.txt"), []byte("o\n"), 0o644)
	line, _ := json.Marshal(map[string]any{"type": "event_msg", "payload": map[string]any{"type": "item_completed",
		"item": map[string]any{"type": "FileChange", "changes": map[string]any{filepath.Join(root, "notes/new.txt"): map[string]any{"type": "add"}}, "status": "completed"}}})
	os.WriteFile(tr, append(line, '\n'), 0o644)
	h := hostGuard(wtServer(t, root))
	r := serve(h, "GET", "/api/pxi/session?id="+id, "127.0.0.1:7777", "", "")
	var m struct {
		Agent  string
		Files  []pxiSessFile
		Others int
	}
	json.Unmarshal(r.Body.Bytes(), &m)
	if r.Code != 200 || m.Agent != "Codex" || len(m.Files) != 1 || m.Files[0].Path != "notes/new.txt" || m.Others != 1 {
		t.Fatalf("session: %d %s", r.Code, r.Body)
	}
	// A review command that cannot name its session finds it by folder.
	if got := pxiAgentLatest("codex", root, root); got != id {
		t.Fatalf("latest: %q", got)
	}
	if got := pxiAgentLatest("gemini", root, root); got != "" {
		t.Fatalf("latest gemini: %q", got)
	}
}

func TestPxiAgentGeminiTranscript(t *testing.T) {
	tr := filepath.Join(t.TempDir(), "session.jsonl")
	lines := []string{
		`{"sessionId":"x","projectHash":"y","startTime":"z"}`,
		`{"id":"1","type":"gemini","toolCalls":[{"id":"a","name":"replace","args":{"file_path":"/r/a.go","old_string":"x"}},{"id":"b","name":"read_file","args":{"file_path":"/r/b.go"}}]}`,
		`{"id":"2","type":"gemini","toolCalls":[{"id":"c","name":"write_file","args":{"file_path":"/r/c.go","content":"x"}}]}`,
	}
	os.WriteFile(tr, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	got := pxiAgentTouched("gemini", tr)
	if len(got) != 2 || got[0] != "/r/a.go" || got[1] != "/r/c.go" {
		t.Fatalf("touched %v", got)
	}
	if p := pxiAgentEditPaths("gemini", "/r", json.RawMessage(`{"file_path":"sub/d.go"}`)); len(p) != 1 || p[0] != "/r/sub/d.go" {
		t.Fatalf("edit paths %v", p)
	}
}

// Reject undoes the hunk on disk and queues the note; each agent's hook gets
// it once, in that agent's shape.
func TestPxiHunkRejectFeedback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, _, _ := wtRepo(t)
	root = evalPath(root)
	os.WriteFile(filepath.Join(root, "calc.py"), []byte("def add(a, b):\n    return a + b\n"), 0o644)
	exec.Command("git", "-C", root, "add", ".").Run()
	exec.Command("git", "-C", root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "calc").Run()
	os.WriteFile(filepath.Join(root, "calc.py"), []byte("def add(a, b):\n    return a - b\n"), 0o644)
	h := hostGuard(wtServer(t, root))
	hunk := "@@ -1,2 +1,2 @@\n def add(a, b):\n-    return a + b\n+    return a - b\n"
	body, _ := json.Marshal(map[string]string{"path": "calc.py", "hunk": hunk, "reason": "add must add"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/pxi/hunk/reject", strings.NewReader(string(body)))
	req.Host = "127.0.0.1:7777"
	req.Header.Set("Origin", "http://127.0.0.1:7777")
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"queued":true`) {
		t.Fatalf("reject: %d %s", rec.Code, rec.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "calc.py")); !strings.Contains(string(b), "a + b") {
		t.Fatalf("hunk not undone: %s", b)
	}
	ctx := context.Background()
	in, _ := json.Marshal(map[string]any{"session_id": "x", "cwd": root})
	// Claude: Stop blocks with the reason; the note is gone afterwards.
	out := pxiFbHook(ctx, "claude", "stop", in)
	var stop struct{ Decision, Reason string }
	if json.Unmarshal([]byte(out), &stop) != nil || stop.Decision != "block" || !strings.Contains(stop.Reason, "add must add") || !strings.Contains(stop.Reason, "calc.py (line 2)") {
		t.Fatalf("claude stop: %s", out)
	}
	if out := pxiFbHook(ctx, "claude", "prompt", in); out != "" {
		t.Fatalf("note handed out twice: %s", out)
	}
	// Gemini and Codex shapes.
	queue := func() {
		if err := pxiFbAdd(root, pxiFbItem{At: "2099-01-01T00:00:00Z", File: "calc.py", Lines: "line 2", Reason: "r", Hunk: hunk}); err != nil {
			t.Fatal(err)
		}
	}
	// A note older than a day is dropped; one from the future stands for "now" here.
	queue()
	if out := pxiFbHook(ctx, "gemini", "stop", in); !strings.Contains(out, `"decision":"deny"`) {
		t.Fatalf("gemini stop: %s", out)
	}
	queue()
	if out := pxiFbHook(ctx, "gemini", "prompt", in); !strings.Contains(out, `"hookEventName":"BeforeAgent"`) {
		t.Fatalf("gemini prompt: %s", out)
	}
	queue()
	if out := pxiFbHook(ctx, "codex", "prompt", in); !strings.Contains(out, `"hookEventName":"UserPromptSubmit"`) {
		t.Fatalf("codex prompt: %s", out)
	}
	// Already continuing because of a stop hook, with nothing new: no loop.
	active, _ := json.Marshal(map[string]any{"session_id": "x", "cwd": root, "stop_hook_active": true})
	if out := pxiFbHook(ctx, "claude", "stop", active); out != "" {
		t.Fatalf("stop loop: %s", out)
	}
	// A hunk that no longer matches the file is refused, and nothing is queued.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/api/pxi/hunk/reject", strings.NewReader(string(body)))
	req.Host = "127.0.0.1:7777"
	req.Header.Set("Origin", "http://127.0.0.1:7777")
	h.ServeHTTP(rec, req)
	if rec.Code != 409 || pxiFbPeek(root) {
		t.Fatalf("stale reject: %d %s", rec.Code, rec.Body)
	}
}
