# Codex and Gemini CLI in pxi

pxi works with three terminal agents: Claude Code ([its plugin](claude-plugin.md)),
OpenAI Codex and Google Gemini CLI. For each one, pxi can:

- **Review one session.** Open exactly what that session changed, as diffs, one window
  tab per repository it edited.
- **Send rejections back.** When you **Reject…** a hunk in pxi, the agent gets the
  hunk and your reason (see [Reject a change](#reject-a-change-and-tell-the-agent-why)).

Install the pxi Mac app first (see the [README](../../README.md#install)).

## Codex

### Install

```sh
codex plugin marketplace add snehal96/pxi
codex plugin add pxi@pxi
```

Then start Codex and run `/hooks` to review and trust pxi's four hooks. Codex runs no
plugin hook until you trust it, and asks again after an update changes one.

To use the copy that ships with your pxi app instead of GitHub:
`codex plugin marketplace add /Applications/pxi.app/Contents/Resources/agents`.

### Use

Ask Codex to "use pxi-review" (or type `$pxi-review`). Codex runs one pxi command, which
opens pxi on this session's changes and lists each repository with its file count.
The command reads `~/.pxi`, runs git and opens the app, so Codex may ask to run it
outside its sandbox.

## Gemini CLI

### Install

```sh
gemini extensions link /Applications/pxi.app/Contents/Resources/agents/gemini
```

The extension lives inside the app, so it updates when pxi does.

### Use

Type `/pxi:review` in the session. Gemini asks before running the command, then
repeats what pxi opened.

Google replaced Gemini CLI with Antigravity CLI for unpaid-tier and Google One users
in June 2026; this extension is for Gemini CLI.

## Reject a change and tell the agent why

In a diff of uncommitted work (the working tree, a worktree, a session from a review
command, a review checkpoint), each hunk has **Reject…**:

1. Click **Reject…** and type why (optional), then press Enter.
2. pxi undoes that hunk in the working tree (`git apply -R`). If the file changed
   since the diff was made, nothing is undone and pxi says so.
3. pxi queues the hunk and your reason for that repository.
4. The next agent session in that repository with a pxi plugin gets it:
   - **When it finishes its current turn** (Claude Code and Codex Stop hook, Gemini
     AfterAgent): it keeps going and deals with the rejection.
   - **Otherwise, with your next message** (Claude Code and Codex UserPromptSubmit,
     Gemini BeforeAgent).

Each note reaches one session once. Notes are kept in `~/.pxi/feedback` (readable by
you only), at most 30 per repository, and dropped after a day.

## How it works

| Hook | Claude Code | Codex | Gemini CLI | What pxi does |
|---|---|---|---|---|
| Session start | SessionStart | SessionStart | SessionStart | Snapshots the repository as a git tree object |
| Before an edit | PreToolUse: Edit, Write… | PreToolUse: apply_patch | BeforeTool: write_file, replace | Snapshots a repository the first time the session edits there |
| Turn ends | Stop | Stop | AfterAgent | Hands over rejected changes |
| You send a message | UserPromptSubmit | UserPromptSubmit | BeforeAgent | Hands over rejected changes |

The review command opens `pxi://session?id=…`. pxi shows the files the session's edit
tools touched, read from its transcript (`~/.codex/sessions/…/rollout-*.jsonl`, Gemini's
chat log), diffed from each repository's snapshot to now. Codex and Gemini cannot always
name their session to the command, so pxi takes the newest session of that agent
recorded for the current folder.

Nothing leaves your Mac, and the snapshots add no branches or commits to your
repositories (see [Privacy and safety](claude-plugin.md#privacy-and-safety)).
