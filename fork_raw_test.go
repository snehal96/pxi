package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// ⌘A and copy read the whole file from /api/raw: it must serve a file opened
// from another worktree, and nothing outside that worktree.
func TestRawServesWorktreeFiles(t *testing.T) {
	root, a, _ := wtRepo(t)
	os.WriteFile(filepath.Join(filepath.Dir(a), "outside.txt"), []byte("secret\n"), 0o644)
	os.Symlink(filepath.Join(filepath.Dir(a), "outside.txt"), filepath.Join(a, "link.txt"))
	s := wtServer(t, root)
	raw := func(p string) (int, string) {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, s.routePath("/api/raw")+"?path="+p, nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := raw("@wt/wt-a/shared.go"); code != 200 || body != "package x\n\nvar A = 2\n" {
		t.Fatalf("worktree file: %d %q", code, body)
	}
	if code, body := raw("@wt/wt-a/new.go"); code != 200 || body != "package x\n\nvar N = 1\n" {
		t.Fatalf("untracked worktree file: %d %q", code, body)
	}
	if code, _ := raw("shared.go"); code != 200 {
		t.Fatalf("main checkout file: %d", code)
	}
	for _, bad := range []string{"@wt/wt-a/../outside.txt", "@wt/wt-a/link.txt", "@wt/nope/shared.go", "@wt/wt-a/", "@wt/wt-b/gone.go"} {
		if code, body := raw(bad); code == 200 {
			t.Errorf("%s: served %q", bad, body)
		}
	}
}
