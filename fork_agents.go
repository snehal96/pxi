package main

// What differs between the coding agents pxi's session review and Reject
// feedback work with (fork_session.go, fork_feedback.go): Claude Code, Codex
// and Gemini CLI. All three call the same pxi command from their hooks with
// JSON on stdin (session_id, cwd, transcript_path, tool_name, tool_input); they
// differ in how an edit names its files, where the transcript lives and what
// it looks like, and the JSON a hook answers with.
//
//	          edit tool (hook matcher)    file in tool_input           transcript
//	claude    Edit|MultiEdit|Write|...    file_path, notebook_path     ~/.claude/projects/*/<id>.jsonl
//	codex     apply_patch                 command: a patch             ~/.codex/sessions/Y/M/D/rollout-*-<id>.jsonl
//	gemini    write_file|replace          file_path                    ~/.gemini/tmp/<project>/chats/*.jsonl

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var pxiAgents = map[string]string{"claude": "Claude", "codex": "Codex", "gemini": "Gemini"}

func pxiAgentLabel(agent string) string {
	if n, ok := pxiAgents[agent]; ok {
		return n
	}
	return "Claude"
}

// pxiAgentEditPaths: the files an edit tool call is about to change, absolute.
func pxiAgentEditPaths(agent, cwd string, toolInput json.RawMessage) []string {
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if !filepath.IsAbs(p) {
			if cwd == "" {
				return
			}
			p = filepath.Join(cwd, p)
		}
		out = append(out, filepath.Clean(p))
	}
	if agent == "codex" {
		var in struct {
			Command json.RawMessage `json:"command"`
			Input   string          `json:"input"`
		}
		patch := ""
		if json.Unmarshal(toolInput, &in) == nil {
			var s string
			var list []string
			switch {
			case json.Unmarshal(in.Command, &s) == nil:
				patch = s
			case json.Unmarshal(in.Command, &list) == nil:
				patch = strings.Join(list, "\n")
			default:
				patch = in.Input
			}
		} else {
			json.Unmarshal(toolInput, &patch)
		}
		for _, p := range pxiCodexPatchPaths(patch) {
			add(p)
		}
		return out
	}
	var in struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Path         string `json:"path"`
	}
	json.Unmarshal(toolInput, &in)
	switch {
	case in.FilePath != "":
		add(in.FilePath)
	case in.NotebookPath != "":
		add(in.NotebookPath)
	case agent == "gemini" && in.Path != "":
		add(in.Path)
	}
	return out
}

// pxiCodexPatchPaths: the files a Codex apply_patch names, as written.
func pxiCodexPatchPaths(patch string) []string {
	var out []string
	for _, line := range strings.Split(patch, "\n") {
		line = strings.TrimRight(line, "\r")
		for _, pre := range []string{"*** Add File: ", "*** Update File: ", "*** Delete File: ", "*** Move to: "} {
			if strings.HasPrefix(line, pre) {
				out = append(out, strings.TrimSpace(strings.TrimPrefix(line, pre)))
			}
		}
	}
	return out
}

// pxiAgentFindTranscript finds a session's transcript when no hook recorded it.
func pxiAgentFindTranscript(agent, id string) string {
	switch agent {
	case "codex":
		dir := os.Getenv("CODEX_HOME")
		if dir == "" {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, ".codex")
		}
		m, _ := filepath.Glob(filepath.Join(dir, "sessions", "*", "*", "*", "rollout-*-"+id+".jsonl"))
		sort.Strings(m)
		if len(m) > 0 {
			return m[len(m)-1]
		}
		return ""
	case "gemini":
		return "" // named by start time and a short id: only the hooks know it
	}
	return pxiSessFindTranscript(id)
}

// pxiAgentTouched: the absolute paths the session's edit tools touched.
func pxiAgentTouched(agent, transcript string) []string {
	switch agent {
	case "codex":
		return pxiScanTranscript(transcript, pxiCodexLine)
	case "gemini":
		return pxiScanTranscript(transcript, pxiGeminiLine)
	}
	return pxiSessTouched(transcript)
}

