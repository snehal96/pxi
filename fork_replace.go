package main

// Replace in the search view, like VS Code's: one line, one file, or every
// file the search found. The search runs again on the server with the same
// options and scope, so only what the user saw is changed; files the page
// has unsaved edits in are skipped. In regex mode the replacement may use
// $1 / ${name}; otherwise it is inserted literally. Files are rewritten in
// place (same inode and mode), never through a symlink, never outside the
// workspace.

import (
	"bytes"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"px0/internal/render"
)

const pxiReplaceMaxFiles = 5000

func pxiReplaceRegexp(o SearchOpts) (*regexp.Regexp, error) {
	pat := o.Query
	if !o.Regex {
		pat = regexp.QuoteMeta(pat)
	}
	if o.Word {
		pat = `\b(?:` + pat + `)\b`
	}
	if !o.Case {
		pat = "(?i)" + pat
	}
	return regexp.Compile("(?m)" + pat)
}

// pxiReplaceIn replaces the matches in data, only on line (1-based) when line
// > 0, and returns the new content and how many were replaced.
func pxiReplaceIn(data []byte, re *regexp.Regexp, repl string, literal bool, line int) ([]byte, int) {
	start, end := 0, len(data)
	if line > 0 {
		n := 1
		for start < len(data) && n < line {
			i := bytes.IndexByte(data[start:], '\n')
			if i < 0 {
				return data, 0
			}
			start += i + 1
			n++
		}
		if n != line {
			return data, 0
		}
		if i := bytes.IndexByte(data[start:], '\n'); i >= 0 {
			end = start + i
		}
	}
	seg := data[start:end]
	count := len(re.FindAllIndex(seg, -1))
	if count == 0 {
		return data, 0
	}
	var out []byte
	if literal {
		out = re.ReplaceAllLiteral(seg, []byte(repl))
	} else {
		out = re.ReplaceAll(seg, []byte(repl))
	}
	res := make([]byte, 0, len(data)-len(seg)+len(out))
	res = append(res, data[:start]...)
	res = append(res, out...)
	res = append(res, data[end:]...)
	return res, count
}

func (s *Server) handlePxiReplace(w http.ResponseWriter, r *http.Request) {
	if !localPost(w, r) {
		return
	}
	var b struct {
		Q        string   `json:"q"`
		Re       bool     `json:"re"`
		Case     bool     `json:"case"`
		Word     bool     `json:"word"`
		Glob     string   `json:"glob"`
		Include  string   `json:"include"`
		Exclude  string   `json:"exclude"`
		NoIgnore bool     `json:"noignore"`
		Replace  string   `json:"replace"`
		Path     string   `json:"path"` // only this file
		Line     int      `json:"line"` // only this line of Path
		Skip     []string `json:"skip"` // files with unsaved edits in the page
	}
	if !pxiReadBody(w, r, &b) {
		return
	}
	if b.Q == "" {
		fail(w, http.StatusBadRequest, "nothing to replace")
		return
	}
	opts := SearchOpts{Query: b.Q, Regex: b.Re, Case: b.Case, Word: b.Word, Glob: b.Glob,
		MaxFiles: pxiReplaceMaxFiles, MaxPerFil: 1}
	q := url.Values{"include": {b.Include}, "exclude": {b.Exclude}}
	if b.NoIgnore {
		q.Set("noignore", "1")
	}
	pxiSearchScope(s.ix, q, &opts)
	re, err := pxiReplaceRegexp(opts)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := pxiCtx(r, 60*time.Second)
	defer cancel()
	found, _, err := SearchContext(ctx, s.ix, opts)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	skip := map[string]bool{}
	for _, p := range b.Skip {
		skip[p] = true
	}
	files, total := 0, 0
	var skipped, failed []string
	for _, f := range found {
		if b.Path != "" && f.Path != b.Path {
			continue
		}
		if skip[f.Path] {
			skipped = append(skipped, f.Path)
			continue
		}
		abs, rel, ok := s.resolvePath(f.Path)
		if !ok {
			continue
		}
		fi, err := os.Lstat(abs)
		if err != nil || !fi.Mode().IsRegular() {
			failed = append(failed, f.Path)
			continue
		}
		data, err := os.ReadFile(abs)
		if err != nil || render.IsBinary(data) {
			failed = append(failed, f.Path)
			continue
		}
		line := 0
		if b.Path != "" {
			line = b.Line
		}
		out, n := pxiReplaceIn(data, re, b.Replace, !b.Re, line)
		if n == 0 {
			continue
		}
		if err := os.WriteFile(abs, out, fi.Mode().Perm()); err != nil {
			failed = append(failed, f.Path)
			continue
		}
		s.ix.TouchPath(filepath.ToSlash(rel))
		files++
		total += n
	}
	if files > 0 && s.gitWatcher != nil {
		s.gitWatcher.Trigger()
	}
	writeJSON(w, map[string]any{
		"files": files, "replaced": total, "skipped": skipped, "failed": failed,
		"message": strconv.Itoa(total) + " replaced in " + strconv.Itoa(files) + " file(s)",
	})
}
