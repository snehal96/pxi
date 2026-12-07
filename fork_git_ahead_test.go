package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A branch never pushed counts only the commits it would push, not the
// repository's whole history.
func TestPxiAheadUnpublishedBranch(t *testing.T) {
	remote := t.TempDir()
	gitTestRun(t, remote, "init", "--bare")
	dir := t.TempDir()
	gitTestRun(t, dir, "init")
	gitTestRun(t, dir, "config", "user.email", "a@example.com")
	gitTestRun(t, dir, "config", "user.name", "A")
	gitTestRun(t, dir, "checkout", "-b", "main")
	commit := func(s string) {
		os.WriteFile(filepath.Join(dir, "a.txt"), []byte(s), 0o644)
		gitTestRun(t, dir, "add", "a.txt")
		gitTestRun(t, dir, "commit", "-m", s)
	}
	commit("1")
	commit("2")
	commit("3")
	gitTestRun(t, dir, "remote", "add", "origin", remote)
	gitTestRun(t, dir, "push", "-u", "origin", "main")
	gitTestRun(t, dir, "checkout", "-b", "feature/x")
	commit("4")
	commit("5")
	if a, b, _ := gitAheadBehind(dir); a != 2 || b != 0 {
		t.Fatalf("unpublished branch: ahead=%d behind=%d, want 2 0", a, b)
	}
}
