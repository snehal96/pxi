package main

// Claude session review: "what did this Claude Code session change?", in one
// click from the session itself, across every repository the session edited.
//
// The pxi plugin for Claude Code (claude-plugin/) runs `pxi --claude-session
// start` when a session starts and `pxi --claude-session touch` before each
// of its Edit/Write tools runs. Each snapshots a repository as a git tree
// (pxiSnapshotTree, the same throwaway-index trick as the review checkpoint)
// the first time the session reaches it: the repository it started in at the
// start, any other one just before its first edit there. One small record,
// ~/.pxi/claude-sessions/<id>.json, lists them. The plugin's /pxi:review runs
// `pxi --claude-session open <id>`, which opens
// pxi://session?id=<id>&repo=<n>... for the repositories with changes; the Mac
// app reads the record to find their folders and shows each one's changes in a
// window tab: the files the session's file tools touched (from its
// transcript), diffed from that repository's snapshot to now.
//
// The link carries only the id and indexes into the record. The folders come
// from the record, which only a local process can write, so a web page cannot
// make pxi open an arbitrary folder. Nothing runs or is kept in memory until a
// session is opened; records and repositories per record are capped and the
// snapshots are unreferenced git trees that git's own gc removes after its
// usual grace period.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	pxiSessMaxRecords = 300  // newest records kept in ~/.pxi/claude-sessions
	pxiSessMaxRepos   = 32   // repositories recorded per session
	pxiSessMaxFiles   = 2000 // changed files sent to the page; touched paths read from a transcript
	pxiSessMaxScan    = 256 << 20
	pxiSessMaxLookups = 200 // folders `open` checks for a repository it has no snapshot of
)

// pxiSessRepo is one repository the session reached and how it looked then.
type pxiSessRepo struct {
	Root  string `json:"root"`  // git top level
	Tree  string `json:"tree"`  // the snapshot
	Since string `json:"since"` // "start" (session start), "edit" (just before its first edit here) or "head" (the last commit: edited before the plugin saw it)
	At    string `json:"at"`
}

type pxiSessRecord struct {
	ID         string        `json:"id"`
	Agent      string        `json:"agent,omitempty"` // "" (Claude Code), "codex" or "gemini" (fork_agents.go)
	Cwd        string        `json:"cwd"`             // where the session runs
	At         string        `json:"at"`
	Transcript string        `json:"transcript,omitempty"`
	Repos      []pxiSessRepo `json:"repos"`
	// One repository only, as written before sessions spanned several; read, never written.
	Root  string `json:"root,omitempty"`
	Tree  string `json:"tree,omitempty"`
	Since string `json:"since,omitempty"`
}

func (rec *pxiSessRecord) repo(root string) (int, bool) {
	for i, r := range rec.Repos {
		if r.Root == root {
			return i, true
		}
	}
	return -1, false
}

func pxiSessDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".pxi", "claude-sessions"), nil
}

func pxiSessLoad(id string) (pxiSessRecord, error) {
	var rec pxiSessRecord
	if !pxiClaudeIDRe.MatchString(id) {
		return rec, errors.New("not a Claude session id")
	}
	dir, err := pxiSessDir()
	if err != nil {
		return rec, err
	}
	b, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return rec, errors.New("pxi has no record of this session; install the pxi plugin for Claude Code (see docs/pxi/claude-plugin.md)")
	}
	damaged := errors.New("the record of this session is damaged")
	if err := json.Unmarshal(b, &rec); err != nil || rec.ID != id {
		return rec, damaged
	}
	if len(rec.Repos) == 0 && rec.Root != "" {
		rec.Repos = []pxiSessRepo{{Root: rec.Root, Tree: rec.Tree, Since: rec.Since, At: rec.At}}
	}
	rec.Root, rec.Tree, rec.Since = "", "", ""
	if len(rec.Repos) > pxiSessMaxRepos {
		return rec, damaged
	}
	for _, r := range rec.Repos {
		if !validSHA(r.Tree) || !filepath.IsAbs(r.Root) {
			return rec, damaged
		}
	}
	return rec, nil
}

