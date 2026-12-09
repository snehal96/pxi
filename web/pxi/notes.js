// web/pxi/notes.js: the Notes pane in the right bar (a list of scratch notes,
// a title for each, Save as…) and ⌘S in a note. web/src/pxi-scratch.js loads
// this the first time the pane opens or ⌘S is pressed in a note, so pages that
// never use them don't carry it. Server side: fork_scratch.go; the Mac Save
// panel: macos/Sources/NoteSave.swift.
// Not bundled: a plain script that sets window.pxiNotes. The list is built
// when the pane shows and dropped when another pane does.
(function () {
let L = null;          // what pxi-scratch.js hands over (api, tabs, the pane…)
let notesOn = false;   // the pane is the right inspector's current tab
let notesTimer = 0;

const ICON = {
  title: '<path d="M3 13h2.5L13 5.5 10.5 3 3 10.5z"/><path d="M9.5 4l2.5 2.5"/>',
  save: '<path d="M3 2.5h8l2.5 2.5v8.5h-10.5z"/><path d="M5.5 2.5v3.5h5v-3.5M5.5 13.5v-4h5v4"/>',
  trash: '<path d="M2.5 4.5h11M6 4.5v-2h4v2M4 4.5l.7 9h6.6l.7-9M6.7 7v4.5M9.3 7v4.5"/>',
};
const icon = (act, label, paths) => '<button class="pxi-note-btn" data-act="' + act + '" title="' + label + '" aria-label="' + label + '">' +
  '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round">' + paths + '</svg></button>';

const untitled = n => /^Untitled-\d+\.txt$/.test(n.name);
const label = n => untitled(n) ? (n.title || 'Empty note') : n.name.replace(/\.txt$/, '');

function ago(ms) {
  const s = Math.max(0, (Date.now() - ms) / 1000);
  if (s < 60) return 'just now';
  if (s < 3600) return Math.floor(s / 60) + ' min ago';
  if (s < 86400) return Math.floor(s / 3600) + ' h ago';
  return new Date(ms).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

const listEl = () => L.pane.querySelector('.pxi-notes-list');

async function draw() {
  const list = listEl();
  if (!list || !notesOn) return;
  const { esc } = L;
  let notes;
  try {
    notes = (await L.api('/api/pxi/scratch')).notes || [];
  } catch (err) {
    list.innerHTML = '<div class="hint">Could not list notes: ' + esc(err.message || 'unknown error') + '</div>';
    return;
  }
  if (!notesOn) return;
  if (!notes.length) {
    list.innerHTML = '<div class="hint">No notes yet. Press ⌘N, or New, to start one. Notes save as you type; ⌘S saves one as a file.</div>';
    return;
  }
  const open = L.doc_()?.path;
  list.innerHTML = notes.map(n =>
    '<div class="pxi-note' + (n.path === open ? ' active' : '') + '" data-path="' + esc(n.path) + '" data-name="' + esc(n.name) + '">' +
      '<button class="pxi-note-open" title="Open ' + esc(n.name) + '">' +
        '<span class="pxi-note-title">' + esc(label(n)) + '</span>' +
        '<span class="pxi-note-sub">' + esc(untitled(n) ? n.name : (n.title || 'Empty')) + '</span>' +
      '</button>' +
      '<span class="pxi-note-when">' + esc(ago(n.mtime)) + '</span>' +
      '<span class="pxi-note-acts">' +
        icon('rename', 'Give this note a title', ICON.title) +
        icon('saveas', 'Save as a file (⌘S); the note is then removed', ICON.save) +
        icon('delete', 'Move this note to the Trash', ICON.trash) +
      '</span>' +
    '</div>').join('');
}

function soon() {
  if (!notesOn) return;
  clearTimeout(notesTimer);
  notesTimer = setTimeout(draw, 600);
}

function show() {
  notesOn = true;
  if (!L.pane.firstChild) {
    L.pane.innerHTML = '<div class="inspector-bar pxi-notes-bar"><span class="inspector-sym-title">Saved as you type</span>' +
      '<button class="mini" data-act="new" title="New note (⌘N)">New</button></div>' +
      '<div class="panel-body pxi-notes-list"></div>';
  }
  draw();
}

function hide() {
  notesOn = false;
  clearTimeout(notesTimer);
  L.pane.replaceChildren();
}

function onClick(e) {
  const act = e.target.closest('[data-act]')?.dataset.act;
  const row = e.target.closest('.pxi-note');
  if (act === 'new') return L.scrNewNote();
  if (!row) return;
  if (act === 'rename') return renameStart(row);
  if (act === 'saveas') return saveAs(row.dataset.path);
  if (act === 'delete') return remove(row.dataset.path);
  if (e.target.closest('.pxi-note-open')) L.openFile(row.dataset.path);
}

function renameStart(row) {
  const title = row.querySelector('.pxi-note-title');
  if (!title || row.querySelector('input')) return;
  const input = document.createElement('input');
  input.className = 'pxi-note-input';
  input.spellcheck = false;
  input.placeholder = 'Title';
  input.value = /^Untitled-\d+\.txt$/.test(row.dataset.name) ? '' : row.dataset.name.replace(/\.txt$/, '');
  title.replaceWith(input);
  input.focus();
  input.select();
  let done = false;
  const finish = async ok => {
    if (done) return;
    done = true;
    const t = input.value.trim();
    if (ok && t) await rename(row.dataset.path, t);
    draw();
  };
  input.addEventListener('keydown', e => {
    e.stopPropagation();
    if (e.key === 'Enter') finish(true);
    else if (e.key === 'Escape') finish(false);
  });
  input.addEventListener('blur', () => finish(true));
  input.addEventListener('click', e => e.stopPropagation());
}

// The open tabs showing note `path`, last first (closing shifts the rest).
const tabsOf = path => L.S.tabs.map((d, i) => d.path === path ? i : -1).filter(i => i >= 0).reverse();

async function rename(path, title) {
  const d = L.S.tabs.find(t => t.path === path);
  if (d && d.editContent != null) await L.scrWrite(d);
  let j;
  try {
    j = await L.apiPostJson('/api/pxi/scratch', { action: 'rename', path, title });
  } catch (err) {
    L.showToast('!', 'Could not rename: ' + (err.message || 'unknown error'));
    return;
  }
  if (j.path === path) return;
  const open = tabsOf(path);
  const wasActive = L.doc_()?.path === path;
  for (const i of open) L.closeTab(i);
  if (open.length && wasActive) await L.openFile(j.path, { view: 'source' });
}

// Delete: the note goes to the Trash (an empty one is just removed), and its
// open tabs close without saving it back.
async function remove(path) {
  for (const i of tabsOf(path)) {
    L.scrTimers.delete(path);
    if (L.S.tabs[i]) L.S.tabs[i].editContent = null;
    L.closeTab(i);
  }
  try {
    const j = await L.apiPostJson('/api/pxi/scratch', { action: 'delete', path });
    L.showToast('✓', j.where === 'trash' ? 'Note moved to the Trash.' : 'Note deleted.');
  } catch (err) {
    L.showToast('!', 'Could not delete: ' + (err.message || 'unknown error'));
  }
  draw();
}

// ⌘S in a note: Save As. The note's text is written first, so what is saved
// is what you see.
async function saveAs(path) {
  const d = L.S.tabs.find(t => t.path === path);
  if (d && d.editContent != null) await L.scrWrite(d);
  if (d?.dirty) return; // the write failed and said so
  const name = path.slice(L.prefix.length);
  let note = null;
  try {
    note = ((await L.api('/api/pxi/scratch')).notes || []).find(n => n.path === path);
  } catch {}
  if (note && !note.size) {
    L.showToast('i', 'This note is empty: nothing to save.');
    return;
  }
  const suggested = note && untitled(note) && note.title
    ? (note.title.replace(/[^A-Za-z0-9 ._-]+/g, '-').replace(/^[^A-Za-z0-9]+|[ .\-_]+$/g, '').slice(0, 60) || 'note') + '.txt'
    : name;
  const bridge = window.webkit?.messageHandlers?.pxi;
  if (bridge && window.pxiNative) {
    window.pxiNative.noteSaved = saved;
    bridge.postMessage({ type: 'saveNote', name, suggested, dir: L.S.meta?.root || '' });
    return;
  }
  const dest = prompt('Save this note as (a path in this workspace). The note is removed once saved.', suggested);
  if (!dest) return;
  try {
    const j = await L.apiPostJson('/api/pxi/scratch', { action: 'saveas', path, dest });
    saved(name, (L.S.meta?.root || '').replace(/\/+$/, '') + '/' + j.path, '');
  } catch (err) {
    L.showToast('!', 'Not saved: ' + (err.message || 'unknown error'));
  }
}

// The file is written and the note deleted (or err says why not).
function saved(name, path, err) {
  if (err) {
    L.showToast('!', 'Not saved: ' + err);
    return;
  }
  const note = L.prefix + name;
  const wasActive = L.doc_()?.path === note;
  for (const i of tabsOf(note)) {
    L.scrTimers.delete(note);
    if (L.S.tabs[i]) L.S.tabs[i].editContent = null; // on disk elsewhere now: closing must not drop or save it
    L.closeTab(i);
  }
  const root = (L.S.meta?.root || '').replace(/\/+$/, '');
  const inside = root && path.startsWith(root + '/');
  L.showToast('✓', 'Saved ' + (inside ? path.slice(root.length + 1) : path) + '; the note is removed from Notes.');
  if (inside && wasActive) L.openFile(path.slice(root.length + 1));
  soon();
}

window.pxiNotes = {
  init(lib) {
    L = lib;
    L.pane.addEventListener('click', onClick);
    L.pane.addEventListener('dblclick', e => {
      const row = e.target.closest('.pxi-note');
      if (row && e.target.closest('.pxi-note-title')) renameStart(row);
    });
    L.on('tab:activated', () => {
      if (!notesOn) return;
      for (const r of L.pane.querySelectorAll('.pxi-note')) r.classList.toggle('active', r.dataset.path === L.doc_()?.path);
    });
  },
  show, hide, soon, saveAs,
};
})();
