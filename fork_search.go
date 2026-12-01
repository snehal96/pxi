package main

// Workspace search scoped the way VS Code's is:
//
//   - "files to include" and "files to exclude" take comma-separated globs
//     (*.go, src/, **/*.test.ts, docs/**);
//   - a saved exclude list per workspace (settings dir, search.json), edited
//     from the search view or a result's right-click menu, applies to text
//     search and Quick Open while "use exclude settings and ignore files" is on;
//   - turning that toggle off also searches gitignored files, from the same
//     short-lived list Quick Open uses (fork_findignored.go), so nothing stays
//     in memory after the search.
//
// Patterns use .gitignore syntax, which covers VS Code's common forms.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"px0/internal/fuzzy"
	"px0/internal/ignore"
	"px0/internal/settings"
)

const (
	pxiExcludeMaxRoots    = 100   // workspaces kept in search.json
	pxiExcludeMaxPatterns = 200   // saved patterns per workspace
	pxiSearchExtraMax     = 20000 // gitignored files searched per query
)

var pxiExcludeMu sync.Mutex

func pxiExcludePath() string {
	return filepath.Join(filepath.Dir(settings.Path()), "search.json")
}

type pxiExcludeFile struct {
	Exclude map[string][]string `json:"exclude"` // workspace root -> patterns
	Order   []string            `json:"order"`   // roots, most recently changed last
}

func pxiExcludeRead() pxiExcludeFile {
	var f pxiExcludeFile
	if b, err := os.ReadFile(pxiExcludePath()); err == nil {
		json.Unmarshal(b, &f)
	}
	if f.Exclude == nil {
		f.Exclude = map[string][]string{}
	}
	return f
}

// pxiSavedExcludes returns the saved patterns for a workspace root.
func pxiSavedExcludes(root string) []string {
	pxiExcludeMu.Lock()
	defer pxiExcludeMu.Unlock()
	return pxiExcludeRead().Exclude[root]
}

func pxiSplitGlobs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func pxiCompileGlobs(pats []string) []ignore.Rule {
	var rules []ignore.Rule
	for _, p := range pats {
		// VS Code writes "./src" and "**/x"; gitignore syntax wants "src" and "x".
		p = strings.TrimPrefix(p, "./")
		if r, ok := ignore.CompilePattern(p); ok && !r.Negate {
			rules = append(rules, r)
		}
	}
	return rules
}

func pxiAnyHit(rules []ignore.Rule, rel string) bool {
	for i := range rules {
		if rules[i].Hit(rel, false) {
			return true
		}
	}
	return false
}

// pxiSearchScope reads the search view's scope parameters into opts: a skip
// test for files outside the include list or inside the exclude list, and
// the gitignored files to search too when ignore files are not used.
func pxiSearchScope(ix *Index, q url.Values, opts *SearchOpts) {
	include := pxiSplitGlobs(q.Get("include"))
	if len(include) == 0 && strings.Contains(opts.Glob, ",") {
		include = pxiSplitGlobs(opts.Glob)
	}
	if len(include) > 0 {
		opts.Glob = "" // the list replaces px0's single glob
	}
	exclude := pxiSplitGlobs(q.Get("exclude"))
	useIgnore := q.Get("noignore") != "1"
	if useIgnore {
		exclude = append(exclude, pxiSavedExcludes(ix.Root())...)
	}
	inc, exc := pxiCompileGlobs(include), pxiCompileGlobs(exclude)
	if len(inc) == 0 && len(exc) == 0 && useIgnore {
		return
	}
	skip := func(rel string) bool {
		if len(inc) > 0 && !pxiAnyHit(inc, rel) {
			return true
		}
		return pxiAnyHit(exc, rel)
	}
	opts.pxiSkip = skip
	if useIgnore {
		return
	}
	root := ix.Root()
	for _, it := range pxiIgnoredItems(ix) {
		if len(opts.pxiExtra) >= pxiSearchExtraMax {
			break
		}
		if skip(it.Path) {
			continue
		}
		fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(it.Path)))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		it.Size = fi.Size()
		opts.pxiExtra = append(opts.pxiExtra, it)
	}
}

// pxiSearchFiles is the file list SearchContext scans: the index, plus the
// gitignored files pxiSearchScope added. The index slice is never appended to.
func pxiSearchFiles(files []FileEntry, o SearchOpts) []FileEntry {
	if len(o.pxiExtra) == 0 {
		return files
	}
	all := make([]FileEntry, 0, len(files)+len(o.pxiExtra))
	all = append(all, files...)
	return append(all, o.pxiExtra...)
}

// pxiFindExclude drops Quick Open results under the workspace's saved excludes.
func pxiFindExclude(root string, res []fuzzy.Result) []fuzzy.Result {
	exc := pxiCompileGlobs(pxiSavedExcludes(root))
	if len(exc) == 0 {
		return res
	}
	kept := res[:0]
	for _, r := range res {
		if !pxiAnyHit(exc, r.Path) {
			kept = append(kept, r)
		}
	}
	return kept
}

// handlePxiSearchExclude reads (GET) or changes (POST {add, remove}) the saved
// exclude patterns of this workspace.
func (s *Server) handlePxiSearchExclude(w http.ResponseWriter, r *http.Request) {
	root := s.ix.Root()
	if r.Method != http.MethodPost {
		pats := pxiSavedExcludes(root)
		if pats == nil {
			pats = []string{}
		}
		writeJSON(w, map[string]any{"patterns": pats})
		return
	}
	if !localPost(w, r) {
		return
	}
	var b struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if !pxiReadBody(w, r, &b) {
		return
	}
	pxiExcludeMu.Lock()
	defer pxiExcludeMu.Unlock()
	f := pxiExcludeRead()
	pats := f.Exclude[root]
	drop := map[string]bool{}
	for _, p := range b.Remove {
		drop[strings.TrimSpace(p)] = true
	}
	kept := pats[:0:0]
	have := map[string]bool{}
	for _, p := range pats {
		if !drop[p] && !have[p] {
			kept = append(kept, p)
			have[p] = true
		}
	}
	for _, p := range b.Add {
		p = strings.TrimSpace(p)
		if p == "" || have[p] || len(p) > 300 || strings.ContainsAny(p, "\n\r") {
			continue
		}
		if len(kept) >= pxiExcludeMaxPatterns {
			fail(w, http.StatusBadRequest, "too many exclude patterns")
			return
		}
		kept = append(kept, p)
		have[p] = true
	}
	if len(kept) == 0 {
		delete(f.Exclude, root)
	} else {
		f.Exclude[root] = kept
	}
	order := f.Order[:0:0]
	for _, k := range f.Order {
		if k != root && f.Exclude[k] != nil {
			order = append(order, k)
		}
	}
	if len(kept) > 0 {
		order = append(order, root)
	}
	for len(order) > pxiExcludeMaxRoots {
		delete(f.Exclude, order[0])
		order = order[1:]
	}
	f.Order = order
	data, _ := json.MarshalIndent(f, "", "  ")
	if err := os.MkdirAll(filepath.Dir(pxiExcludePath()), 0o700); err == nil {
		err = os.WriteFile(pxiExcludePath(), data, 0o600)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if kept == nil {
		kept = []string{}
	}
	writeJSON(w, map[string]any{"patterns": kept})
}
