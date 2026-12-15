package main

// pxi 3-way merge view (web/src/pxi-merge.js, web/pxi/merge.js). The view
// reads a conflicted file's markers itself; this gives it the common ancestor
// of each conflict when git wrote the markers without one (the default
// conflictStyle). It merges the index's three versions of the file again, in
// memory, with diff3 markers; the view takes the base text of each conflict
// from there. Nothing in the repository is written.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const pxiMergeMax = 4 << 20 // larger files show their markers without a base

func (s *Server) handlePxiMergeBase(w http.ResponseWriter, r *http.Request) {
	_, rel, ok := s.safePath(r.URL.Query().Get("path"))
	if !ok || rel == "" {
		fail(w, http.StatusBadRequest, "bad path")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	root := s.ix.Root()
	// :n:./path is stage n of the file, with the path relative to the workspace.
	stage := func(n string) ([]byte, bool) {
		out, err := pxiGitBytes(ctx, root, "show", ":"+n+":./"+filepath.ToSlash(rel))
		return out, err == nil
	}
	ours, ok2 := stage("2")
	theirs, ok3 := stage("3")
	if !ok2 || !ok3 {
		fail(w, http.StatusNotFound, "not a file with conflicts on both sides")
		return
	}
	base, _ := stage("1") // none when both sides added the file
	if len(ours)+len(theirs)+len(base) > pxiMergeMax {
		fail(w, http.StatusRequestEntityTooLarge, "file too large")
		return
	}
	dir, err := os.MkdirTemp("", "pxi-merge-")
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer os.RemoveAll(dir)
	files := []string{filepath.Join(dir, "current"), filepath.Join(dir, "base"), filepath.Join(dir, "incoming")}
	for i, b := range [][]byte{ours, base, theirs} {
		if err := os.WriteFile(files[i], b, 0o600); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	// merge-file exits with the number of conflicts; only a failure to run is an error.
	out, err := pxiGitBytes(ctx, root, "merge-file", "-p", "--diff3",
		"-L", "current", "-L", "base", "-L", "incoming", files[0], files[1], files[2])
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() < 128) {
		fail(w, http.StatusBadGateway, "git merge-file: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"diff3": string(out)})
}

// pxiGitBytes runs git in root and returns its standard output unchanged.
func pxiGitBytes(ctx context.Context, root string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.Bytes(), err
}
