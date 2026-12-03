package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPxiSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root, _, _ := wtRepo(t)
	root = evalPath(root)
	h := hostGuard(wtServer(t, root))
	const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
	get := func(id string) (int, map[string]any) {
		t.Helper()
		rec := serve(h, "GET", "/api/pxi/session?id="+id, "127.0.0.1:7777", "", "")
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	if code, _ := get(id); code != 404 {
		t.Fatalf("unrecorded session: %d", code)
	}
	if code, _ := get("../../etc/passwd"); code != 404 {
		t.Fatalf("bad id: %d", code)
	}
	// A file dirty before the session started does not count.
	os.WriteFile(filepath.Join(root, "before.txt"), []byte("x"), 0o644)
	tr := filepath.Join(t.TempDir(), id+".jsonl")
	rec, err := pxiSessRecordNew(context.Background(), id, root, tr, "start")
	if err != nil {
		t.Fatal(err)
	}
	if err := pxiSessSave(rec); err != nil {
		t.Fatal(err)
	}
	// The session edits one file with Edit and creates one with Write; a shell
	// command (or the user) changes another.
	os.WriteFile(filepath.Join(root, "by-edit.txt"), []byte("e\n"), 0o644)
	os.WriteFile(filepath.Join(root, "by-write.txt"), []byte("w\n"), 0o644)
	os.WriteFile(filepath.Join(root, "other.txt"), []byte("o\n"), 0o644)
	line := func(tool, p string) string {
		b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "name": tool, "input": map[string]any{"file_path": p}}}}})
		return string(b) + "\n"
	}
	os.WriteFile(tr, []byte(line("Edit", filepath.Join(root, "by-edit.txt"))+line("Write", filepath.Join(root, "by-write.txt"))+line("Read", filepath.Join(root, "other.txt"))+line("Edit", "/elsewhere/x.txt")), 0o644)
	code, m := get(id)
	if code != 200 {
		t.Fatalf("get: %d %v", code, m)
	}
	files, _ := m["files"].([]any)
	got := map[string]string{}
	for _, f := range files {
		f := f.(map[string]any)
		got[f["path"].(string)] = f["status"].(string)
	}
	if len(got) != 2 || got["by-edit.txt"] != "A" || got["by-write.txt"] != "A" || m["others"] != float64(1) {
		t.Fatalf("files %v others %v", got, m["others"])
	}
	if !validSHA(m["base"].(string)) || !validSHA(m["ref"].(string)) || m["base"] == m["ref"] {
		t.Fatalf("base/ref: %v %v", m["base"], m["ref"])
	}
	// The diff endpoint shows the change between the two snapshots.
	r := serve(h, "GET", "/api/diff?path=by-edit.txt&base="+m["base"].(string)+"&ref="+m["ref"].(string), "127.0.0.1:7777", "", "")
	var d struct{ Diff string }
	json.Unmarshal(r.Body.Bytes(), &d)
	if d.Diff == "" {
		t.Error("no diff between the snapshots")
	}
	// A session recorded for another folder is refused here.
	other := rec
	other.ID, other.Repos = "1f8fad5b-d9cb-469f-a165-70867728950e", []pxiSessRepo{{Root: "/somewhere/else", Tree: rec.Repos[0].Tree, Since: "start"}}
	pxiSessSave(other)
	if code, _ := get(other.ID); code != 400 {
		t.Fatalf("other folder: %d", code)
	}
}

// A session that edits in a second repository: the PreToolUse hook snapshots
// it before the first edit, and each workspace shows its own files.
func TestPxiSessionTwoRepos(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a, _, _ := wtRepo(t)
	b, _, _ := wtRepo(t)
	a, b = evalPath(a), evalPath(b)
	const id = "2f8fad5b-d9cb-469f-a165-70867728950e"
	tr := filepath.Join(t.TempDir(), id+".jsonl")
	ctx := context.Background()
	hook := func(what, path string) {
		t.Helper()
		var in pxiSessHookIn
		in.SessionID, in.Cwd, in.TranscriptPath = id, a, tr
		in.ToolInput, _ = json.Marshal(map[string]string{"file_path": path})
		if err := pxiSessHook(ctx, "", what, in); err != nil {
			t.Fatal(what, err)
		}
	}
	hook("start", "")
	// b already has an unrelated change before the session reaches it.
	os.WriteFile(filepath.Join(b, "dirty.txt"), []byte("d"), 0o644)
	hook("touch", filepath.Join(b, "new/dir/x.txt")) // a file whose folder does not exist yet
	hook("touch", filepath.Join(b, "y.txt"))         // same repository: nothing new
	hook("touch", "/no/such/place/z.txt")            // outside any repository: ignored
	rec, err := pxiSessLoad(id)
	if err != nil || len(rec.Repos) != 2 || rec.Repos[0].Root != a || rec.Repos[0].Since != "start" || rec.Repos[1].Root != b || rec.Repos[1].Since != "edit" {
		t.Fatalf("record %+v %v", rec, err)
	}
	os.MkdirAll(filepath.Join(b, "new/dir"), 0o755)
	os.WriteFile(filepath.Join(b, "new/dir/x.txt"), []byte("x\n"), 0o644)
	os.WriteFile(filepath.Join(a, "in-a.txt"), []byte("a\n"), 0o644)
	line := func(p string) string {
		j, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "name": "Write", "input": map[string]any{"file_path": p}}}}})
		return string(j) + "\n"
	}
	os.WriteFile(tr, []byte(line(filepath.Join(b, "new/dir/x.txt"))+line(filepath.Join(a, "in-a.txt"))), 0o644)
	for _, c := range []struct{ root, want string }{{a, "in-a.txt"}, {b, "new/dir/x.txt"}} {
		h := hostGuard(wtServer(t, c.root))
		r := serve(h, "GET", "/api/pxi/session?id="+id, "127.0.0.1:7777", "", "")
		var m struct {
			Files  []pxiSessFile
			Others int
			Since  string
		}
		json.Unmarshal(r.Body.Bytes(), &m)
		if r.Code != 200 || len(m.Files) != 1 || m.Files[0].Path != c.want || m.Others != 0 {
			t.Fatalf("%s: %d %s", c.root, r.Code, r.Body.String())
		}
	}
	// A record from before sessions spanned several repositories still loads.
	dir, _ := pxiSessDir()
	old := `{"id":"3f8fad5b-d9cb-469f-a165-70867728950e","root":"` + a + `","tree":"` + rec.Repos[0].Tree + `","since":"start","at":"x"}`
	os.WriteFile(filepath.Join(dir, "3f8fad5b-d9cb-469f-a165-70867728950e.json"), []byte(old), 0o600)
	if r, err := pxiSessLoad("3f8fad5b-d9cb-469f-a165-70867728950e"); err != nil || len(r.Repos) != 1 || r.Repos[0].Root != a {
		t.Fatalf("old record: %+v %v", r, err)
	}
}
