package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPxiEditHighlight(t *testing.T) {
	root := t.TempDir()
	h := hostGuard(wtServer(t, root))
	post := func(body string) (int, []string) {
		t.Helper()
		rec := sshServe(h, "POST", "/api/pxi/edit/highlight", "http://127.0.0.1:7777", body)
		var j struct{ Lines []string }
		json.Unmarshal(rec.Body.Bytes(), &j)
		return rec.Code, j.Lines
	}
	// Two context lines open a block comment; only the wanted lines come back,
	// coloured as comment, because the context put the lexer inside it.
	text, _ := json.Marshal("/*\nstill comment\nfunc x\n*/\nfunc main() {}")
	code, lines := post(`{"path":"a.go","from":2,"text":` + string(text) + `}`)
	if code != 200 || len(lines) != 3 {
		t.Fatalf("got %d %q", code, lines)
	}
	if !strings.Contains(lines[0], "class=c") || strings.Contains(lines[0], "class=k") {
		t.Errorf("line inside comment not coloured as comment: %q", lines[0])
	}
	if !strings.Contains(lines[2], "class=k") {
		t.Errorf("keyword after comment not coloured: %q", lines[2])
	}
	if code, _ := post(`{"path":"a.go","from":0,"text":"` + strings.Repeat("x\\n", pxiEditHLMaxLines+1) + `"}`); code == 200 {
		t.Error("over-long window accepted")
	}
	if rec := sshServe(h, "POST", "/api/pxi/edit/highlight", "http://evil.example", `{"path":"a.go","text":"x"}`); rec.Code == 200 {
		t.Error("cross-site request accepted")
	}
}
