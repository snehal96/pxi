package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// wtRepo makes a repository on main with two worktrees beside it:
//
//	wt-a: commits a change to shared.go and leaves new.go untracked
//	wt-b: changes shared.go without committing, and deletes gone.go
//
// so both worktrees overlap on shared.go. It returns the main checkout.
func wtRepo(t *testing.T) (root, a, b string) {
	t.Helper()
	if !gitInstalled() {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	root = filepath.Join(dir, "platform")
	a = filepath.Join(dir, "wt-a")
	b = filepath.Join(dir, "wt-b")
	os.MkdirAll(root, 0o755)
	write := func(base, rel, body string) {
		p := filepath.Join(base, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(root, "shared.go", "package x\n\nvar A = 1\n")
	write(root, "gone.go", "package x\n")
	gitTestRun(t, root, "init", "-q", "-b", "main")
	gitTestRun(t, root, "config", "user.email", "t@example.com")
	gitTestRun(t, root, "config", "user.name", "T")
	gitTestRun(t, root, "config", "commit.gpgsign", "false")
	gitTestRun(t, root, "add", "-A")
	gitTestRun(t, root, "commit", "-qm", "init")
	gitTestRun(t, root, "worktree", "add", "-q", "-b", "feat-a", a)
	gitTestRun(t, root, "worktree", "add", "-q", "-b", "feat-b", b)

	write(a, "shared.go", "package x\n\nvar A = 2\n")
	gitTestRun(t, a, "commit", "-qam", "a")
	write(a, "new.go", "package x\n\nvar N = 1\n")

	write(b, "shared.go", "package x\n\nvar A = 3\n")
	os.Remove(filepath.Join(b, "gone.go"))
	return root, a, b
}

func wtServer(t *testing.T, root string) *Server {
	t.Helper()
	ix := NewIndex(root)
	ix.Build()
	return NewServer(ix, nil)
}

func wtGet(t *testing.T, s *Server, path string, q url.Values) (int, map[string]any) {
	t.Helper()
	return get(t, s, s.routePath(path)+"?"+q.Encode())
}

func TestWorktreesListsOthersWithChangesAndOverlaps(t *testing.T) {
	root, a, b := wtRepo(t)
	s := wtServer(t, root)
	code, m := wtGet(t, s, "/api/worktrees", url.Values{})
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, m)
	}
	list, _ := m["worktrees"].([]any)
	if len(list) != 3 || list[0].(map[string]any)["main"] != true || list[0].(map[string]any)["path"] != root {
		t.Fatalf("want the main checkout first, then 2 worktrees, got %d: %v", len(list), m)
	}
	byName := map[string]map[string]any{}
	for _, x := range list {
		w := x.(map[string]any)
		byName[w["name"].(string)] = w
	}
	wa, wb := byName["wt-a"], byName["wt-b"]
	if wa == nil || wb == nil {
		t.Fatalf("names: %v", byName)
	}
	if wa["path"] != a || wb["path"] != b {
		t.Errorf("paths: %v %v", wa["path"], wb["path"])
	}
	if wa["branch"] != "feat-a" || wa["baseRef"] != "main" {
		t.Errorf("wt-a branch/base: %v %v", wa["branch"], wa["baseRef"])
	}
	if wa["ahead"].(float64) != 1 || wb["ahead"].(float64) != 0 {
		t.Errorf("ahead: a=%v b=%v", wa["ahead"], wb["ahead"])
	}

	files := func(w map[string]any) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, f := range w["files"].([]any) {
			fm := f.(map[string]any)
			out[fm["path"].(string)] = fm
		}
		return out
	}
	fa, fb := files(wa), files(wb)
	if fa["shared.go"]["status"] != "M" || fa["new.go"]["status"] != "U" || len(fa) != 2 {
		t.Errorf("wt-a files: %v", fa)
	}
	if fb["shared.go"]["status"] != "M" || fb["gone.go"]["status"] != "D" || len(fb) != 2 {
		t.Errorf("wt-b files: %v", fb)
	}
	if ov, _ := fa["shared.go"]["overlap"].([]any); len(ov) != 1 || ov[0] != "wt-b" {
		t.Errorf("wt-a shared.go overlap: %v", fa["shared.go"]["overlap"])
	}
	if _, has := fa["new.go"]["overlap"]; has {
		t.Errorf("new.go must not overlap: %v", fa["new.go"])
	}
}

