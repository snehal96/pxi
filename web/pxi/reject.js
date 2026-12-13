// web/pxi/reject.js: the Reject… form on a diff hunk (web/src/pxi-reject.js
// adds the buttons and loads this on the first click). Not bundled: a plain
// script that sets window.pxiReject. It asks why, undoes the hunk in the
// working tree and queues the hunk and the reason for the agent in that
// repository (fork_feedback.go).
(function () {
let doc_, apiPostJson, showToast, serializeHunk, syncDiffView;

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

window.pxiReject = (head, deps) => {
  ({ doc_, apiPostJson, showToast, serializeHunk, syncDiffView } = deps);
  rejForm(head);
};
})();
