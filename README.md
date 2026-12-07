<p align="center">
  <img src="site/img/icon.svg" alt="pxi icon" width="96" height="96">
</p>

<h1 align="center">pxi</h1>

<p align="center">
  <b>Your agents work in the terminal. Review their work in pxi.</b><br>
  Keep your coding agents in the terminal. pxi shows what each session changed, where
  agents collide, and sends your comments back, from one fast native Mac window.
</p>

<p align="center">
  <a href="https://snehal96.github.io/pxi/">Website</a> ·
  <a href="docs/pxi/README.md">Docs</a> ·
  <a href="CHANGELOG.md">What’s new</a> ·
  <a href="https://github.com/snehal96/pxi/releases/latest">Download</a>
</p>

<p align="center">
  Based on <a href="https://github.com/px0-ai/px0">px0</a>, Arpit Bhayani's in-browser review IDE.
</p>

<p align="center">
  <img src="site/img/worktrees.jpg" alt="pxi's Worktrees view: three agent worktrees with their changed files, a warning that orders.py changed in two of them, and that file's diff" width="900">
</p>

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/snehal96/pxi/master/macos/get.sh | bash
```

Installs the latest pxi.app into `/Applications` and opens it (Apple silicon and
Intel, macOS 13+). Run it again to update. Then open a repository with
**File → Open Folder…** (`⌘O`).

## Why pxi

Agents write code faster than anyone can read it. pxi is not another editor with an
agent inside; it is the window you keep open next to your agents, built for the reading:

- **Every worktree in one window.** What each agent changed, which files more than one
  of them touches, and a walkthrough of each change before you open a file.
- **Review checkpoint.** Mark "now"; every file an agent adds, edits or deletes after
  that gets a dot, committed or not.
- **Claude inside.** Claude Code sessions in an editor tab, with your own login and any
  of your Claude accounts. Its edits show as diffs to accept or reject.
- **Reject, with a reason.** **Reject…** on any hunk undoes it and hands the hunk and
  your reason to the agent working in that repository: Claude Code, Codex or Gemini
  CLI, when it finishes its turn or with your next message.
- **Review → agent.** Quote lines from any file or diff into that worktree's Claude
  with your comment (`⌥K`).
- **One command from your agent.** `/pxi:review` in Claude Code or Gemini CLI, or the
  `pxi-review` skill in Codex, opens exactly what that session changed. A session
  that worked in several repositories gets one window tab per repository. Install:
  Claude Code `/plugin install pxi --marketplace snehal96/pxi`
  ([details](docs/pxi/claude-plugin.md)); Codex `codex plugin marketplace add snehal96/pxi`
  then `codex plugin add pxi@pxi`; Gemini CLI
  `gemini extensions link /Applications/pxi.app/Contents/Resources/agents/gemini`
  ([details](docs/pxi/agents.md)).
- **Small enough to leave open.** A Swift window around one Go binary, no Electron
  and no JVM. pxi never uses more memory than px0, the engine it is built on; CI checks
  that on every commit.

**Memory with the same repository open, idle:**

| | Memory | vs pxi |
|---|---:|---:|
| **pxi** 0.1.21 | **~160 MB** | |
| VS Code 1.148, no extensions | ~955 MB | 6× |
| VS Code 1.148, 8 extensions | ~1.2 GB | 7.5× |
| IntelliJ IDEA 2026.3 | ~2.6 GB | 16× |

<sub>Measured on an M4 Pro MacBook (macOS 26.6), opening this repository (310 files)
in each app and waiting until it settled. Each number is the macOS memory footprint
added up over all of the app's processes: helpers, renderers, GPU and language
servers, and for pxi its WebKit processes. Your numbers will differ with the
repository and extensions; the gap will not close.</sub>

<table>
  <tr>
    <td width="50%"><img src="site/img/checkpoint.jpg" alt="Review checkpoint: dots on the three files changed since it was set; README.md, changed before it, has none"></td>
    <td width="50%"><img src="site/img/light.jpg" alt="pxi in its light theme, showing a worktree's new cancel endpoint as a diff"></td>
  </tr>
  <tr>
    <td align="center">Review checkpoint: dots on what changed since you looked</td>
    <td align="center">Light theme, or follow macOS light/dark</td>
  </tr>
</table>

## Why an IDE, when the agent writes the code?

More and more code is written from a terminal (Claude Code) or a chat window
(Claude Desktop), and some people now argue you don't need an IDE at all. For
*writing* code, they may be right. You still have to read what gets merged:

- **You are accountable for what merges, not for what you typed.** A terminal
  shows you a patch; it doesn't show you the file around it, who calls the function
  that changed, or whether three agents just edited the same module.
- **Parallel agents make review the bottleneck.** One session is easy to follow in a
  terminal. Five sessions in five worktrees are not. pxi puts all of them, their
  overlaps and what changed since you last looked into one window.
- **Review should go back to the agent, not into your hands.** pxi's comments
  (`⌥K`) and Threads send your feedback to the Claude that wrote the code, so you
  read and direct instead of fixing by hand.
- **An IDE you keep open has to be cheap.** If agents do the typing, the editor
  sits next to the terminal all day. That only works if it costs ~160 MB, not
  1–3 GB.

pxi is not trying to bring the old IDE back. It is the part of an IDE that still
matters when agents write the code: reading, navigating and judging it.

## What you get

| Area | What you get |
|---|---|
| **Worktrees** | All worktrees of a repo with their changes and overlaps; hide or delete stale ones; new worktree with Claude started on a task; **Ship** asks its Claude to commit, push and open a PR |
| **Review** | Split and unified diffs, hunk staging, Reject… with a reason sent back to the agent, viewed files, review checkpoint; Review mode (`⌘⇧V`) walks a change in chapters, with Guided, Risk and Files views, the symbols it touched and an AI audit; pull requests from GitHub, GitLab, Gitea/Forgejo and Bitbucket |
| **Claude** | Sessions per repo and worktree (`⌘Esc`), Threads with headless Claude on your subscription, one menu entry per logged-in Claude account, notifications and Dock badge when a session needs you; `/pxi:review` plugin for Claude Code, across every repository a session touched; the same review for Codex and Gemini CLI |
| **Source Control** | History, branches, stashes, remotes, tags, commit, push and pull; add files to `.gitignore` or ignore them on this Mac only |
| **Search** | Quick Open with recent files first (`⌘P`); a VS Code-style Search view (`⌘⇧F`) with include and exclude globs, saved excludes and replace; gitignored files findable on demand |
| **Navigation** | Symbols, go to definition, references and call hierarchy through language servers started on demand |
| **Small edits** | Syntax-coloured edit mode (`⌘E`) with VS Code's line keys: `⌘/` comment, `⌥↑↓` move, `⇧⌥↑↓` copy, `⇧⌘K` delete, `⌘]` / `⌘[` indent |
| **Scratch notes** | `⌘N` opens an empty note for pasted text or quick notes: no name to pick, saved as you type to `~/.pxi/scratch` (outside every repo), empty ones removed on close. The **Notes** pane in the right bar lists them and gives one a title; `⌘S` saves a note as a file and removes it from Notes |
| **Terminal & processes** | Shells in the repo or any worktree (`⌃\``); what each session started, with ports, CPU, memory and Stop |
| **Remote (SSH)** | Browse and read files on another machine over your SSH keys, read-only; saved and reconnected automatically |
| **Look** | VS Code-style layout, themes, follows macOS light/dark, explorer indent guides, HTML and Markdown preview |