func TestWorktreeFileDiffAndGutter(t *testing.T) {
	root, _, _ := wtRepo(t)
	s := wtServer(t, root)

	// Committed change on the worktree's branch shows against the merge-base.
	code, m := wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-a/shared.go"}})
	if code != 200 || m["available"] != true || !strings.Contains(m["diff"].(string), "+var A = 2") {
		t.Fatalf("wt-a diff: %d %v", code, m)
	}
	if m["path"] != "@wt/wt-a/shared.go" {
		t.Errorf("virtual path not kept: %v", m["path"])
	}
	// Untracked file diffs as all-new.
	_, m = wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-a/new.go"}})
	if !strings.Contains(m["diff"].(string), "+var N = 1") {
		t.Errorf("untracked diff: %v", m["diff"])
	}
	// Uncommitted change in the other worktree.
	_, m = wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-b/shared.go"}})
	if !strings.Contains(m["diff"].(string), "+var A = 3") {
		t.Errorf("wt-b diff: %v", m["diff"])
	}

	code, m = wtGet(t, s, "/api/file", url.Values{"path": {"@wt/wt-a/shared.go"}})
	if code != 200 || m["total"].(float64) != 4 || m["diffAvailable"] != true || m["worktree"] != "wt-a" {
		t.Fatalf("file: %d %v", code, m)
	}
	code, m = wtGet(t, s, "/api/file", url.Values{"path": {"@wt/wt-b/gone.go"}})
	if code != 200 || m["deleted"] != true {
		t.Errorf("deleted file: %d %v", code, m)
	}
	_, m = wtGet(t, s, "/api/gutter", url.Values{"path": {"@wt/wt-a/new.go"}})
	if added, _ := m["added"].([]any); len(added) != 3 {
		t.Errorf("untracked gutter: %v", m)
	}
	_, m = wtGet(t, s, "/api/gutter", url.Values{"path": {"@wt/wt-a/shared.go"}})
	if mod, _ := m["modified"].([]any); len(mod) != 1 {
		t.Errorf("gutter: %v", m)
	}
}

func TestWorktreePathsCannotEscape(t *testing.T) {
	root, _, _ := wtRepo(t)
	s := wtServer(t, root)
	for _, p := range []string{
		"@wt/wt-a/../platform/shared.go",
		"@wt/wt-a/../../etc/passwd",
		"@wt/nope/shared.go",
		"@wt//etc/passwd",
		"@wt/wt-a//etc/passwd/../../../../etc/passwd",
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, s.routePath("/api/file")+"?path="+url.QueryEscape(p), nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d %s", p, rec.Code, rec.Body.String())
		}
	}
	// A normal path in the served root still works.
	if code, _ := wtGet(t, s, "/api/file", url.Values{"path": {"shared.go"}}); code != 200 {
		t.Errorf("root file: %d", code)
	}
}

func TestWorktreesEmptyWithoutGit(t *testing.T) {
	s, _ := newTestServer(t)
	code, m := get(t, s, s.routePath("/api/worktrees"))
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	if list, ok := m["worktrees"].([]any); !ok || len(list) != 0 {
		t.Errorf("want empty list, got %v", m["worktrees"])
	}
}

func TestWorktreeFilesAreReadOnly(t *testing.T) {
	root, a, _ := wtRepo(t)
	s := wtServer(t, root)
	h := hostGuard(s)
	before, _ := os.ReadFile(filepath.Join(a, "shared.go"))
	for _, c := range []struct{ path, body string }{
		{"/api/file/save", `{"path":"@wt/wt-a/shared.go","content":"x\n"}`},
		{"/api/fs/new", `{"path":"@wt/wt-a/new2.go","type":"file"}`},
		{"/api/git/stage", `{"path":"@wt/wt-a/shared.go"}`},
	} {
		rec := serve(h, "POST", c.path, "127.0.0.1:7777", "http://127.0.0.1:7777", c.body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d %s", c.path, rec.Code, rec.Body.String())
		}
	}
	if after, _ := os.ReadFile(filepath.Join(a, "shared.go")); string(after) != string(before) {
		t.Fatal("worktree file changed")
	}
	if _, err := os.Stat(filepath.Join(a, "new2.go")); err == nil {
		t.Fatal("file created in worktree")
	}
}

