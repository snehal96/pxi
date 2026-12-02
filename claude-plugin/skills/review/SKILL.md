---
name: review
description: Open this session's changes in pxi, the review IDE. Shows a diff of every file this Claude Code session changed since it started.
disable-model-invocation: true
allowed-tools: Bash(*pxi-claude*)
---

!`"${CLAUDE_PLUGIN_ROOT}/bin/pxi-claude" open ${CLAUDE_SESSION_ID}`

Repeat the line above to the user in one short sentence. Do nothing else.
