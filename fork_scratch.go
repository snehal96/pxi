//go:build !windows

package main

// Scratch notes: ⌘N opens an empty "Untitled" tab for pasting text or jotting a
// note, with no name or folder to choose. Notes live in ~/.pxi/scratch, outside
// every repository, so git never sees them, and they are there after a restart.
// The page addresses one as "@scratch/<name>", the same way it addresses
// worktree ("@wt/") and SSH ("@ssh/") files. Reading and saving one go through
// the usual file endpoints (hooks in server.go); this file adds the folder,
// name checks, and /api/pxi/scratch to list, create and drop empty notes.
// Notes are only for this Mac: every scratch request must come from loopback.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"px0/internal/render"
	"px0/internal/table"
)

const (
	pxiScratchPrefix = "@scratch/"
	pxiScratchMax    = 200 // notes listed; older ones stay on disk
	pxiScratchBytes  = 4 << 20
)

// A note's name: letters, digits, space, dot, dash, underscore; no path.
var pxiScratchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,79}$`)

func pxiIsScratchPath(p string) bool {
	return strings.HasPrefix(strings.TrimPrefix(p, "/"), pxiScratchPrefix)
}

func pxiScratchDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".pxi", "scratch")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// pxiScratchResolve maps "@scratch/<name>" to its file. A symlink is refused,
// so a note can never point at another file.
func pxiScratchResolve(p string) (abs, virt string, ok bool) {
	name := strings.TrimPrefix(strings.TrimPrefix(p, "/"), pxiScratchPrefix)
	if !pxiScratchName.MatchString(name) || strings.Contains(name, "..") {
		return "", "", false
	}
	dir, err := pxiScratchDir()
	if err != nil {
		return "", "", false
	}
	abs = filepath.Join(dir, name)
	if st, err := os.Lstat(abs); err == nil && !st.Mode().IsRegular() {
		return "", "", false
	}
	return abs, pxiScratchPrefix + name, true
}

func pxiScratchLocal(w http.ResponseWriter, r *http.Request) bool {
	if !isLoopbackHost(r.RemoteAddr) || !isLoopbackHost(r.Host) {
		fail(w, http.StatusForbidden, "scratch notes are only available on this Mac")
		return false
	}
	return true
}

// handlePxiScratchFile answers /api/file for a note: its lines, no git, no LSP.
func (s *Server) handlePxiScratchFile(w http.ResponseWriter, r *http.Request) {
	if !pxiScratchLocal(w, r) {
		return
	}
	q := r.URL.Query()
	abs, virt, ok := pxiScratchResolve(q.Get("path"))
	if !ok {
		fail(w, 400, "bad path")
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		fail(w, 404, "note not found")
		return
	}
	d, err := render.Open(abs, virt)
	if err != nil {
		fail(w, 415, err.Error())
		return
	}
	start, _ := strconv.Atoi(q.Get("start"))
	count, _ := strconv.Atoi(q.Get("count"))
	if count <= 0 {
		count = render.ChunkLines
	}
	start = max(0, min(start, d.Total))
	lines, exact := d.Lines(start, start+count)
	_, coming := d.Exact()
	resp := map[string]any{
		"path": virt, "lang": d.Lang, "total": d.Total, "maxCols": d.MaxCols,
		"start": start, "lines": lines, "size": st.Size(), "mtime": strconv.FormatInt(st.ModTime().UnixNano(), 10),
		"exact": exact, "refine": !exact && coming,
		"markdown": render.IsMarkdown(virt), "table": table.IsTable(virt),
		"diffAvailable": false, "scratch": true,
	}
	if q.Get("raw") == "1" {
		raw := make([]string, len(lines))
		for i := range lines {
			raw[i] = d.Raw(start + i + 1)
		}
		resp["raw"] = raw
	}
	writeJSON(w, resp)
}

// handlePxiScratchRaw answers /api/raw for a note (edit mode loads it this way).
func handlePxiScratchRaw(w http.ResponseWriter, r *http.Request) {
	if !pxiScratchLocal(w, r) {
		return
	}
	abs, virt, ok := pxiScratchResolve(r.URL.Query().Get("path"))
	if !ok {
		fail(w, 400, "bad path")
		return
	}
	setRawHeaders(w, virt)
	http.ServeFile(w, r, abs)
}

// pxiScratchSave writes a note for /api/file/save (localPost already checked).
func pxiScratchSave(w http.ResponseWriter, r *http.Request, req fileSaveRequest) {
	if !pxiScratchLocal(w, r) {
		return
	}
	abs, virt, ok := pxiScratchResolve(req.Path)
	if !ok {
		fail(w, http.StatusBadRequest, "bad path")
		return
	}
	if len(req.Content) > pxiScratchBytes {
		fail(w, http.StatusRequestEntityTooLarge, "a scratch note holds up to 4 MB")
		return
	}
	if err := pxiScratchWrite(abs, req.Content); err != nil {
		fail(w, http.StatusInternalServerError, "failed to save note: "+err.Error())
		return
	}
	render.Evict(abs)
	writeJSON(w, map[string]any{"ok": true, "path": virt, "size": len(req.Content)})
}

// pxiScratchWrite replaces the file through a temp file and a rename, so a
// crash never leaves half a note, and never follows a symlink.
func pxiScratchWrite(abs, content string) error {
	f, err := os.CreateTemp(filepath.Dir(abs), ".note-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err = f.WriteString(content); err == nil {
		err = f.Close()
	} else {
		f.Close()
	}
	if err == nil {
		err = os.Rename(tmp, abs)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

type pxiScratchNote struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Title string `json:"title"` // the first non-empty line, cut short
	Mtime int64  `json:"mtime"`
	Size  int64  `json:"size"`
}

// pxiScratchList returns the newest notes first. Empty notes left more than ten
// minutes are removed on the way, so ⌘N never piles up blank files.
func pxiScratchList() ([]pxiScratchNote, error) {
	dir, err := pxiScratchDir()
	if err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []pxiScratchNote
	for _, e := range ents {
		name := e.Name()
		if !e.Type().IsRegular() || !pxiScratchName.MatchString(name) || strings.HasPrefix(name, ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.Size() == 0 && time.Since(info.ModTime()) > 10*time.Minute {
			os.Remove(filepath.Join(dir, name))
			continue
		}
		out = append(out, pxiScratchNote{Path: pxiScratchPrefix + name, Name: name, Mtime: info.ModTime().UnixMilli(), Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mtime > out[j].Mtime })
	if len(out) > pxiScratchMax {
		out = out[:pxiScratchMax]
	}
	for i := range out {
		out[i].Title = pxiScratchTitle(filepath.Join(dir, out[i].Name))
	}
	return out, nil
}

func pxiScratchTitle(abs string) string {
	f, err := os.Open(abs)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := io.ReadFull(f, buf)
	for _, line := range strings.Split(string(buf[:n]), "\n") {
		if line = strings.TrimSpace(strings.TrimLeft(line, "# ")); line != "" {
			if r := []rune(line); len(r) > 60 {
				line = string(r[:60]) + "…"
			}
			return line
		}
	}
	return ""
}

// pxiScratchNew creates the next free "Untitled-<n>.txt", empty.
func pxiScratchNew() (string, error) {
	dir, err := pxiScratchDir()
	if err != nil {
		return "", err
	}
	for n := 1; n <= 10000; n++ {
		name := fmt.Sprintf("Untitled-%d.txt", n)
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		f.Close()
		return pxiScratchPrefix + name, nil
	}
	return "", errors.New("too many notes")
}

// pxiScratchNameFor turns a title someone typed into a note's file name:
// characters a name cannot hold become "-", and ".txt" is added when the title
// names no extension. "" when nothing usable is left.
func pxiScratchNameFor(title string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(title) {
		switch {
		case r < 128 && (r == ' ' || r == '.' || r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'):
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	name := strings.Trim(b.String(), " .-_")
	for strings.Contains(name, "..") {
		name = strings.ReplaceAll(name, "..", ".")
	}
	if len(name) > 72 {
		name = strings.TrimRight(name[:72], " .-_")
	}
	if name == "" {
		return ""
	}
	if filepath.Ext(name) == "" {
		name += ".txt"
	}
	if !pxiScratchName.MatchString(name) {
		return ""
	}
	return name
}

// pxiScratchRename gives a note a title: its file is renamed, never over
// another note.
func pxiScratchRename(path, title string) (string, int, error) {
	abs, virt, ok := pxiScratchResolve(path)
	name := pxiScratchNameFor(title)
	if !ok || name == "" {
		return "", http.StatusBadRequest, errors.New("use letters, digits, spaces, dots, dashes or underscores")
	}
	to := filepath.Join(filepath.Dir(abs), name)
	if to == abs {
		return virt, 0, nil
	}
	if strings.EqualFold(to, abs) { // only the case changed (case-insensitive disk)
		if err := os.Rename(abs, to); err != nil {
			return "", http.StatusInternalServerError, err
		}
	} else {
		if err := os.Link(abs, to); err != nil {
			if errors.Is(err, os.ErrExist) {
				return "", http.StatusConflict, errors.New("a note called " + name + " already exists")
			}
			return "", http.StatusInternalServerError, err
		}
		os.Remove(abs)
	}
	render.Evict(abs)
	return pxiScratchPrefix + name, 0, nil
}

// pxiScratchSaveAs writes a note to a new file in the workspace and deletes
// the note. This is the browser's ⌘S; the Mac app uses its own Save panel
// (macos/Sources/NoteSave.swift). It never replaces a file.
func (s *Server) pxiScratchSaveAs(path, dest string) (string, int, error) {
	abs, _, ok := pxiScratchResolve(path)
	if !ok {
		return "", http.StatusBadRequest, errors.New("bad note")
	}
	to, rel, ok := s.safePath(dest)
	if !ok || rel == "" || isGitInternalPath(rel) {
		return "", http.StatusBadRequest, errors.New("choose a path inside this workspace")
	}
	if st, err := os.Stat(filepath.Dir(to)); err != nil || !st.IsDir() {
		return "", http.StatusBadRequest, errors.New("folder " + filepath.ToSlash(filepath.Dir(rel)) + " does not exist")
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", http.StatusNotFound, errors.New("note not found")
	}
	f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return "", http.StatusConflict, errors.New(rel + " already exists")
	}
	if err != nil {
		return "", http.StatusInternalServerError, err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(to)
		return "", http.StatusInternalServerError, err
	}
	os.Remove(abs)
	render.Evict(abs)
	s.ix.TouchPath(rel)
	return rel, 0, nil
}

// pxiScratchTrash deletes a note by moving it to the macOS Trash (~/.Trash),
// so it can be put back from there; an empty note is simply removed. Where
// there is no Trash folder the note is removed.
func pxiScratchTrash(path string) (string, error) {
	abs, _, ok := pxiScratchResolve(path)
	if !ok {
		return "", errors.New("bad note")
	}
	st, err := os.Lstat(abs)
	if err != nil {
		return "", errors.New("note not found")
	}
	render.Evict(abs)
	home, _ := os.UserHomeDir()
	trash := filepath.Join(home, ".Trash")
	if st.Size() > 0 {
		if ts, err := os.Stat(trash); err == nil && ts.IsDir() {
			name := filepath.Base(abs)
			ext := filepath.Ext(name)
			for n := 1; n <= 1000; n++ {
				to := filepath.Join(trash, name)
				if n > 1 {
					to = filepath.Join(trash, fmt.Sprintf("%s %d%s", strings.TrimSuffix(name, ext), n, ext))
				}
				if _, err := os.Lstat(to); err == nil {
					continue
				}
				if err := os.Rename(abs, to); err == nil {
					return "trash", nil
				}
				break
			}
		}
	}
	if err := os.Remove(abs); err != nil {
		return "", err
	}
	return "removed", nil
}

// handlePxiScratch: GET lists notes; POST {"action":"new"} creates one,
// {"action":"drop","path"} removes a note only if it is empty (closing an
// untouched ⌘N tab), {"action":"rename","path","title"} gives it a title, and
// {"action":"saveas","path","dest"} moves it into the workspace, and
// {"action":"delete","path"} moves it to the Trash (the Notes pane's Delete). Nothing here
// deletes a note's text except saving it somewhere else first.
func (s *Server) handlePxiScratch(w http.ResponseWriter, r *http.Request) {
	if !pxiScratchLocal(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		notes, err := pxiScratchList()
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		if notes == nil {
			notes = []pxiScratchNote{}
		}
		writeJSON(w, map[string]any{"notes": notes})
		return
	}
	if !localPost(w, r) {
		return
	}
	var b struct{ Action, Path, Title, Dest string }
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b); err != nil {
		fail(w, http.StatusBadRequest, "invalid json")
		return
	}
	switch b.Action {
	case "new":
		p, err := pxiScratchNew()
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, map[string]any{"path": p})
	case "drop":
		abs, _, ok := pxiScratchResolve(b.Path)
		if !ok {
			fail(w, http.StatusBadRequest, "bad path")
			return
		}
		if st, err := os.Lstat(abs); err == nil && st.Mode().IsRegular() && st.Size() == 0 {
			os.Remove(abs)
			render.Evict(abs)
		}
		writeJSON(w, map[string]any{"ok": true})
	case "rename":
		p, code, err := pxiScratchRename(b.Path, b.Title)
		if err != nil {
			fail(w, code, err.Error())
			return
		}
		writeJSON(w, map[string]any{"path": p})
	case "delete":
		where, err := pxiScratchTrash(b.Path)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "where": where})
	case "saveas":
		rel, code, err := s.pxiScratchSaveAs(b.Path, b.Dest)
		if err != nil {
			fail(w, code, err.Error())
			return
		}
		writeJSON(w, map[string]any{"path": rel})
	default:
		fail(w, http.StatusBadRequest, "unknown action")
	}
}
