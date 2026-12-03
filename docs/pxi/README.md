# pxi documentation

pxi is a review IDE for parallel coding agents: several Claude Code sessions, each in
its own git worktree, read and shipped from one native Mac window. These pages cover
what pxi adds. The editor, search, git and pull-request engine underneath is px0's,
documented in [../README.md](../README.md).

| Guide | What it covers |
|---|---|
| [Getting started](getting-started.md) | Install, open a folder, the layout, first review |
| [Worktrees](worktrees.md) | Every worktree in one view, overlaps, new worktree with Claude, Ship, hide and delete |
| [Reviewing agent changes](review.md) | Diffs, viewed files, review checkpoint, walkthrough, review → agent |
| [Claude in pxi](claude.md) | Claude sessions, Threads with headless Claude, accounts, notifications |
| [Review a Claude Code session](claude-plugin.md) | The Claude Code plugin: `/pxi:review` opens what one session changed |
| [Codex, Gemini CLI and Reject](agents.md) | The same review for Codex and Gemini CLI; reject a hunk and the agent gets your reason |
| [Remote (SSH)](remote-ssh.md) | Browse and read files on another machine |
| [Shortcuts](shortcuts.md) | Every key pxi adds, and the main px0 ones |
| [Memory budget](../../MAINTAINING.md) | Why pxi never uses more memory than px0, and how that is checked |
