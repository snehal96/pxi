//go:build !windows

package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A note gets a title (its file is renamed, never over another note), and
// Save As moves it into the workspace: the file is written, the note deleted,
// an existing file or a path outside the workspace refused.
func TestPxiScratchTitleAndSaveAs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, _, _ := wtRepo(t)
	h := hostGuard(wtServer(t, root))
	post := func(body string) (int, string) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/pxi/scratch", strings.NewReader(body))
		r.Host = "127.0.0.1:7777"
		r.RemoteAddr = "127.0.0.1:5555"
		r.Header.Set("Origin", "http://127.0.0.1:7777")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var j struct{ Path, Error string }
		json.Unmarshal(rec.Body.Bytes(), &j)
		if j.Path == "" {
			return rec.Code, rec.Body.String()
		}
		return rec.Code, j.Path
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".pxi", "scratch")
	post(`{"action":"new"}`)
	post(`{"action":"new"}`)
	os.WriteFile(filepath.Join(dir, "Untitled-1.txt"), []byte("NDA page\nnext steps\n"), 0o600)

	if code, p := post(`{"action":"rename","path":"@scratch/Untitled-1.txt","title":"NDA plan: v2/draft"}`); code != 200 || p != "@scratch/NDA plan- v2-draft.txt" {
		t.Fatalf("rename: %d %s", code, p)
	}
	if _, err := os.Stat(filepath.Join(dir, "Untitled-1.txt")); err == nil {
		t.Fatal("old name still there")
	}
	if code, _ := post(`{"action":"rename","path":"@scratch/Untitled-2.txt","title":"NDA plan- v2-draft"}`); code != 409 {
		t.Fatalf("rename over another note: %d", code)
	}
	if code, p := post(`{"action":"rename","path":"@scratch/Untitled-2.txt","title":"todo.md"}`); code != 200 || p != "@scratch/todo.md" {
		t.Fatalf("rename keeps an extension: %d %s", code, p)
	}
	for _, bad := range []string{"", "///", "..", "日本"} {
		if code, _ := post(`{"action":"rename","path":"@scratch/todo.md","title":"` + bad + `"}`); code != 400 {
			t.Fatalf("title %q: %d", bad, code)
		}
	}

	note := "@scratch/NDA plan- v2-draft.txt"
	for _, bad := range []string{"../out.txt", "/etc/x.txt", ".git/x", "missing/dir/x.txt", "shared.go"} {
		if code, _ := post(`{"action":"saveas","path":"` + note + `","dest":"` + bad + `"}`); code == 200 {
			t.Fatalf("save as %q was allowed", bad)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "shared.go")); strings.Contains(string(b), "NDA") {
		t.Fatal("an existing file was replaced")
	}
	if code, p := post(`{"action":"saveas","path":"` + note + `","dest":"docs-nda.txt"}`); code != 200 || p != "docs-nda.txt" {
		t.Fatalf("save as: %d %s", code, p)
	}
	if b, err := os.ReadFile(filepath.Join(root, "docs-nda.txt")); err != nil || string(b) != "NDA page\nnext steps\n" {
		t.Fatalf("saved file: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "NDA plan- v2-draft.txt")); err == nil {
		t.Fatal("the note was kept after Save As")
	}
}
