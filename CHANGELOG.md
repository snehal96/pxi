# What pxi adds to px0

pxi is a soft fork of [px0](https://github.com/px0-ai/px0). This page lists what pxi
has built on top of it, grouped by area. Newest work comes first in each group.

## Claude Code, Codex and Gemini CLI

- **Codex and Gemini CLI.** The same session review as `/pxi:review`: a Codex plugin
  with a `pxi-review` skill, and a Gemini CLI extension with `/pxi:review`.
- **Reject, with a reason.** **Reject…** on a hunk undoes it and hands the hunk and
  your reason to the agent in that repository (Claude Code, Codex or Gemini CLI), when
  it finishes its turn or with your next message.
- **`/pxi:review` plugin.** One command inside a Claude Code session opens what that
  session changed, committed or not, as a diff in pxi.
- **Across repositories.** A session that edits several repositories gets one window
  tab per repository it changed; files outside any repository are listed.
- **Claude tab.** Claude Code sessions for the repo and each worktree inside pxi, with
  edits approved as diffs, a Chrome switch per message, readable browser actions and
  Always allow on approvals.
- **Terminal Claude as IDE.** `claude` in a terminal connects to pxi; its edits open
  as diff cards in the Claude tab.
- **Review → Claude.** Send lines from any file or worktree diff to that worktree's
  Claude session (`⌥K`).
- **Threads and AI edits** run as the repo's Claude account, with one entry per
  logged-in account.
- **Notifications.** A Mac notification when a session needs you or finishes, and a
  Dock badge with the count waiting.
- **Lighter panel.** It keeps the newest 400 rows and streams without rewriting them.

## Worktrees and review

- **Every worktree in one window.** Each worktree's changes, and the files more than
  one of them touched, in a collapsible overlap box.
- **New worktree with Claude, and Ship.** Start a worktree with Claude on a task;
  Ship asks that Claude to commit, push and open a PR.
- **Worktree housekeeping.** The open checkout is listed first; right-click to hide or
  delete a worktree; an emptied worktree folder does not count as a change.
- **Review checkpoint.** Mark "now" and see every file changed after it.
- **Review walkthrough.** Readable cards, rules for Python and TypeScript, per
  worktree, working inside px0's redesigned Review mode.
- **Edit from the Worktrees view.** Editing a file there edits the right checkout.
- **Whole file from the Worktrees view.** `⌥`-click a changed file, or right-click →
  Open File, to read all of it rather than its diff.

## Editing

- **Notes pane.** A Notes icon in the right bar lists every scratch note; give one a
  title, open it, or **Save as…**. `⌘S` in a note opens the Save dialog, and once the
  file is saved the note is removed from Notes.
- **Scratch notes.** `⌘N` opens an empty note for pasted text or quick notes, saved as
  you type to `~/.pxi/scratch`, outside every repo. **Scratch: Open Note…** in the
  palette lists them.
- **Edit mode keeps syntax colours** and gains VS Code's line keys: `⌘/`, `⌥↑↓`,
  `⇧⌥↑↓`, `⇧⌘K`, `⌘]` / `⌘[`.
- **HTML preview** for `.html` files, sandboxed and loaded only when used.

## Search and files

- **Find bar options, as in VS Code.** Next to Match Case: Match Whole Word (`⌥⌘W`),
  Use Regular Expression (`⌥⌘R`), Find in Selection (`⌥⌘L`), and a Replace row
  (`⌥⌘F`) with Preserve Case, Replace and Replace All. Matches that cross syntax
  colours, such as `foo(`, are highlighted whole, and `Enter` moves one match, not two.
- **Search view** in the left sidebar, VS Code style, with replace, include and
  exclude globs, and saved excludes.
- **Quick Open** shows recent files first and finds gitignored files such as `.env`
  and local config.
- **New files appear by themselves.** Files made by agents or scripts join the
  explorer and Quick Open without a reindex.
- **Ignore from the explorer.** Add a file to `.gitignore`, ignore it on this Mac
  only, or stop ignoring it.
- **Explorer** indent guides, with files lined up under sibling folders.

## Source control, terminal and remote

- **3-way merge view** for a file with conflicts: Current, Result and Incoming side by
  side, with the common ancestor, Accept Current / Incoming / Both, and Complete
  Merge to save and mark it resolved. A toolbar toggle switches back to the text
  with conflict markers.
- **Source Control** laid out like VS Code: history, branches, stashes, remotes and
  tags.
- **Terminal panel** (`` ⌃` ``) with shells in the workspace or any worktree.
- **Processes.** What each Claude session and terminal started, with ports, CPU,
  memory and Stop.
- **Remote (SSH).** Browse and read files on another machine over your SSH keys,
  read-only; change folder and go up.

## Mac app

- **Native app** around one Go binary in a WKWebView, with a VS Code-style title bar.
- **Windows and tabs.** New Window, native window tabs, Reload Window, and Restart Window
  (`⇧⌥⌘R`), which restarts one window and its folder's server and leaves the rest alone.
- **Comes back after sleep.** The workspace reconnects on its own.
- **Update notice.** When a newer release is out, an Update button in the title bar
  and a notification; Install and Restart downloads and checks it, then restarts into
  it with the same windows. Skip This Version, or pxi → Check for Updates….
- **Selecting and copying code.** `⌘A` and copy work in files opened from other worktrees
  and SSH remotes. A drag stays in the code (past the last line of a
  short file such as `.env` it runs to the end, and never takes the sidebar or status
  bar with it); line numbers stay out of copies; a selection scrolled out of view
  still copies its own lines; `⌘C` with nothing selected keeps the clipboard.
- **Open Folder…** uses the Finder folder picker.
- **One-command install** that fetches Xcode tools, Homebrew, Go and Bun, then builds
  and opens pxi.
- **App icon:** one repo fanning out into parallel worktrees.

## Look

- VS Code-style layout, with a left activity bar and a right one for px0's inspector
  panes.
- pxi themes that follow macOS light and dark.
- Command palette and Quick Open styled like VS Code, with key caps.
- Tip popups stay closed once dismissed.

## Memory, security and upkeep

- **Rule zero: never more memory than px0.** CI compares server memory, page heap, DOM
  size and bundle size against px0 on every build.
- **Lower idle memory.** Pooled gzip writers are freed when idle, and the Claude
  status check is kept out of page load.
- **Security.** Blocks DNS rebinding, cross-site writes and symlink escapes.
- **Upstream kept current.** A weekly sync with px0, merged when it fits, plus fixes
  for px0 bugs that affect pxi.
- **Docs and site.** pxi's own README, docs, website and Mac app releases.
