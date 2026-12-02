# Review a Claude Code session in pxi

The pxi plugin for Claude Code adds one command, `/pxi:review`. Run it inside any
Claude Code session and pxi opens what **that session** changed: a diff of every file
it edited since it started, committed or not, one file after another.

It works in Claude Code in a terminal and in the Code tab of the Claude desktop app.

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

## How it works

| Step | What happens |
|---|---|
| Session starts | The plugin's SessionStart hook runs `pxi --claude-session start`. It snapshots the working tree as a git tree object (the same way as the review checkpoint: a throwaway copy of the index, your staging untouched) and writes `~/.pxi/claude-sessions/<session id>.json`. |
| `/pxi:review` | Runs `pxi --claude-session open <session id>`, which opens the link `pxi://session?id=<session id>`. |
| pxi | Reads the record to find the folder, opens it, and diffs the start snapshot against the working tree now, limited to the files the session's Edit and Write tools touched (read from its transcript, subagents included). |

## Privacy and safety

- Nothing leaves your Mac. The record holds the folder, the snapshot hash, the time
  and the transcript's path.
- A `pxi://` link carries only a session id. pxi opens a folder only if a session
  record for that id exists, and only the hook writes those, so a web page cannot make
  pxi open a folder of its choosing.
- The snapshot is an unreferenced git object: no branches, refs or commits are added
  to your repository, and git's own garbage collection removes it after its usual
  grace period (two weeks by default). Records are capped at the newest 300.
- Without pxi installed the hook does nothing, and `/pxi:review` says how to install it.
