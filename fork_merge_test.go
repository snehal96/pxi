package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A merge that stops on a conflict: /api/pxi/merge/base gives the conflict
// again with the common ancestor, and changes nothing in the repository.
func TestMergeBaseGivesTheAncestorOfEachConflict(t *testing.T) {
	if !gitInstalled() {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	write := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("app.go", "package x\n\nvar Name = \"base\"\n\nfunc keep() {}\n")
	gitTestRun(t, dir, "init", "-q", "-b", "main")
	gitTestRun(t, dir, "config", "user.email", "t@example.com")
	gitTestRun(t, dir, "config", "user.name", "T")
	gitTestRun(t, dir, "config", "commit.gpgsign", "false")
	gitTestRun(t, dir, "add", "-A")
	gitTestRun(t, dir, "commit", "-qm", "base")
	gitTestRun(t, dir, "checkout", "-qb", "feature")
	write("app.go", "package x\n\nvar Name = \"feature\"\n\nfunc keep() {}\n")
	gitTestRun(t, dir, "commit", "-qam", "feature")
	gitTestRun(t, dir, "checkout", "-q", "main")
	write("app.go", "package x\n\nvar Name = \"main\"\n\nfunc keep() {}\n")
	gitTestRun(t, dir, "commit", "-qam", "main")
	cmd := gitCmd(dir, "merge", "feature") // stops on the conflict
	cmd.Run()
	working, _ := os.ReadFile(filepath.Join(dir, "app.go"))
	if !strings.Contains(string(working), "<<<<<<< HEAD") {
		t.Fatalf("no conflict to test with:\n%s", working)
	}

	s := wtServer(t, dir)
	code, m := wtGet(t, s, "/api/pxi/merge/base", url.Values{"path": {"app.go"}})
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, m)
	}
	want := "<<<<<<< current\nvar Name = \"main\"\n||||||| base\nvar Name = \"base\"\n=======\nvar Name = \"feature\"\n>>>>>>> incoming\n"
	if d3, _ := m["diff3"].(string); !strings.Contains(d3, want) || !strings.HasSuffix(d3, "func keep() {}\n") {
		t.Fatalf("diff3:\n%s", d3)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "app.go")); string(after) != string(working) {
		t.Fatalf("the working file changed:\n%s", after)
	}

	for _, bad := range []string{"../app.go", "missing.go"} {
		if code, _ := wtGet(t, s, "/api/pxi/merge/base", url.Values{"path": {bad}}); code == http.StatusOK {
			t.Errorf("%s: served", bad)
		}
	}
	write("clean.go", "package x\n")
	gitTestRun(t, dir, "add", "clean.go")
	if code, _ := wtGet(t, s, "/api/pxi/merge/base", url.Values{"path": {"clean.go"}}); code != http.StatusNotFound {
		t.Errorf("a file without conflicts: %d", code)
	}
}