func pxiSessSave(rec pxiSessRecord) error {
	dir, err := pxiSessDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if rec.Repos == nil {
		rec.Repos = []pxiSessRepo{}
	}
	b, _ := json.Marshal(rec)
	tmp := filepath.Join(dir, "."+rec.ID+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, rec.ID+".json")); err != nil {
		return err
	}
	pxiSessPrune(dir)
	return nil
}

// pxiSessLock serialises changes to one record: a session's subagents can
// edit in two new repositories at the same moment. A lock older than a
// minute is left over from a killed process and is taken over.
func pxiSessLock(id string) func() {
	dir, err := pxiSessDir()
	if err != nil || os.MkdirAll(dir, 0o700) != nil {
		return func() {}
	}
	p := filepath.Join(dir, "."+id+".lock")
	for t0 := time.Now(); time.Since(t0) < 20*time.Second; time.Sleep(25 * time.Millisecond) {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f.Close()
			return func() { os.Remove(p) }
		}
		if !os.IsExist(err) {
			return func() {} // cannot write here (an agent's sandbox): do not wait
		}
		if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > time.Minute {
			os.Remove(p)
		}
	}
	return func() {} // go ahead unlocked rather than hold up the session
}

// pxiSessPrune keeps the newest pxiSessMaxRecords records.
func pxiSessPrune(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil || len(ents) <= pxiSessMaxRecords {
		return
	}
	type f struct {
		name string
		mod  time.Time
	}
	var fs []f
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".json") {
			fs = append(fs, f{e.Name(), fi.ModTime()})
		}
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].mod.After(fs[j].mod) })
	for _, x := range fs[min(len(fs), pxiSessMaxRecords):] {
		os.Remove(filepath.Join(dir, x.name))
	}
}

