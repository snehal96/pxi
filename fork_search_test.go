package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestPxiSearchScope(t *testing.T) {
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
	w(".gitignore", "tmp/\n")
	w("src/a.go", "needle\n")
	w("src/a_test.go", "needle\n")
	w("web/b.js", "needle\n")
	w("docs/c.md", "needle\n")
	w("tmp/notes.txt", "needle\n")
	s := wtServer(t, root)
	h := hostGuard(s)

	search := func(query string) []string {
		t.Helper()
		rec := sshServe(h, "GET", "/api/search?q=needle&"+query, "", "")
		var j struct {
			Results []struct{ Path string } `json:"results"`
		}
		json.Unmarshal(rec.Body.Bytes(), &j)
		var out []string
		for _, r := range j.Results {
			out = append(out, r.Path)
		}
		sort.Strings(out)
		return out
	}
	eq := func(name string, got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v, want %v", name, got, want)
			}
		}
	}

	eq("plain", search(""), "docs/c.md", "src/a.go", "src/a_test.go", "web/b.js")
	eq("include list", search("include=*.go,docs/"), "docs/c.md", "src/a.go", "src/a_test.go")
	eq("exclude", search("exclude=*_test.go,**/*.md"), "src/a.go", "web/b.js")
	eq("include and exclude", search("include=src/&exclude=*_test.go"), "src/a.go")
	eq("px0 glob with commas", search("glob=*.js,*.md"), "docs/c.md", "web/b.js")
	eq("no ignore files", search("noignore=1"), "docs/c.md", "src/a.go", "src/a_test.go", "tmp/notes.txt", "web/b.js")

	// Saved excludes apply to search and Quick Open until the toggle is off.
	if code, m := sshPost(h, "/api/pxi/search/exclude", `{"add":["web/"," docs/c.md "]}`); code != 200 || len(m["patterns"].([]any)) != 2 {
		t.Fatalf("save: %d %v", code, m)
	}
	eq("saved excludes", search(""), "src/a.go", "src/a_test.go")
	eq("saved excludes off", search("noignore=1"), "docs/c.md", "src/a.go", "src/a_test.go", "tmp/notes.txt", "web/b.js")
	rec := sshServe(h, "GET", "/api/find?q=b.js", "", "")
	var f struct {
		Results []struct{ Path string } `json:"results"`
	}
	json.Unmarshal(rec.Body.Bytes(), &f)
	for _, r := range f.Results {
		if r.Path == "web/b.js" {
			t.Fatal("Quick Open shows an excluded file")
		}
	}
	if code, m := sshPost(h, "/api/pxi/search/exclude", `{"remove":["web/"]}`); code != 200 || len(m["patterns"].([]any)) != 1 {
		t.Fatalf("remove: %d %v", code, m)
	}
	eq("after remove", search(""), "src/a.go", "src/a_test.go", "web/b.js")
	if rec := sshServe(h, "POST", "/api/pxi/search/exclude", "http://evil.example", `{"add":["src/"]}`); rec.Code == 200 {
		t.Error("cross-site change accepted")
	}
}
