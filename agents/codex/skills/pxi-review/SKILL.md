---
name: pxi-review
description: Open this Codex session's changes in pxi, the Mac review app for coding agents. Use only when the user asks to review this session in pxi, or types $pxi-review.
---

Run this one command and nothing else. It reads `~/.pxi`, runs git in the
repositories this session worked in and opens the pxi app, so run it outside the
sandbox (ask for escalated permissions) if the sandbox blocks it:

```sh
for p in /Applications/pxi.app/Contents/Resources/pxi "$HOME/Applications/pxi.app/Contents/Resources/pxi" "$(command -v pxi)"; do [ -x "$p" ] && exec "$p" --agent-session codex open "${CODEX_THREAD_ID:-latest}"; done; echo "pxi is not installed: curl -fsSL https://raw.githubusercontent.com/snehal96/pxi/master/macos/get.sh | bash"
```

Then repeat its output to the user as it is (keep the list, if any). Do not
change any files and do nothing else.
