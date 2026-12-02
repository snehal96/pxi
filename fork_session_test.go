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
	rec, err := pxiSessRecordNew(context.Background(), id, root, tr, false)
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
	other.ID, other.Root = "1f8fad5b-d9cb-469f-a165-70867728950e", "/somewhere/else"
	pxiSessSave(other)
	if code, _ := get(other.ID); code != 400 {
		t.Fatalf("other folder: %d", code)
	}
}