// pxiSessRootOf is the git top level holding path (a file that may not exist
// yet, or a folder), or "" outside any repository.
func pxiSessRootOf(ctx context.Context, path string) string {
	dir := path
	for {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
	top, err := pxiGit(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil || strings.TrimSpace(top) == "" {
		return ""
	}
	return evalPath(strings.TrimSpace(top))
}

// pxiSessAdd snapshots root for the session, unless it has one already. since
// "head" takes the last commit instead of the disk: for edits made before the
// plugin saw them, whose "before" can no longer be seen.
func pxiSessAdd(ctx context.Context, rec *pxiSessRecord, root, since string) (bool, error) {
	if _, ok := rec.repo(root); ok {
		return false, nil
	}
	if len(rec.Repos) >= pxiSessMaxRepos {
		return false, errors.New("this session already reaches " + strconv.Itoa(pxiSessMaxRepos) + " repositories")
	}
	r := pxiSessRepo{Root: root, Since: since, At: time.Now().Format(time.RFC3339)}
	if since == "head" {
		out, err := pxiGit(ctx, root, "rev-parse", "HEAD^{tree}")
		if err != nil {
			return false, errors.New(root + " has no commits yet")
		}
		r.Tree = strings.TrimSpace(out)
	} else {
		t, err := pxiSnapshotTree(ctx, root)
		if err != nil {
			return false, err
		}
		r.Tree = t
	}
	rec.Repos = append(rec.Repos, r)
	return true, nil
}

// pxiSessRecordNew starts a record for session id; with the repository cwd is
// in, if any, snapshotted as `since`.
func pxiSessRecordNew(ctx context.Context, id, cwd, transcript, since string) (pxiSessRecord, error) {
	rec := pxiSessRecord{ID: id, Cwd: cwd, At: time.Now().Format(time.RFC3339), Transcript: transcript, Repos: []pxiSessRepo{}}
	if root := pxiSessRootOf(ctx, cwd); root != "" {
		if _, err := pxiSessAdd(ctx, &rec, root, since); err != nil {
			return rec, err
		}
	}
	return rec, nil
}

// pxiSessFindTranscript finds a session's transcript when no hook recorded it:
// <claude config dir>/projects/<project>/<id>.jsonl.
func pxiSessFindTranscript(id string) string {
	home, _ := os.UserHomeDir()
	dirs := []string{os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")}
	more, _ := filepath.Glob(filepath.Join(home, ".claude-*"))
	for _, d := range append(dirs, more...) {
		if d == "" {
			continue
		}
		if m, _ := filepath.Glob(filepath.Join(d, "projects", "*", id+".jsonl")); len(m) > 0 {
			return m[0]
		}
	}
	return ""
}

// ---------------------------------------------------------------- command line (the plugin's hooks and command)

type pxiSessHookIn struct {
	SessionID      string          `json:"session_id"`
	Cwd            string          `json:"cwd"`
	TranscriptPath string          `json:"transcript_path"`
	ToolName       string          `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
}

// pxiSessionCLI runs `pxi --claude-session start|touch|feedback|open` and
// `pxi --agent-session <claude|codex|gemini> ...` (fork_agents.go); false for
// any other command line. A flag, not a word: a pxi from before this feature
// rejects an unknown flag and exits, where it would take a word for a folder
// to serve.
func pxiSessionCLI(args []string) bool {
	if len(args) < 2 {
		return false
	}
	agent := ""
	switch strings.TrimLeft(args[0], "-") {
	case "claude-session":
		args = args[1:]
	case "agent-session":
		if _, ok := pxiAgents[args[1]]; !ok || len(args) < 3 {
			fmt.Println("usage: pxi --agent-session claude|codex|gemini start|touch|feedback|open")
			return true
		}
		if args[1] != "claude" {
			agent = args[1]
		}
		args = args[2:]
	default:
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch args[0] {
	case "start", "touch":
		// Hooks (session start; before a file tool): JSON on stdin. Never
		// fail or slow the session: errors go to stderr, exit 0, nothing printed.
		var in pxiSessHookIn
		if err := json.NewDecoder(io.LimitReader(os.Stdin, 4<<20)).Decode(&in); err != nil || !pxiClaudeIDRe.MatchString(in.SessionID) {
			return true
		}
		if err := pxiSessHook(ctx, agent, args[0], in); err != nil {
			fmt.Fprintln(os.Stderr, "pxi:", err)
		}
	case "feedback":
		// Hooks (stop, prompt): hand the agent what was rejected in pxi for
		// its repositories (fork_feedback.go).
		if len(args) < 2 || (args[1] != "stop" && args[1] != "prompt") {
			return true
		}
		in, _ := io.ReadAll(io.LimitReader(os.Stdin, 4<<20))
		name := agent
		if name == "" {
			name = "claude"
		}
		if out := pxiFbHook(ctx, name, args[1], in); out != "" {
			fmt.Println(out)
		}
	case "open":
		id := ""
		if len(args) >= 2 {
			id = strings.TrimSpace(args[1])
		}
		if !pxiClaudeIDRe.MatchString(id) && agent != "" {
			// Codex and Gemini commands cannot always name their session: take
			// the newest one of that agent working here.
			cwd, _ := os.Getwd()
			id = pxiAgentLatest(agent, cwd, pxiSessRootOf(ctx, cwd))
			if id == "" {
				fmt.Println("pxi: no " + pxiAgentLabel(agent) + " session recorded for this folder. Is the pxi " + pxiAgentLabel(agent) + " plugin installed? See docs/pxi/agents.md.")
				return true
			}
		}
		if !pxiClaudeIDRe.MatchString(id) {
			fmt.Println("pxi: no session id. Run this from the /pxi:review command.")
			return true
		}
		fmt.Println(pxiSessOpen(ctx, agent, id))
	default:
		fmt.Println("usage: pxi --claude-session start|touch|feedback|open <session id>")
	}
	return true
}

func pxiSessHook(ctx context.Context, agent, what string, in pxiSessHookIn) error {
	if what == "touch" {
		// One edit can name several files (a Codex patch): each repository once.
		seen := map[string]bool{}
		for _, p := range pxiAgentEditPaths(agent, in.Cwd, in.ToolInput) {
			root := pxiSessRootOf(ctx, p)
			if root == "" || seen[root] {
				continue // not in a repository: nothing to diff against
			}
			seen[root] = true
			if err := pxiSessTouchRoot(ctx, agent, root, in); err != nil {
				return err
			}
		}
		return nil
	}
	return pxiSessTouchRoot(ctx, agent, "", in)
}

// pxiSessTouchRoot records the session start (root "") or snapshots root
// before the session's first edit there.
func pxiSessTouchRoot(ctx context.Context, agent, root string, in pxiSessHookIn) error {
	what := "touch"
	if root == "" {
		what = "start"
	} else if rec, err := pxiSessLoad(in.SessionID); err == nil {
		if _, ok := rec.repo(root); ok {
			return nil // every edit after the first in a repository: no lock, no write
		}
	}
	unlock := pxiSessLock(in.SessionID)
	defer unlock()
	rec, err := pxiSessLoad(in.SessionID)
	if err != nil {
		if what == "start" {
			rec, err = pxiSessRecordNew(ctx, in.SessionID, in.Cwd, in.TranscriptPath, "start")
			if err != nil {
				return err
			}
			rec.Agent = agent
			return pxiSessSave(rec)
		}
		// Editing, with no record: the session started before the plugin was installed.
		rec = pxiSessRecord{ID: in.SessionID, Agent: agent, Cwd: in.Cwd, At: time.Now().Format(time.RFC3339), Transcript: in.TranscriptPath}
	}
	if what == "start" {
		return nil // resumed or compacted: keep the start of the session
	}
	added, err := pxiSessAdd(ctx, &rec, root, "edit")
	if err != nil || !added {
		return err
	}
	if rec.Transcript == "" {
		rec.Transcript = in.TranscriptPath
	}
	return pxiSessSave(rec)
}

// pxiSessOpen opens the session's changes in pxi and says what it opened.
func pxiSessOpen(ctx context.Context, agent, id string) string {
	unlock := pxiSessLock(id)
	rec, err := pxiSessLoad(id)
	dirty := false
	if err != nil {
		// Started before the plugin was installed: review since the last commit.
		cwd, _ := os.Getwd()
		if rec, err = pxiSessRecordNew(ctx, id, cwd, pxiAgentFindTranscript(agent, id), "head"); err != nil {
			unlock()
			return "pxi: " + err.Error()
		}
		rec.Agent = agent
		dirty = true
	}
	touched := pxiAgentTouched(rec.Agent, rec.Transcript)
	// Files the session edited in a repository it has no snapshot of (edited
	// before the plugin was installed): review those since the last commit.
	var outside []string
	lookups := map[string]string{}
	for _, p := range touched {
		if pxiSessOwner(rec, p) >= 0 {
			continue
		}
		dir := filepath.Dir(p)
		root, seen := lookups[dir]
		if !seen && len(lookups) < pxiSessMaxLookups {
			root = pxiSessRootOf(ctx, dir)
			lookups[dir] = root
		}
		if root == "" {
			outside = append(outside, p)
			continue
		}
		if added, _ := pxiSessAdd(ctx, &rec, root, "head"); added {
			dirty = true
		}
	}
	if dirty {
		if err := pxiSessSave(rec); err != nil {
			unlock()
			return "pxi: " + err.Error()
		}
	}
	unlock()

	var lines []string
	q := url.Values{"id": {id}}
	for i, r := range rec.Repos {
		ch, err := pxiSessChanges(ctx, rec, r, touched)
		name := filepath.Base(r.Root)
		switch {
		case err != nil:
			lines = append(lines, fmt.Sprintf("- %s: %v", name, err))
		case len(ch.files) == 0:
			if ch.others > 0 {
				lines = append(lines, fmt.Sprintf("- %s: no changes by this session (%d changed by something else, left out)", name, ch.others))
			}
		default:
			q.Add("repo", strconv.Itoa(i))
			lines = append(lines, fmt.Sprintf("- %s: %s changed %s (%s)", name, pxiSessCount(len(ch.files)), pxiSessSinceText(r), r.Root))
		}
	}
	if len(outside) > 0 {
		sort.Strings(outside)
		more := ""
		if len(outside) > 5 {
			outside, more = outside[:5], fmt.Sprintf(" and %d more", len(outside)-5)
		}
		lines = append(lines, "- not in a git repository, so not shown: "+strings.Join(outside, ", ")+more)
	}
	opened := len(q["repo"])
	if opened == 0 {
		head := "pxi: this session has not changed any files in a git repository yet."
		if len(rec.Repos) == 0 && len(outside) == 0 {
			head = "pxi: this session has not changed any files yet, and it runs outside a git repository."
		}
		return strings.Join(append([]string{head}, lines...), "\n")
	}
	link := "pxi://session?" + q.Encode()
	if out, err := exec.CommandContext(ctx, "open", link).CombinedOutput(); err != nil {
		return "pxi: could not open pxi (" + strings.TrimSpace(string(out)) + "). Install the Mac app: curl -fsSL https://raw.githubusercontent.com/snehal96/pxi/master/macos/get.sh | bash"
	}
	head := "Opened this session's changes in pxi:"
	if opened > 1 {
		head = fmt.Sprintf("Opened this session's changes in pxi, one window tab per repository (%d):", opened)
	}
	return strings.Join(append([]string{head}, lines...), "\n")
}

func pxiSessCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return strconv.Itoa(n) + " files"
}

func pxiSessSinceText(r pxiSessRepo) string {
	switch r.Since {
	case "head":
		return "since the last commit"
	case "edit":
		return "since its first edit there"
	}
	return "since the session started"
}

// pxiSessOwner is the index of the recorded repository holding path (the
// deepest, for nested repositories), or -1.
func pxiSessOwner(rec pxiSessRecord, path string) int {
	best := -1
	for i, r := range rec.Repos {
		if _, ok := pxiSessRel(path, r.Root); ok && (best < 0 || len(r.Root) > len(rec.Repos[best].Root)) {
			best = i
		}
	}
	return best
}

// pxiSessRel is path relative to root, slash-separated, if it is under root.
func pxiSessRel(path, root string) (string, bool) {
	prefix := root + string(filepath.Separator)
	if !strings.HasPrefix(path, prefix) {
		path = evalPath(path) // /tmp vs /private/tmp; deleted files keep the plain path
	}
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	return filepath.ToSlash(path[len(prefix):]), true
}

// ---------------------------------------------------------------- transcript

// pxiSessTouched lists the absolute paths the session's file tools wrote, from
// its transcript and its subagents' transcripts.
func pxiSessTouched(transcript string) []string {
	var out []string
	if transcript == "" {
		return out
	}
	seen := map[string]bool{}
	files := []string{transcript}
	sub, _ := filepath.Glob(filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "subagents", "*.jsonl"))
	files = append(files, sub...)
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		r := bufio.NewReaderSize(io.LimitReader(f, pxiSessMaxScan), 64<<10)
		for len(out) < pxiSessMaxFiles {
			line, err := r.ReadBytes('\n')
			if bytes.Contains(line, []byte(`"tool_use"`)) && (bytes.Contains(line, []byte(`"file_path"`)) || bytes.Contains(line, []byte(`"notebook_path"`))) {
				var e pxiClaudeEntry
				if json.Unmarshal(line, &e) == nil && e.Type == "assistant" {
					_, blocks := pxiClaudeBlocks(e.Message.Content)
					for _, b := range blocks {
						if b.Type != "tool_use" {
							continue
						}
						switch b.Name {
						case "Edit", "MultiEdit", "Write", "NotebookEdit":
						default:
							continue
						}
						var in struct {
							Path     string `json:"file_path"`
							Notebook string `json:"notebook_path"`
						}
						if json.Unmarshal(b.Input, &in) != nil {
							continue
						}
						if in.Path == "" {
							in.Path = in.Notebook
						}
						if !filepath.IsAbs(in.Path) {
							continue
						}
						abs := filepath.Clean(in.Path)
						if !seen[abs] {
							seen[abs] = true
							out = append(out, abs)
						}
					}
				}
			}
			if err != nil {
				break
			}
		}
		f.Close()
	}
	return out
}

// ---------------------------------------------------------------- changes

type pxiSessFile struct {
	Path   string `json:"path"`
	Status string `json:"status"` // A, M or D
}

type pxiSessChange struct {
	now    string // the working tree now
	files  []pxiSessFile
	others int // changed, but not by the session's file tools
}

// pxiSessChanges diffs repository r from its snapshot to now. The session's
// own files when its transcript names any (anywhere); else everything that
// changed (shell commands leave no file names).
func pxiSessChanges(ctx context.Context, rec pxiSessRecord, r pxiSessRepo, touched []string) (pxiSessChange, error) {
	var c pxiSessChange
	if _, err := pxiGit(ctx, r.Root, "cat-file", "-e", r.Tree); err != nil {
		return c, errors.New("the snapshot of this repository is gone (git removed it)")
	}
	now, err := pxiSnapshotTree(ctx, r.Root)
	if err != nil {
		return c, errors.New("could not snapshot the working tree: " + err.Error())
	}
	c.now = now
	if now == r.Tree {
		return c, nil
	}
	out, err := pxiGit(ctx, r.Root, "diff-tree", "-r", "--no-renames", "--name-status", "-z", r.Tree, now)
	if err != nil {
		return c, err
	}
	var changed []pxiSessFile
	parts := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		st := parts[i]
		if st != "A" && st != "D" {
			st = "M"
		}
		changed = append(changed, pxiSessFile{Path: parts[i+1], Status: st})
	}
	if len(touched) == 0 {
		c.files = changed
		return c, nil
	}
	mine := map[string]bool{}
	for _, p := range touched {
		if pxiSessOwner(rec, p) >= 0 && rec.Repos[pxiSessOwner(rec, p)].Root == r.Root {
			if rel, ok := pxiSessRel(p, r.Root); ok {
				mine[rel] = true
			}
		}
	}
	for _, f := range changed {
		if mine[f.Path] {
			c.files = append(c.files, f)
		}
	}
	c.others = len(changed) - len(c.files)
	return c, nil
}

// ---------------------------------------------------------------- HTTP

// handlePxiSession: GET ?id=<session> -> the session's changes in this
// workspace's repository: base (its snapshot) and ref (now) trees for
// /api/diff, and the files the session changed.
func (s *Server) handlePxiSession(w http.ResponseWriter, r *http.Request) {
	rec, err := pxiSessLoad(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, http.StatusNotFound, err.Error())
		return
	}
	root := evalPath(s.ix.Root())
	i, ok := rec.repo(root)
	if !ok {
		fail(w, http.StatusBadRequest, "this session has not changed files in "+root)
		return
	}
	repo := rec.Repos[i]
	ctx, cancel := pxiCtx(r, 60*time.Second)
	defer cancel()
	c, err := pxiSessChanges(ctx, rec, repo, pxiAgentTouched(rec.Agent, rec.Transcript))
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := map[string]any{"id": rec.ID, "agent": pxiAgentLabel(rec.Agent), "base": repo.Tree, "ref": c.now, "since": repo.Since, "at": repo.At, "others": c.others}
	if t := pxiAgentTitle(rec.Agent, rec.Transcript); t != "" {
		resp["title"] = t
	}
	files := c.files
	if files == nil {
		files = []pxiSessFile{}
	}
	if len(files) > pxiSessMaxFiles {
		files = files[:pxiSessMaxFiles]
		resp["truncated"] = true
	}
	resp["files"] = files
	writeJSON(w, resp)
}
