package main

// Reject a hunk, and tell the agent why. In any diff of uncommitted agent work
// (the working tree, a worktree, a /pxi:review session, a review checkpoint),
// Reject… undoes that hunk in the working tree with `git apply -R` and queues
// the hunk and your reason for the repository it is in. The agent picks the
// queue up through its pxi hooks: Claude Code when it stops (it keeps going and
// deals with it) or on your next message; the same for Codex (Stop,
// UserPromptSubmit) and Gemini CLI (AfterAgent, BeforeAgent). Nothing is pushed into a running process; the agent asks.
//
// The queue is ~/.pxi/feedback/<hash of repo root>.json, 0600, at most
// pxiFbMaxItems notes, each dropped after pxiFbMaxAge. Taking it is a rename,
// so two sessions in one repository never both get the same note.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"px0/internal/render"
)

const (
	pxiFbMaxItems  = 30
	pxiFbMaxHunk   = 4000 // bytes of a hunk kept in a note
	pxiFbMaxReason = 2000
	pxiFbMaxAge    = 24 * time.Hour
)

type pxiFbItem struct {
	At     string `json:"at"`
	File   string `json:"file"` // relative to the repository
	Lines  string `json:"lines"`
	Reason string `json:"reason"`
	Hunk   string `json:"hunk"`
}

type pxiFbQueue struct {
	Root  string      `json:"root"`
	Items []pxiFbItem `json:"items"`
}

func pxiFbDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".pxi", "feedback")
	return dir, os.MkdirAll(dir, 0o700)
}

func pxiFbFile(root string) (string, error) {
	dir, err := pxiFbDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(dir, hex.EncodeToString(sum[:8])+".json"), nil
}

func pxiFbRead(path string) pxiFbQueue {
	var q pxiFbQueue
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &q)
	}
	// Old notes are about code that has moved on.
	keep := q.Items[:0]
	for _, it := range q.Items {
		if t, err := time.Parse(time.RFC3339, it.At); err == nil && time.Since(t) < pxiFbMaxAge {
			keep = append(keep, it)
		}
	}
	q.Items = keep
	return q
}

