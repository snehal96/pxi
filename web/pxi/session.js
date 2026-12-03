// web/pxi/session.js: a coding agent session's changes (Claude Code, Codex, Gemini CLI), opened from the session
// itself (the pxi plugin's /pxi:review runs `pxi --claude-session open`, which
// opens a pxi:// link). The Mac app loads this script on the first such link
// (macos/Sources/BrowserWindow.swift runSession), so pages that never show a
// session don't carry it. Server side: fork_session.go.
// Not bundled: a plain script that sets window.pxiSession. Returns an error
// message for the app to show, or '' when the session is open.
(function () {
const sesSleep = ms => new Promise(done => setTimeout(done, ms));
// A freshly loaded workspace is still starting: wait for its first tab (it
// opens the first changed file), up to 5 s.
async function sesWaitReady() {
  for (let t0 = Date.now(); Date.now() - t0 < 5000; await sesSleep(100)) {
    if (document.querySelector('#tabs .tab') || (document.querySelector('#tree .tr') && Date.now() - t0 > 1500)) return;
  }
}
const sesShowing = ref => document.querySelector('#tabs .tab.active .tab-ref')?.textContent === '@' + ref.slice(0, 7);

window.pxiSession = async function (id) {
  const { api, openFile, showToast } = window.pxiNative.lib;
  await sesWaitReady();
  let j;
  try {
    j = await api('/api/pxi/session', { id });
  } catch (e) {
    return e.message || String(e);
  }
  const at = new Date(j.at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  const since = j.since === 'head' ? 'since the last commit' : j.since === 'edit' ? 'since its first edit here, ' + at : 'since ' + at;
  const others = j.others ? '. ' + j.others + (j.others === 1 ? ' other file' : ' other files') +
    ' changed too, not by this session\'s edits' : '';
  const who = (j.agent || 'Claude') + ' session';
  if (!j.files.length) {
    showToast(who, 'No changes ' + since + others);
    return '';
  }
  const title = (j.title || 'session').length > 40 ? j.title.slice(0, 39) + '…' : (j.title || 'session');
  const label = (j.agent || 'Claude') + ': ' + title;
  const first = j.files.find(f => f.status !== 'D') || j.files[0];
  const open = () => openFile(first.path, { view: 'diff', ref: j.ref, base: j.base, turnFiles: j.files, turnLabel: label });
  await open();
  // The workspace's own start-up can still switch tabs once; take it back.
  for (let i = 0; i < 3; i++) {
    await sesSleep(500);
    if (!sesShowing(j.ref)) await open();
  }
  showToast(who, j.files.length + (j.files.length === 1 ? ' file' : ' files') + ' changed ' + since +
    (j.truncated ? ' (first ' + j.files.length + ' shown)' : '') + '. ]f / [f step through them' + others);
  return '';
};
})();