// pxiScanTranscript reads a JSONL transcript line by line (bounded) and
// collects the absolute paths each line yields.
func pxiScanTranscript(transcript string, line func([]byte, func(string))) []string {
	var out []string
	if transcript == "" {
		return out
	}
	f, err := os.Open(transcript)
	if err != nil {
		return out
	}
	defer f.Close()
	seen := map[string]bool{}
	add := func(p string) {
		if !filepath.IsAbs(p) || len(out) >= pxiSessMaxFiles {
			return
		}
		p = filepath.Clean(p)
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	r := bufio.NewReaderSize(io.LimitReader(f, pxiSessMaxScan), 64<<10)
	for len(out) < pxiSessMaxFiles {
		b, err := r.ReadBytes('\n')
		if len(b) > 0 {
			line(b, add)
		}
		if err != nil {
			break
		}
	}
	return out
}

// Codex: a completed file change lists its files by absolute path; a raw
// apply_patch call names them in the patch (relative to the session's folder,
// which the first line of the rollout gives).
func pxiCodexLine(b []byte, add func(string)) {
	switch {
	case bytes.Contains(b, []byte(`"FileChange"`)):
		var e struct {
			Payload struct {
				Item struct {
					Type    string                     `json:"type"`
					Changes map[string]json.RawMessage `json:"changes"`
				} `json:"item"`
			} `json:"payload"`
		}
		if json.Unmarshal(b, &e) == nil && e.Payload.Item.Type == "FileChange" {
			for p := range e.Payload.Item.Changes {
				add(p)
			}
		}
	case bytes.Contains(b, []byte(`"apply_patch"`)):
		var e struct {
			Payload struct {
				Name  string `json:"name"`
				Input string `json:"input"`
			} `json:"payload"`
		}
		if json.Unmarshal(b, &e) == nil && e.Payload.Name == "apply_patch" {
			for _, p := range pxiCodexPatchPaths(e.Payload.Input) {
				add(p) // only absolute paths count
			}
		}
	}
}

// Gemini: a message's toolCalls; write_file and replace carry file_path.
func pxiGeminiLine(b []byte, add func(string)) {
	if !bytes.Contains(b, []byte(`"toolCalls"`)) {
		return
	}
	var e struct {
		ToolCalls []struct {
			Name string `json:"name"`
			Args struct {
				FilePath string `json:"file_path"`
			} `json:"args"`
		} `json:"toolCalls"`
	}
	if json.Unmarshal(b, &e) != nil {
		return
	}
	for _, c := range e.ToolCalls {
		if c.Name == "write_file" || c.Name == "replace" {
			add(c.Args.FilePath)
		}
	}
}

// pxiAgentTitle: a short name for the session.
func pxiAgentTitle(agent, transcript string) string {
	if agent == "" || agent == "claude" {
		if transcript == "" {
			return ""
		}
		return pxiClaudeTitle(transcript)
	}
	return "session"
}

// pxiAgentLatest: the newest recorded session of agent that works in the
// repository around cwd, for review commands that cannot name their session.
func pxiAgentLatest(agent, cwd, root string) string {
	dir, err := pxiSessDir()
	if err != nil {
		return ""
	}
	ents, _ := os.ReadDir(dir)
	type cand struct {
		id  string
		mod int64
	}
	var cs []cand
	for _, e := range ents {
		name := e.Name()
		if !strings.HasSuffix(name, ".json") || strings.HasPrefix(name, ".") {
			continue
		}
		if fi, err := e.Info(); err == nil {
			cs = append(cs, cand{strings.TrimSuffix(name, ".json"), fi.ModTime().UnixNano()})
		}
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].mod > cs[j].mod })
	for _, c := range cs {
		rec, err := pxiSessLoad(c.id)
		if err != nil || rec.Agent != agent {
			continue
		}
		if rec.Cwd == cwd {
			return rec.ID
		}
		if _, ok := rec.repo(root); ok && root != "" {
			return rec.ID
		}
	}
	return ""
}
