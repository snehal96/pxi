---
name: review
description: Open this session's changes in pxi, the review IDE. Shows a diff of every file this Claude Code session changed, in each repository it worked in.
disable-model-invocation: true
allowed-tools: Bash(*pxi-claude*)
---

!`"${CLAUDE_PLUGIN_ROOT}/bin/pxi-claude" open ${CLAUDE_SESSION_ID}`

Repeat the output above to the user as it is (keep the list, if any). Do nothing else.
