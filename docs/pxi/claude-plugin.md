# Review a Claude Code session in pxi

The pxi plugin for Claude Code adds one command, `/pxi:review`. Run it inside any
Claude Code session and pxi opens what **that session** changed: a diff of every file
it edited since it started, committed or not, one file after another. A session that
works in several repositories gets one window tab per repository it changed.

It works in Claude Code in a terminal and in the Code tab of the Claude desktop app.
Codex and Gemini CLI have the same review: see [agents.md](agents.md).

## Install

1. Install the pxi Mac app (see the [README](../../README.md#install)).
2. In Claude Code, run:

   ```
   /plugin install pxi --marketplace snehal96/pxi
   ```

   On Claude Code older than 2.1.275, add the marketplace first:
   `/plugin marketplace add snehal96/pxi`, then `/plugin install pxi@pxi`.

3. Start a new session. Sessions that were already running when you installed the
   plugin show their changes since the last commit instead.

## Use

Type `/pxi:review` in the session. pxi opens (or comes to the front) with:

- the session's first changed file as a diff, labelled **Claude: <session title>**;
- `]f` / `[f` (or ‹ ›) to step through the session's other files, `✓ Viewed` to mark
  them;
- a note when other files changed in the folder too (shell commands, you, another
  agent): those are left out of the list.

Run `/pxi:review` again to refresh the view after the session has changed more.

### Sessions that work in several repositories

One window opens, with a native window tab per repository that has changes from the
session; repositories it only read are left out. The reply in Claude Code lists each
one with its file count. Each tab shows the changes since the session first reached
that repository: since the start for the folder it started in, since just before its
first edit for any other.

Two things it cannot show:

- Files changed only by shell commands in a repository the session never edited with
  its file tools: pxi never learns that repository was involved.
- Files outside any git repository: there is nothing to diff against. The reply lists
  them instead.

## How it works

| Step | What happens |
|---|---|
| Session starts | The plugin's SessionStart hook runs `pxi --claude-session start`. It snapshots the working tree as a git tree object (the same way as the review checkpoint: a throwaway copy of the index, your staging untouched) and writes `~/.pxi/claude-sessions/<session id>.json`. |
| Before each edit | A PreToolUse hook on Edit, MultiEdit, Write and NotebookEdit runs `pxi --claude-session touch`. The first time the session is about to edit a file in a repository it has no snapshot of, that repository is snapshotted and added to the record. Every later edit there is one `git rev-parse` and nothing else. |
| Turn ends, or you send a message | Stop and UserPromptSubmit hooks run `pxi --claude-session feedback`. If you rejected changes in pxi for this repository ([Reject…](agents.md#reject-a-change-and-tell-the-agent-why)), Claude gets each hunk and your reason, once. Otherwise they print nothing. |
| `/pxi:review` | Runs `pxi --claude-session open <session id>`. It works out which recorded repositories have changes and opens the link `pxi://session?id=<session id>&repo=<n>…` for those. |
| pxi | Reads the record to find each folder, opens it in a window tab, and diffs its snapshot against the working tree now, limited to the files the session's Edit and Write tools touched (read from its transcript, subagents included). |

## Privacy and safety

- Nothing leaves your Mac. The record holds each folder, its snapshot hash, the time
  and the transcript's path.
- A `pxi://` link carries only a session id and positions in its record. pxi opens a
  folder only if a session record for that id lists it, and only the hooks write
  those, so a web page cannot make pxi open a folder of its choosing.
- The snapshot is an unreferenced git object: no branches, refs or commits are added
  to your repository, and git's own garbage collection removes it after its usual
  grace period (two weeks by default). Records are capped at the newest 300.
- Without pxi installed the hooks do nothing, and `/pxi:review` says how to install it.