// A worktree whose folder lost most of its files (an agent's cleaned-up scratch
// copy) is listed as emptied, without its "deleted" files and out of overlaps.
func TestWorktreeEmptiedFolderIsNotAnOverlap(t *testing.T) {
	root, _, _ := wtRepo(t)
	dir := filepath.Dir(root)
	for i := 0; i < wtEmptiedMin; i++ {
		os.WriteFile(filepath.Join(root, "f"+strconv.Itoa(i)+".txt"), []byte("x\n"), 0o644)
	}
	gitTestRun(t, root, "add", "-A")
	gitTestRun(t, root, "commit", "-qm", "many")
	scratch := filepath.Join(dir, "scratch")
	gitTestRun(t, root, "worktree", "add", "-q", "--detach", scratch)
	ents, _ := os.ReadDir(scratch)
	for _, e := range ents {
		if e.Name() != ".git" {
			os.RemoveAll(filepath.Join(scratch, e.Name()))
		}
	}
	s := wtServer(t, root)
	_, m := wtGet(t, s, "/api/worktrees", url.Values{})
	for _, x := range m["worktrees"].([]any) {
		w := x.(map[string]any)
		switch w["name"] {
		case "scratch":
			if w["missing"] == nil || len(w["files"].([]any)) != 0 {
				t.Errorf("scratch: want emptied with no files, got missing=%v files=%d", w["missing"], len(w["files"].([]any)))
			}
		case "wt-a", "wt-b":
			for _, f := range w["files"].([]any) {
				ov, _ := f.(map[string]any)["overlap"].([]any)
				for _, n := range ov {
					if n == "scratch" {
						t.Errorf("%v overlaps the emptied worktree: %v", w["name"], f)
					}
				}
			}
		}
	}
}

