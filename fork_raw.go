package main

// pxi: /api/raw for files outside the main checkout. px0's select-all (⌘A) and
// pxi's copy of a selection scrolled out of view (web/pxi/copy.js) read the
// whole file here; without this a file opened from another worktree
// ("@wt/...") or an SSH remote ("@ssh/...") failed with "Could not read".
// Both stay read-only: this only serves the file, as /api/file shows it.

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// pxiRaw answers /api/raw for a worktree or SSH path; false: not one of those.
func (s *Server) pxiRaw(w http.ResponseWriter, r *http.Request) bool {
	p := r.URL.Query().Get("path")
	switch {
	case isWTPath(p):
		abs, virt, _, inner, ok := s.worktrees().resolve(p)
		if !ok || inner == "" {
			fail(w, 400, "bad path")
			return true
		}
		setRawHeaders(w, virt)
		http.ServeFile(w, r, abs)
		return true
	case pxiIsRemotePath(p):
		if !pxiRemoteLocal(w, r) {
			return true
		}
		id, inner, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(p, "/"), pxiRemotePrefix), "/")
		rem, ok := pxiRemoteByID(id)
		inner, okRel := pxiRemoteRel(inner)
		if !ok || !okRel || inner == "" {
			fail(w, 400, "bad path")
			return true
		}
		ctx, cancel := pxiCtx(r, 60*time.Second)
		defer cancel()
		out, err := pxiSSH(ctx, rem.Host, "head -c "+strconv.Itoa(pxiRemoteMaxBytes+1)+" -- "+pxiShQuote(rem.Path+"/"+inner))
		if err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return true
		}
		if len(out) > pxiRemoteMaxBytes {
			fail(w, 415, "file too large to read over SSH (over 2 MB)")
			return true
		}
		setRawHeaders(w, inner)
		w.Write(out)
		return true
	}
	return false
}
