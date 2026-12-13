# pxi for Mac

A native window for pxi: the pxi server built from this repo, run by a small Swift
app (WKWebView, the engine Safari uses). No Electron, no browser tab.

## Build and install

```bash
macos/build.sh             # builds macos/dist/pxi.app (Apple silicon + Intel)
macos/build.sh --install   # and copies it to /Applications
```

Needs Go, Bun and the Xcode command line tools. The app is ad-hoc signed for
local use; on another Mac, right-click it and choose **Open** the first time.

## How it works

- pxi starts its bundled server as a workbench on `127.0.0.1:47770` with your login
  shell's environment, so `git`, `gh`, `claude`, `codex` and tokens such as
  `GITHUB_TOKEN` are found as in a terminal.
- If a pxi workbench is already running (the `pxi` CLI), the app uses it and leaves it
  running on quit. Otherwise quitting pxi stops the server and every workspace it opened.
- pxi pages open in pxi windows (as tabs); outside links open in your browser.
- Closing a window or quitting asks first when there are unsaved edits or an agent is
  still changing files.
- Log: `~/Library/Logs/pxi/pxi.log` (Help → Show Log).
- Updates (`Sources/Updater.swift`): a release build reads the repository's releases at
  launch and once a day. A newer `pxi-v*` release with a `pxi-mac.zip` shows an
  **Update** button in the title bar, renames **pxi → Check for Updates…** to
  **Install pxi <version>…** and posts one notification. **Install and Restart**
  checks the zip against its `.sha256`, the bundle id, version and signature, then
  swaps it in on restart. Builds from source (`build.sh` without `PXI_UPDATES=auto`)
  check only from the menu, since a release may be older than your code.
  `defaults write dev.snehal96.pxi pxi.checkForUpdates -bool false` stops the daily check.

## Opening folders

**File → Open Folder…** (Cmd+O), drop a folder on the Dock icon, or from a terminal:

```bash
open -a pxi ~/code/platform
```

## Shortcuts

Every in-page shortcut works; the page gets each key before the menu. The app adds:

| Keys | Action |
|---|---|
| Cmd+O | Open folder |
| Cmd+T | New tab |
| Cmd+Shift+N | New window |
| Cmd+Shift+W | Close window (Cmd+W closes the file tab) |
| Cmd+Shift+H | Back to the workbench |
| Cmd+Option+R | Reload page |
| Cmd+Option+Shift+R | Restart this window and its folder's server; other windows keep running |
| Cmd+= / Cmd+- / Cmd+0 | Zoom |
| Ctrl+` / Ctrl+Shift+` | Toggle the terminal / open another one |
| Cmd+Esc | Show or hide the Claude tab |
| Alt+K | Send the selected lines (or the current line) to Claude with a comment |

## Testing

`PXI_SNAPSHOT=<dir> open --env PXI_SNAPSHOT=<dir> macos/dist/pxi.app` saves a PNG of
every page it loads into `<dir>`, for checking the app from scripts.
