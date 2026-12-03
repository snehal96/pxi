// web/src/pxi-reject.js
// pxi: Reject… on each hunk of uncommitted agent work (the working tree, a
// worktree, a /pxi:review session, a review checkpoint). It asks why, undoes
// the hunk in the working tree and queues the hunk and the reason for the
// agent in that repository (fork_feedback.go), which gets it through its pxi
// hooks. The form is built on click and removed when done.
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

function rejForm(head) {
  head.parentElement?.querySelector('.pxi-reject-form')?.remove();
  const form = document.createElement('form');
  form.className = 'pxi-reject-form';
  const input = document.createElement('input');
  input.type = 'text';
  input.maxLength = 2000;
  input.placeholder = 'Why? The agent reads this (optional)';
  input.setAttribute('aria-label', 'Reason for rejecting this change');
  const ok = document.createElement('button');
  ok.type = 'submit';
  ok.className = 'diff-hunk-btn diff-hunk-discard';
  ok.textContent = 'Reject';
  const cancel = document.createElement('button');
  cancel.type = 'button';
  cancel.className = 'diff-hunk-btn';
  cancel.textContent = 'Cancel';
  form.append(input, ok, cancel);
  head.after(form);
  input.focus();
  cancel.addEventListener('click', () => form.remove());
  input.addEventListener('keydown', e => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); form.remove(); }
    e.stopPropagation(); // keep diff and vim keys out of the field
  });
  form.addEventListener('submit', async e => {
    e.preventDefault();
    const d = doc_();
    if (!d || !head._hunk) return;
    ok.disabled = true;
    try {
      const j = await apiPostJson('/api/pxi/hunk/reject', { path: d.path, hunk: serializeHunk(head._hunk), reason: input.value });
      form.remove();
      showToast('✓', j.queued
        ? 'Rejected and undone. The agent in ' + j.repo + ' gets your note when it stops or with your next message.'
        : 'Rejected and undone.', 5000);
      if (d.diffRef) {
        // A snapshot range does not change: mark the hunk instead.
        head.classList.add('pxi-rejected');
        head.querySelector('.pxi-reject')?.replaceWith(Object.assign(document.createElement('span'), { className: 'pxi-rejected-tag', textContent: 'Rejected' }));
      } else {
        syncDiffView(true);
      }
    } catch (err) {
      ok.disabled = false;
      showToast('!', 'Reject failed: ' + (err.message || 'unknown error'), 6000);
    }
  });
}

export function initReject() {
  document.addEventListener('click', e => {
    const b = e.target.closest?.('[data-pxi-reject]');
    if (!b) return;
    e.stopPropagation();
    const head = b.closest('.diff-hunk-head');
    if (head) rejForm(head);
  }, true);
}