// pxiFbAdd queues one note for root (a git top level, symlinks resolved).
func pxiFbAdd(root string, it pxiFbItem) error {
	path, err := pxiFbFile(root)
	if err != nil {
		return err
	}
	unlock := pxiSessLock("fb-" + filepath.Base(path))
	defer unlock()
	q := pxiFbRead(path)
	q.Root = root
	q.Items = append(q.Items, it)
	if len(q.Items) > pxiFbMaxItems {
		q.Items = q.Items[len(q.Items)-pxiFbMaxItems:]
	}
	b, _ := json.MarshalIndent(q, "", " ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// pxiFbTake removes and returns the notes queued for root.
func pxiFbTake(root string) []pxiFbItem {
	path, err := pxiFbFile(root)
	if err != nil {
		return nil
	}
	claim := path + ".take-" + strconv.Itoa(os.Getpid())
	if os.Rename(path, claim) != nil {
		return nil // nothing queued, or another session took it
	}
	defer os.Remove(claim)
	q := pxiFbRead(claim)
	if q.Root != root {
		return nil
	}
	return q.Items
}

// pxiFbPeek reports whether notes are waiting for root, without taking them.
func pxiFbPeek(root string) bool {
	path, err := pxiFbFile(root)
	if err != nil {
		return false
	}
	q := pxiFbRead(path)
	return q.Root == root && len(q.Items) > 0
}

// pxiFbText is what the agent reads.
func pxiFbText(items []pxiFbItem) string {
	var b strings.Builder
	n := len(items)
	fmt.Fprintf(&b, "pxi review: the user rejected %d of your changes in pxi and undid them in the working tree. ", n)
	b.WriteString("Do not put them back as they were. Read each reason and adjust your approach; if a reason is empty, ask the user what they want instead.\n")
	for i, it := range items {
		fmt.Fprintf(&b, "\n%d. %s (%s)\n", i+1, it.File, it.Lines)
		if r := strings.TrimSpace(it.Reason); r != "" {
			fmt.Fprintf(&b, "   Reason: %s\n", r)
		} else {
			b.WriteString("   Reason: (none given)\n")
		}
		fmt.Fprintf(&b, "   Rejected hunk:\n```diff\n%s\n```\n", strings.TrimRight(it.Hunk, "\n"))
	}
	return b.String()
}

// pxiFbLines names the lines the hunk added, in the file as the agent left it:
// "line 12", "lines 12-18", or "around line 12" for a pure deletion.
func pxiFbLines(hunk string) string {
	lines := strings.Split(strings.TrimRight(hunk, "\n"), "\n")
	var o1, oc, n int
	if _, err := fmt.Sscanf(lines[0], "@@ -%d,%d +%d", &o1, &oc, &n); err != nil {
		return "one hunk"
	}
	first, last, at := 0, 0, n
	for _, l := range lines[1:] {
		switch {
		case strings.HasPrefix(l, "+"):
			if first == 0 {
				first = n
			}
			last = n
			n++
		case strings.HasPrefix(l, "-"):
			if first == 0 && at == n {
				at = n
			}
		default:
			n++
			if first == 0 {
				at = n
			}
		}
	}
	switch {
	case first == 0:
		return "around line " + strconv.Itoa(max(at, 1))
	case first == last:
		return "line " + strconv.Itoa(first)
	}
	return "lines " + strconv.Itoa(first) + "-" + strconv.Itoa(last)
}

// ---------------------------------------------------------------- HTTP

// handlePxiHunkReject: POST {path, hunk, reason}. path is a workspace path or
// "@wt/<worktree>/<path>".
func (s *Server) handlePxiHunkReject(w http.ResponseWriter, r *http.Request) {
	if !localPost(w, r) {
		return
	}
	var b struct{ Path, Hunk, Reason string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&b); err != nil || b.Path == "" || b.Hunk == "" {
		fail(w, http.StatusBadRequest, "path and hunk are required")
		return
	}
	var abs, root, rel string
	if isWTPath(b.Path) {
		a, _, wt, inner, ok := s.worktrees().resolve(b.Path)
		if !ok || inner == "" {
			fail(w, http.StatusBadRequest, "bad path")
			return
		}
		abs, root, rel = a, wt.Path, inner
	} else {
		a, rp, ok := s.safePath(b.Path)
		if !ok || rp == "" {
			fail(w, http.StatusBadRequest, "bad path")
			return
		}
		abs, root, rel = a, s.ix.Root(), rp
	}
	if isGitInternalPath(rel) {
		fail(w, http.StatusForbidden, "cannot modify .git directory")
		return
	}
	if err := gitApplyHunk(root, rel, b.Hunk, "discard"); err != nil {
		fail(w, http.StatusConflict, "the file has changed since this diff was made; reload it and try again ("+err.Error()+")")
		return
	}
	render.Evict(abs)
	if !isWTPath(b.Path) {
		if s.lsp != nil {
			s.lsp.CloseDoc(abs, rel)
			s.lsp.RefreshOpenDocs()
		}
		s.ix.TouchPath(rel)
	}
	if s.gitWatcher != nil {
		s.gitWatcher.Trigger()
	}
	ctx, cancel := pxiCtx(r, 10*time.Second)
	defer cancel()
	top := pxiSessRootOf(ctx, abs)
	queued := false
	if top != "" {
		file, _ := pxiSessRel(abs, top)
		hunk := b.Hunk
		if len(hunk) > pxiFbMaxHunk {
			hunk = hunk[:pxiFbMaxHunk] + "\n… (cut)"
		}
		reason := strings.TrimSpace(b.Reason)
		if len(reason) > pxiFbMaxReason {
			reason = reason[:pxiFbMaxReason]
		}
		queued = pxiFbAdd(top, pxiFbItem{At: time.Now().Format(time.RFC3339), File: file, Lines: pxiFbLines(b.Hunk), Reason: reason, Hunk: hunk}) == nil
	}
	writeJSON(w, map[string]any{"ok": true, "queued": queued, "repo": filepath.Base(top)})
}

// ---------------------------------------------------------------- hooks

// pxiFbRoots: the repositories a hook's session works in: those its pxi
// session record lists, and the one around its folder.
func pxiFbRoots(ctx context.Context, sessionID, cwd string) []string {
	var roots []string
	seen := map[string]bool{}
	add := func(r string) {
		if r != "" && !seen[r] {
			seen[r] = true
			roots = append(roots, r)
		}
	}
	if cwd != "" {
		add(pxiSessRootOf(ctx, cwd))
	}
	if pxiClaudeIDRe.MatchString(sessionID) {
		if rec, err := pxiSessLoad(sessionID); err == nil {
			for _, r := range rec.Repos {
				add(r.Root)
			}
		}
	}
	return roots
}

// pxiFbHook answers an agent hook. agent/event say which output shape the
// agent expects; it prints nothing when no note is waiting.
func pxiFbHook(ctx context.Context, agent, event string, in []byte) string {
	var h struct {
		SessionID      string `json:"session_id"`
		Cwd            string `json:"cwd"`
		StopHookActive bool   `json:"stop_hook_active"`
	}
	json.Unmarshal(in, &h)
	if h.Cwd == "" {
		h.Cwd, _ = os.Getwd()
	}
	roots := pxiFbRoots(ctx, h.SessionID, h.Cwd)
	if event == "stop" && h.StopHookActive {
		// Already continuing because of a stop hook: wait for the next prompt
		// rather than chain, unless new notes arrived meanwhile.
		any := false
		for _, r := range roots {
			any = any || pxiFbPeek(r)
		}
		if !any {
			return ""
		}
	}
	var items []pxiFbItem
	for _, r := range roots {
		items = append(items, pxiFbTake(r)...)
	}
	if len(items) == 0 {
		return ""
	}
	text := pxiFbText(items)
	var out any
	switch agent + "/" + event {
	case "claude/stop", "codex/stop":
		out = map[string]any{"decision": "block", "reason": text}
	case "claude/prompt", "codex/prompt":
		out = map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "UserPromptSubmit", "additionalContext": text}}
	case "gemini/stop": // AfterAgent: deny sends the reason back as a new prompt
		out = map[string]any{"decision": "deny", "reason": text}
	case "gemini/prompt": // BeforeAgent
		out = map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "BeforeAgent", "additionalContext": text}}
	default:
		return text
	}
	j, _ := json.Marshal(out)
	return string(j)
}