The full list, with shortcuts: [docs/pxi](docs/pxi/README.md). Everything pxi adds to px0: [CHANGELOG.md](CHANGELOG.md).

**Left out on purpose.** pxi is a review tool: agents write the code and you change
it by hand only a little. So it has no multi-cursor editing, debugger or extension
marketplace. Use your editor of choice for those; pxi will happily run next to it.

## Other ways to install

**Zip:** download `pxi-mac.zip` from
[Releases](https://github.com/snehal96/pxi/releases/latest), unzip, move pxi.app to
Applications, then right-click it and choose **Open** the first time (the app is not
notarized yet).

**From source:** builds with Go, Bun and the Xcode command line tools, installing
any that are missing.

```bash
bash -c "$(curl -fsSL https://raw.githubusercontent.com/snehal96/pxi/master/macos/install.sh)"
```

**Command line / browser (macOS, Linux):**

```bash
make build && install pxi ~/.local/bin/
pxi                                    # the workbench in your browser
pxi ~/code/project                     # one folder
pxi https://github.com/owner/repo/pull/123
```

Open folders with **File → Open Folder…** (`⌘O`), by dropping one on the Dock icon,
or `open -a pxi ~/code/project`. Settings live in `~/.pxi/settings.json`.

## FAQ

**Do I need an API key?**
No. pxi runs the `claude` command you already use, signed in with your own Claude
subscription. If you have several Claude accounts, each logged-in one shows up as a
choice.

**Does pxi send my code anywhere?**
Not by itself. Its server listens on `127.0.0.1` only, telemetry is off in pxi's builds,
and the one outside request it makes at start is for the code font (Google Fonts).
Code leaves your Mac only through things you start: Claude when you message it, your git
host when you push or open a pull request, and the SSH host you connect to in Remote.

**Why does macOS say it can't verify the developer?**
The app is signed but not yet notarized by Apple. Installing with the `curl` command
usually avoids the prompt; with the zip, right-click pxi.app and choose **Open** the
first time.

**Does it work without Claude?**
Yes. Worktrees, diffs, the review checkpoint, Source Control, search, the terminal and
Remote all work on their own. Claude sessions, Threads and Ship need `claude` installed;
Threads can also use Codex, Gemini CLI, Cursor Agent and others. Session review and Reject work with Codex and Gemini CLI too ([details](docs/pxi/agents.md)).

**How is it different from Zed, Cursor or VS Code?**
They are editors with an agent inside: the place where code gets written. pxi is the
place where it gets checked. Your agents keep running in the terminal; pxi shows every
worktree's changes and where they overlap, what one session changed, what changed
since you last looked, and sends your review comments straight back to the agent that
wrote the code. Keep your editor if you like it; pxi sits next to it. It also uses
about a sixth of VS Code's memory (see [Why pxi](#why-pxi)).

## Security

pxi listens on `127.0.0.1` only, refuses requests addressed to another host name
(DNS rebinding) and writes from other websites, never follows a symlink out of the
folder you opened, and never sends saved tokens back to the page. Details:
[MAINTAINING.md](MAINTAINING.md#security-fixes-pxi-carries-fork_securitygo).

## Contributing

pxi is a soft fork of px0 that merges upstream weekly. Read
[MAINTAINING.md](MAINTAINING.md) and [CLAUDE.md](CLAUDE.md) before changing code.

## Acknowledgements

pxi is built on [px0](https://github.com/px0-ai/px0) by Arpit Bhayani, used under the
MIT License; see [LICENSE](LICENSE). px0's own documentation, which still describes
the engine underneath, is in [docs/](docs/README.md).
