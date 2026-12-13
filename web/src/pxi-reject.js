// web/src/pxi-reject.js
// pxi: Reject… on each hunk of uncommitted agent work (the working tree, a
// worktree, a /pxi:review session, a review checkpoint). It asks why, undoes
// the hunk in the working tree and queues the hunk and the reason for the
// agent in that repository (fork_feedback.go), which gets it through its pxi
// hooks. The form (web/pxi/reject.js) loads on the first click.
// Styles: web/pxi/shell.css. Top-level names are prefixed rej (Node fallback bundler).
import { doc_, apiPostJson } from './state.js';
import { showToast } from './ui.js';
import { serializeHunk, syncDiffView } from './diff.js';

const rejSkip = p => p.startsWith('@ssh/') || p.startsWith('@scratch/');

// Called by diff.js for each hunk header. canAct: px0 offers Stage/Discard here
// (a working-tree diff). A snapshot range (diffBase..diffRef) is agent work
// that is still uncommitted too: a session, a checkpoint, a thread turn.
export function pxiRejectButton(el, canAct) {
  const d = doc_();
  if (!d || rejSkip(d.path) || !(canAct || (d.diffRef && d.diffBase))) return;
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'diff-hunk-btn diff-hunk-discard pxi-reject';
  b.dataset.pxiReject = '1';
  b.title = 'Undo this hunk and tell the agent why';
  b.textContent = 'Reject…';
  el.append(b);
}

export function initReject() {
  document.addEventListener('click', e => {
    const b = e.target.closest?.('[data-pxi-reject]');
    if (!b) return;
    e.stopPropagation();
    const head = b.closest('.diff-hunk-head');
    if (!head) return;
    // The form loads on first use (web/pxi/reject.js).
    const run = () => window.pxiReject(head, { doc_, apiPostJson, showToast, serializeHunk, syncDiffView });
    if (window.pxiReject) return run();
    const s = document.createElement('script');
    s.src = 'static/pxi/reject.js';
    s.onload = run;
    s.onerror = () => showToast('!', 'Could not load static/pxi/reject.js');
    document.head.append(s);
  }, true);
}
