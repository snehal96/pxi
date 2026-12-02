package main

// Claude session review: "what did this Claude Code session change?", in one
// click from the session itself.
//
// The pxi plugin for Claude Code (claude-plugin/) runs `pxi --claude-session
// start` when a session starts. That snapshots the working tree as a git tree
// (pxiSnapshotTree, the same throwaway-index trick as the review checkpoint)
// and writes one small record, ~/.pxi/claude-sessions/<id>.json. The plugin's
// /pxi:review command runs `pxi --claude-session open <id>`, which opens
// pxi://session?id=<id>; the Mac app reads the record to find the folder and
// shows the session's changes: the files the session's Edit/Write tools
// touched (from its transcript), diffed from the start snapshot to now.
//
// The link carries only the id. The folder comes from the record, which only
// a local process can write, so a web page cannot make pxi open an arbitrary
// folder. Nothing runs or is kept in memory until a session is opened; records
// are capped (pxiSessMaxRecords) and the snapshot is an unreferenced git tree
// that git's own gc removes after its usual grace period.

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
	"strings"
	"time"
)

const (
	pxiSessMaxRecords = 300  // newest records kept in ~/.pxi/claude-sessions
	pxiSessMaxFiles   = 2000 // changed files sent to the page
	pxiSessMaxScan    = 256 << 20
)

