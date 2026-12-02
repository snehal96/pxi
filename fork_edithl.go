package main

// Colours in edit mode. px0 edits in a plain <textarea>, so a file loses its
// syntax colours the moment you press ⌘E. The page (web/src/pxi-edhl.js) lays
// coloured text under a see-through textarea, and asks here for only the
// lines on screen plus some lines above them, so the lexer enters the window
// in the right state (inside a block comment, a string). The window is lexed
// with the same highlighter as the code view and dropped after the reply:
// nothing is cached on the server.

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"px0/internal/render"
)

const (
	pxiEditHLMaxBytes = 256 << 10 // text the page may send in one window
	pxiEditHLMaxLines = render.ChunkLines
)

func (s *Server) handlePxiEditHighlight(w http.ResponseWriter, r *http.Request) {
	if !localPost(w, r) {
		return
	}
	var b struct {
		Path string `json:"path"` // picks the language; never read from disk
		Text string `json:"text"` // the window: context lines, then wanted lines
		From int    `json:"from"` // first wanted line of the window, 0-based
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, pxiEditHLMaxBytes+4096)).Decode(&b); err != nil {
		fail(w, http.StatusBadRequest, "bad request")
		return
	}
	if len(b.Text) > pxiEditHLMaxBytes {
		fail(w, http.StatusRequestEntityTooLarge, "window too large")
		return
	}
	if strings.Count(b.Text, "\n")+1 > pxiEditHLMaxLines {
		fail(w, http.StatusRequestEntityTooLarge, "window too long")
		return
	}
	d := render.NewDoc(b.Text, b.Path)
	from := b.From
	if from < 0 || from > d.Total {
		from = 0
	}
	lines, _ := d.Lines(from, d.Total)
	writeJSON(w, map[string]any{"lang": d.Lang, "lines": lines})
}