// The local scope lists only what is not on the remote yet: unpushed commits
// plus uncommitted files, or just the uncommitted files without an upstream.
// The worktree file endpoints follow the scope the view last asked for.
func TestWorktreesLocalScope(t *testing.T) {
	root, a, _ := wtRepo(t)
	// wt-a: its first commit is "pushed" (the upstream points at it); one more is not.
	gitTestRun(t, a, "branch", "-q", "pub-a")
	gitTestRun(t, a, "branch", "-q", "--set-upstream-to=pub-a")
	if err := os.WriteFile(filepath.Join(a, "extra.go"), []byte("package x\n\nvar E = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitTestRun(t, a, "add", "extra.go")
	gitTestRun(t, a, "commit", "-qm", "extra")
	s := wtServer(t, root)

	list := func(scope string) map[string]map[string]any {
		t.Helper()
		q := url.Values{}
		if scope != "" {
			q.Set("scope", scope)
		}
		code, m := wtGet(t, s, "/api/worktrees", q)
		if code != http.StatusOK {
			t.Fatalf("status %d: %v", code, m)
		}
		out := map[string]map[string]any{}
		for _, x := range m["worktrees"].([]any) {
			w := x.(map[string]any)
			out[w["name"].(string)] = w
		}
		return out
	}
	files := func(w map[string]any) map[string]string {
		out := map[string]string{}
		for _, f := range w["files"].([]any) {
			fm := f.(map[string]any)
			out[fm["path"].(string)] = fm["status"].(string)
		}
		return out
	}

	ws := list("local")
	wa, wb := ws["wt-a"], ws["wt-b"]
	if wa["scope"] != "local" || wa["localRef"] != "pub-a" || wa["unpushed"].(float64) != 1 {
		t.Errorf("wt-a local: scope=%v localRef=%v unpushed=%v", wa["scope"], wa["localRef"], wa["unpushed"])
	}
	if fa := files(wa); len(fa) != 2 || fa["extra.go"] != "A" || fa["new.go"] != "U" {
		t.Errorf("wt-a local files: want extra.go (unpushed) and new.go (untracked) only, got %v", fa)
	}
	if wa["baseCount"].(float64) != 3 || wa["localCount"].(float64) != 2 {
		t.Errorf("wt-a counts: base=%v local=%v", wa["baseCount"], wa["localCount"])
	}
	// No upstream: the uncommitted files only.
	if _, has := wb["localRef"]; has || wb["unpushed"].(float64) != 0 {
		t.Errorf("wt-b has no upstream: %v %v", wb["localRef"], wb["unpushed"])
	}
	if fb := files(wb); len(fb) != 2 || fb["shared.go"] != "M" || fb["gone.go"] != "D" {
		t.Errorf("wt-b local files: %v", fb)
	}

	// Pushed already, so no local diff for shared.go; the unpushed file has one.
	_, m := wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-a/shared.go"}})
	if m["available"] != false {
		t.Errorf("local scope: pushed shared.go must have no diff: %v", m)
	}
	_, m = wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-a/extra.go"}})
	if m["available"] != true || !strings.Contains(m["diff"].(string), "+var E = 1") {
		t.Errorf("local scope: extra.go diff: %v", m)
	}

	// Back to base: everything since main again, and the diff follows.
	if fa := files(list("base")["wt-a"]); len(fa) != 3 || fa["shared.go"] != "M" {
		t.Errorf("wt-a base files: %v", fa)
	}
	_, m = wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-a/shared.go"}})
	if m["available"] != true {
		t.Errorf("base scope: shared.go diff: %v", m)
	}
	// No scope keeps the base set (older callers).
	if w := list("")["wt-a"]; w["scope"] != "base" || len(files(w)) != 3 {
		t.Errorf("no scope: %v %v", w["scope"], files(w))
	}
}

// Each worktree keeps its own scope: a default plus the ones set apart.
func TestWorktreesScopePerWorktree(t *testing.T) {
	root, a, _ := wtRepo(t)
	gitTestRun(t, a, "branch", "-q", "pub-a")
	gitTestRun(t, a, "branch", "-q", "--set-upstream-to=pub-a")
	s := wtServer(t, root)

	// Default local, wt-b set apart as base.
	code, m := wtGet(t, s, "/api/worktrees", url.Values{"scope": {"local"}, "base": {`["wt-b"]`}})
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, m)
	}
	got := map[string]map[string]any{}
	for _, x := range m["worktrees"].([]any) {
		w := x.(map[string]any)
		got[w["name"].(string)] = w
	}
	if got["wt-a"]["scope"] != "local" || got["wt-b"]["scope"] != "base" || got["platform"]["scope"] != "local" {
		t.Fatalf("scopes: a=%v b=%v main=%v", got["wt-a"]["scope"], got["wt-b"]["scope"], got["platform"]["scope"])
	}
	// wt-a (local): shared.go is pushed, so only the untracked new.go is listed and diffed.
	if fs := got["wt-a"]["files"].([]any); len(fs) != 1 || fs[0].(map[string]any)["path"] != "new.go" {
		t.Errorf("wt-a local files: %v", fs)
	}
	if _, d := wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-a/shared.go"}}); d["available"] != false {
		t.Errorf("wt-a is local: shared.go must have no diff: %v", d)
	}
	// wt-b (base) diffs against main as before.
	if _, d := wtGet(t, s, "/api/diff", url.Values{"path": {"@wt/wt-b/shared.go"}}); d["available"] != true {
		t.Errorf("wt-b is base: shared.go diff: %v", d)
	}

	// Flip: default base, wt-a set apart as local.
	_, m = wtGet(t, s, "/api/worktrees", url.Values{"scope": {"base"}, "local": {`["wt-a"]`}})
	for _, x := range m["worktrees"].([]any) {
		w := x.(map[string]any)
		want := "base"
		if w["name"] == "wt-a" {
			want = "local"
		}
		if w["scope"] != want {
			t.Errorf("%v: scope %v, want %v", w["name"], w["scope"], want)
		}
	}
	// A broken list is ignored, not an error.
	if code, _ := wtGet(t, s, "/api/worktrees", url.Values{"scope": {"local"}, "base": {"not json"}}); code != http.StatusOK {
		t.Errorf("bad list: status %d", code)
	}
}