type pxiSessRecord struct {
	ID         string `json:"id"`
	Root       string `json:"root"`  // git top level of the session's folder
	Cwd        string `json:"cwd"`   // where the session runs
	Tree       string `json:"tree"`  // working tree when the session started
	Since      string `json:"since"` // "start", or "head" when recorded late (plugin installed mid-session)
	At         string `json:"at"`
	Transcript string `json:"transcript,omitempty"`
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
	if err := json.Unmarshal(b, &rec); err != nil || rec.ID != id || !validSHA(rec.Tree) {
		return rec, errors.New("the record of this session is damaged")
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

// pxiSessRecordNew snapshots cwd's repository for session id. fromHead takes
// the last commit instead of the disk: for a session that started before the
// plugin was installed, whose start can no longer be seen.
func pxiSessRecordNew(ctx context.Context, id, cwd, transcript string, fromHead bool) (pxiSessRecord, error) {
	rec := pxiSessRecord{ID: id, Cwd: cwd, At: time.Now().Format(time.RFC3339), Since: "start", Transcript: transcript}
	top, err := pxiGit(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return rec, errors.New("not in a git repository")
	}
	rec.Root = evalPath(strings.TrimSpace(top))
	if fromHead {
		rec.Since = "head"
		out, err := pxiGit(ctx, rec.Root, "rev-parse", "HEAD^{tree}")
		if err != nil {
			return rec, errors.New("the repository has no commits yet")
		}
		rec.Tree = strings.TrimSpace(out)
	} else if rec.Tree, err = pxiSnapshotTree(ctx, rec.Root); err != nil {
		return rec, err
	}
	return rec, nil
}

// ---------------------------------------------------------------- command line (the plugin's hook and command)

// pxiSessionCLI runs `pxi --claude-session start|open`; false for any other
// command line. A flag, not a word: a pxi from before this feature rejects an
// unknown flag and exits, where it would take a word for a folder to serve.
func pxiSessionCLI(args []string) bool {
	if len(args) < 2 || (args[0] != "--claude-session" && args[0] != "-claude-session") {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch args[1] {
	case "start":
		// SessionStart hook: JSON on stdin. Never fails the session: errors go to stderr, exit 0.
		var in struct {
			SessionID      string `json:"session_id"`
			Cwd            string `json:"cwd"`
			TranscriptPath string `json:"transcript_path"`
		}
		if err := json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&in); err != nil || !pxiClaudeIDRe.MatchString(in.SessionID) {
			return true
		}
		if _, err := pxiSessLoad(in.SessionID); err == nil {
			return true // resumed, compacted: keep the start of the session
		}
		if rec, err := pxiSessRecordNew(ctx, in.SessionID, in.Cwd, in.TranscriptPath, false); err == nil {
			if err := pxiSessSave(rec); err != nil {
				fmt.Fprintln(os.Stderr, "pxi:", err)
			}
		}
	case "open":
		if len(args) < 3 || !pxiClaudeIDRe.MatchString(args[2]) {
			fmt.Println("pxi: no session id. Run this from the /pxi:review command.")
			return true
		}
		id := args[2]
		rec, err := pxiSessLoad(id)
		if err != nil {
			// Started before the plugin was installed: review since the last commit.
			cwd, _ := os.Getwd()
			if rec, err = pxiSessRecordNew(ctx, id, cwd, "", true); err == nil {
				err = pxiSessSave(rec)
			}
			if err != nil {
				fmt.Println("pxi:", err)
				return true
			}
		}
		link := "pxi://session?id=" + url.QueryEscape(id)
		if out, err := exec.CommandContext(ctx, "open", link).CombinedOutput(); err != nil {
			fmt.Println("pxi: could not open pxi (" + strings.TrimSpace(string(out)) + "). Install the Mac app: curl -fsSL https://raw.githubusercontent.com/snehal96/pxi/master/macos/get.sh | bash")
			return true
		}
		what := "since the session started"
		if rec.Since == "head" {
			what = "since the last commit (this session started before the pxi plugin was installed)"
		}
		fmt.Printf("Opened this session's changes in pxi (%s, %s).\n", rec.Root, what)
	default:
		fmt.Println("usage: pxi --claude-session start|open <session id>")
	}
	return true
}

// ---------------------------------------------------------------- transcript

// pxiSessTouched lists the files (relative to root) that the session's file
// tools wrote, from its transcript and its subagents' transcripts.
func pxiSessTouched(transcript, root string) map[string]bool {
	out := map[string]bool{}
	if transcript == "" {
		return out
	}
	files := []string{transcript}
	sub, _ := filepath.Glob(filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "subagents", "*.jsonl"))
	files = append(files, sub...)
	prefix := root + string(filepath.Separator)
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		r := bufio.NewReaderSize(io.LimitReader(f, pxiSessMaxScan), 64<<10)
		for len(out) < pxiSessMaxFiles {
			line, err := r.ReadBytes('\n')
			if bytes.Contains(line, []byte(`"tool_use"`)) && bytes.Contains(line, []byte(`"file_path"`)) {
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
							Path string `json:"file_path"`
						}
						if json.Unmarshal(b.Input, &in) != nil || !filepath.IsAbs(in.Path) {
							continue
						}
						abs := filepath.Clean(in.Path)
						if !strings.HasPrefix(abs, prefix) {
							abs = evalPath(abs) // /tmp vs /private/tmp; deleted files keep the plain path
						}
						if strings.HasPrefix(abs, prefix) {
							out[filepath.ToSlash(abs[len(prefix):])] = true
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

// ---------------------------------------------------------------- HTTP

type pxiSessFile struct {
	Path   string `json:"path"`
	Status string `json:"status"` // A, M or D
}

// handlePxiSession: GET ?id=<session> -> the session's changes in this
// workspace: base (start snapshot) and ref (now) trees for /api/diff, and the
// files the session changed.
func (s *Server) handlePxiSession(w http.ResponseWriter, r *http.Request) {
	rec, err := pxiSessLoad(r.URL.Query().Get("id"))
	if err != nil {
		fail(w, http.StatusNotFound, err.Error())
		return
	}
	root := evalPath(s.ix.Root())
	if rec.Root != root {
		fail(w, http.StatusBadRequest, "this session ran in "+rec.Root+", not in the folder open here")
		return
	}
	ctx, cancel := pxiCtx(r, 60*time.Second)
	defer cancel()
	if _, err := pxiGit(ctx, root, "cat-file", "-e", rec.Tree); err != nil {
		fail(w, http.StatusGone, "the snapshot from the start of this session is gone (git removed it)")
		return
	}
	now, err := pxiSnapshotTree(ctx, root)
	if err != nil {
		fail(w, http.StatusInternalServerError, "could not snapshot the working tree: "+err.Error())
		return
	}
	resp := map[string]any{"id": rec.ID, "base": rec.Tree, "ref": now, "since": rec.Since, "at": rec.At, "files": []pxiSessFile{}, "others": 0}
	if rec.Transcript != "" {
		resp["title"] = pxiClaudeTitle(rec.Transcript)
	}
	var changed []pxiSessFile
	if now != rec.Tree {
		out, err := pxiGit(ctx, root, "diff-tree", "-r", "--no-renames", "--name-status", "-z", rec.Tree, now)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		parts := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
		for i := 0; i+1 < len(parts); i += 2 {
			st := parts[i]
			if st != "A" && st != "D" {
				st = "M"
			}
			changed = append(changed, pxiSessFile{Path: parts[i+1], Status: st})
		}
	}
	// The session's own files when its transcript names any; else everything
	// that changed since it started (shell commands leave no file names).
	touched := pxiSessTouched(rec.Transcript, root)
	files := changed
	if len(touched) > 0 {
		files = files[:0:0]
		for _, f := range changed {
			if touched[f.Path] {
				files = append(files, f)
			}
		}
		resp["others"] = len(changed) - len(files)
	}
	if len(files) > pxiSessMaxFiles {
		files = files[:pxiSessMaxFiles]
		resp["truncated"] = true
	}
	resp["files"] = files
	writeJSON(w, resp)
}
