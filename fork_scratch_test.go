//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPxiScratchNotes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, _, _ := wtRepo(t)
	h := hostGuard(wtServer(t, root))
	const host = "127.0.0.1:7777"
	do := func(method, target, body string, local bool) *httptest.ResponseRecorder {
		t.Helper()
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, target, strings.NewReader(body))
		} else {
			r = httptest.NewRequest(method, target, nil)
		}
		r.Host = host
		r.Header.Set("Origin", "http://"+host)
		if local {
			r.RemoteAddr = "127.0.0.1:5555"
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	// ⌘N: a new empty note, numbered.
	var made struct{ Path string }
	rec := do("POST", "/api/pxi/scratch", `{"action":"new"}`, true)
	json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 200 || made.Path != "@scratch/Untitled-1.txt" {
		t.Fatalf("new: %d %s", rec.Code, rec.Body)
	}
	rec = do("POST", "/api/pxi/scratch", `{"action":"new"}`, true)
	json.Unmarshal(rec.Body.Bytes(), &made)
	if made.Path != "@scratch/Untitled-2.txt" {
		t.Fatalf("second new: %s", rec.Body)
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".pxi", "scratch")
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("scratch dir: %v %v", st, err)
	}

	// Save, read back through /api/file and /api/raw; nothing lands in the repo.
	if rec := do("POST", "/api/file/save", `{"path":"@scratch/Untitled-1.txt","content":"# shopping\nmilk\n"}`, true); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	rec = do("GET", "/api/file?path=@scratch/Untitled-1.txt", "", true)
	var f struct {
		Path  string
		Total int
		Lines []string
	}
	json.Unmarshal(rec.Body.Bytes(), &f)
	if rec.Code != 200 || f.Path != "@scratch/Untitled-1.txt" || f.Total < 2 {
		t.Fatalf("file: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/raw?path=@scratch/Untitled-1.txt", "", true); rec.Body.String() != "# shopping\nmilk\n" {
		t.Fatalf("raw: %q", rec.Body)
	}
	if _, err := os.Stat(filepath.Join(root, "@scratch")); err == nil {
		t.Fatal("a note was written into the workspace")
	}

	// The list leads with the newest note and its first line.
	rec = do("GET", "/api/pxi/scratch", "", true)
	var l struct{ Notes []pxiScratchNote }
	json.Unmarshal(rec.Body.Bytes(), &l)
	if len(l.Notes) != 2 || l.Notes[0].Name != "Untitled-1.txt" || l.Notes[0].Title != "shopping" {
		t.Fatalf("list: %s", rec.Body)
	}

	// drop removes an empty note only.
	do("POST", "/api/pxi/scratch", `{"action":"drop","path":"@scratch/Untitled-1.txt"}`, true)
	do("POST", "/api/pxi/scratch", `{"action":"drop","path":"@scratch/Untitled-2.txt"}`, true)
	if _, err := os.Stat(filepath.Join(dir, "Untitled-1.txt")); err != nil {
		t.Fatal("drop deleted a note with text in it")
	}
	if _, err := os.Stat(filepath.Join(dir, "Untitled-2.txt")); err == nil {
		t.Fatal("drop kept an empty note")
	}

	// Names that leave the folder, and symlinks, are refused.
	os.Symlink(filepath.Join(root, "README.md"), filepath.Join(dir, "link.txt"))
	for _, p := range []string{"@scratch/../x", "@scratch/a/b.txt", "@scratch/..", "@scratch/.hidden", "@scratch/link.txt", "@scratch/"} {
		body, _ := json.Marshal(map[string]string{"path": p, "content": "x"})
		if rec := do("POST", "/api/file/save", string(body), true); rec.Code != 400 {
			t.Errorf("save %s: %d", p, rec.Code)
		}
		if rec := do("GET", "/api/file?path="+p, "", true); rec.Code != 400 {
			t.Errorf("read %s: %d", p, rec.Code)
		}
	}

	// Only this Mac: a request from another machine gets nothing.
	for _, c := range []struct{ m, u, b string }{
		{"GET", "/api/pxi/scratch", ""},
		{"GET", "/api/file?path=@scratch/Untitled-1.txt", ""},
		{"GET", "/api/raw?path=@scratch/Untitled-1.txt", ""},
		{"POST", "/api/file/save", `{"path":"@scratch/Untitled-1.txt","content":"x"}`},
	} {
		if rec := do(c.m, c.u, c.b, false); rec.Code != 403 {
			t.Errorf("remote %s %s: %d", c.m, c.u, rec.Code)
		}
	}
	// A save without pxi's Origin is refused (localPost).
	r := httptest.NewRequest("POST", "/api/file/save", strings.NewReader(`{"path":"@scratch/Untitled-1.txt","content":"x"}`))
	r.Host, r.RemoteAddr = host, "127.0.0.1:5555"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, r)
	if rr.Code != 403 {
		t.Errorf("no origin: %d", rr.Code)
	}
}
