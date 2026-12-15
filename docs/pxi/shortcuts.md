# Shortcuts

`⌘` is Cmd, `⌥` Option, `⌃` Control, `⇧` Shift.

## Added by pxi

| Keys | Action |
|---|---|
| `⌘O` | Open folder |
| `⌘⇧N` / `⌘T` | New window / new tab |
| `⌘⇧H` | Back to the workbench |
| `⌘Esc` | Show or hide the Claude tab |
| `⌥K` | Send the selected lines to Claude with a comment |
| `⌃\`` / `⌃⇧\`` | Toggle the terminal / open another one |
| `⌥⌘R` | Reload window (with the find bar open: Use Regular Expression) |
| `⇧⌥⌘R` | Restart window: a fresh page and folder server, other windows untouched |
| `⌘=` / `⌘-` / `⌘0` | Zoom |

### Find bar (`⌘F`)

The options VS Code's find bar has. They work while the bar is open.

| Keys | Action |
|---|---|
| `⌥⌘F` | Find and replace (opens the Replace row) |
| `⌥⌘C` / `⌥⌘W` / `⌥⌘R` | Match Case / Match Whole Word / Use Regular Expression |
| `⌥⌘L` | Find in Selection: only the lines selected when you pressed `⌘F` |
| `Enter` / `⇧Enter` | Next / previous match |
| `Tab` | Between Find and Replace |
| `Enter` in Replace, or `⇧⌘1` | Replace this match and go to the next |
| `⌥⌘Enter` | Replace All |
| `⌥⌘P` | Preserve Case: `foo`, `Foo` and `FOO` each get the replacement in their own case |

Replacing works in edit mode, and switches a file you are reading to edit mode
first. The file is not saved until `⌘S`, and `⌘Z` undoes a Replace All in one step.
With Use Regular Expression on, the replacement can use `$1`, `$<name>`, `$&`, `\n` and
`\t`. A pattern matches within one line.

## Commands (`⌘⇧P`)

| Command | Action |
|---|---|
| Review: Set Checkpoint / Clear Checkpoint | [Review checkpoint](review.md#review-checkpoint) |
| Preferences: Theme Follows macOS Light/Dark | Switch between pxi-light and pxi-dark with the system |
| Developer: Reload Window | Reload the page |
| Developer: Restart Window | Restart this window and its folder's server. If another window shows the same folder, only the page restarts |
| Developer: Restart All Windows | Restart the app, its servers and every window |

## From px0

| Keys | Action |
|---|---|
| `⌘P` | Quick Open (current and recent files first) |
| `⌘⇧F` | Search in files |
| `⌘F` / `⌘G` | Find in file / go to line |
| `⌘E` / `⌘S` | Edit / save |
| `⌘D` | Toggle diff |
| `[c` `]c` / `[f` `]f` | Previous / next change block, changed file |
| `F12` / `⇧F12` / `⌥⇧H` | Definition / references / calls |
| `⌥T` | Threads |
| `⌥M` | Markdown or table preview |
| `?` | All shortcuts |
