package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPxiReplace(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	w := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		return string(b)
	}
	w("a.go", "foo := 1\nbar(foo)\nfoo2 := foo\n")
	w("b.go", "Foo foo\n")
	w("c.md", "foo\n")
	w("dirty.go", "foo\n")
	w("d.txt", "v1.2 v3.4\n")
	s := wtServer(t, root)
	h := hostGuard(s)

	// One line of one file.
	if code, m := sshPost(h, "/api/pxi/search/replace", `{"q":"foo","word":true,"case":true,"replace":"baz","path":"a.go","line":2}`); code != 200 || m["replaced"] != float64(1) {
		t.Fatalf("line: %d %v", code, m)
	}
	if got := read("a.go"); got != "foo := 1\nbar(baz)\nfoo2 := foo\n" {
		t.Fatalf("a.go after line replace = %q", got)
	}
	// Everything in *.go, whole word, case-insensitive, skipping a dirty file.
	code, m := sshPost(h, "/api/pxi/search/replace", `{"q":"foo","word":true,"replace":"$x","include":"*.go","skip":["dirty.go"]}`)
	if code != 200 || m["files"] != float64(2) || m["replaced"] != float64(4) {
		t.Fatalf("all: %d %v", code, m)
	}
	if read("a.go") != "$x := 1\nbar(baz)\nfoo2 := $x\n" || read("b.go") != "$x $x\n" {
		t.Fatalf("literal replace: %q %q", read("a.go"), read("b.go"))
	}
	if read("c.md") != "foo\n" || read("dirty.go") != "foo\n" {
		t.Fatal("replaced outside the include list or in a dirty file")
	}
	// Regex with a group.
	if code, m := sshPost(h, "/api/pxi/search/replace", `{"q":"v(\\d)\\.(\\d)","re":true,"replace":"$2.$1"}`); code != 200 || m["replaced"] != float64(2) {
		t.Fatalf("regex: %d %v", code, m)
	}
	if got := read("d.txt"); got != "2.1 4.3\n" {
		t.Fatalf("regex groups: %q", got)
	}
	if rec := sshServe(h, "POST", "/api/pxi/search/replace", "http://evil.example", `{"q":"foo","replace":"x"}`); rec.Code == 200 {
		t.Error("cross-site replace accepted")
	}
}
