// web/src/pxi-scratch.js
// pxi: scratch notes. ⌘N (Ctrl+N off the Mac) opens an empty "Untitled" tab
// in edit mode, for pasting copied text or jotting a note, with no name or
// folder to pick. Notes are files in ~/.pxi/scratch (fork_scratch.go), outside
// every repository, addressed as "@scratch/<name>". They save as you type, so
// there is no ⌘S and no "unsaved changes" prompt; closing an empty note
// deletes it. "Scratch: Open Note…" in the command palette lists the notes.
// Nothing runs until a note is open: one input listener, one timer per note.
// Top-level names are prefixed scr (Node fallback bundler).
import { MOD, S, api, apiPostJson, doc_ } from './state.js';
import { on } from './bus.js';
import { openFile, drawTabs } from './tabs.js';
import { enterEditMode, editTextarea } from './editview.js';
import { COMMANDS, openPalette, overlay } from './palette.js';
import { showToast } from './ui.js';

const SCR_PREFIX = '@scratch/';
const SCR_DELAY = 400;
const scrTimers = new Map(); // note path -> pending save timer
let scrListed = []; // the "Note: …" commands, only while the palette shows them

const scrIs = d => !!d?.path?.startsWith(SCR_PREFIX);

async function scrWrite(d) {
  clearTimeout(scrTimers.get(d.path));
  scrTimers.delete(d.path);
  const content = d.editContent;
  if (content == null) return;
  try {
    await apiPostJson('/api/file/save', { path: d.path, content });
    d.size = new Blob([content]).size;
  } catch (err) {
    d.dirty = true; // keep the prompt on close: this text is not on disk
    drawTabs();
    showToast('!', 'Note not saved: ' + (err.message || 'unknown error'));
  }
}

export async function scrNewNote() {
  let j;
  try {
    j = await apiPostJson('/api/pxi/scratch', { action: 'new' });
  } catch (err) {
    showToast('!', 'Could not create a note: ' + (err.message || 'unknown error'));
    return;
  }
  await openFile(j.path, { view: 'source' });
  await enterEditMode();
}

async function scrOpenList() {
  let j;
  try {
    j = await api('/api/pxi/scratch');
  } catch (err) {
    showToast('!', 'Could not list notes: ' + (err.message || 'unknown error'));
    return;
  }
  scrDropListed();
  const notes = j.notes || [];
  if (!notes.length) {
    showToast('i', 'No notes yet. Press ⌘N to start one.');
    return;
  }
  scrListed = notes.map(n => ({
    name: 'Note: ' + (n.title || '(empty)') + ' — ' + n.name,
    run: () => openFile(n.path),
  }));
  COMMANDS.push(...scrListed);
  openPalette('command', '>Note: ');
}

function scrDropListed() {
  if (!scrListed.length) return;
  const drop = new Set(scrListed);
  for (let i = COMMANDS.length - 1; i >= 0; i--) if (drop.has(COMMANDS[i])) COMMANDS.splice(i, 1);
  scrListed = [];
}

export function initScratch() {
  COMMANDS.push(
    { name: 'Scratch: New Note (⌘N)', run: scrNewNote },
    { name: 'Scratch: Open Note…', run: scrOpenList },
  );
  // The note list lives only while the palette is open.
  if (overlay) {
    new MutationObserver(() => { if (overlay.hidden) scrDropListed(); })
      .observe(overlay, { attributes: true, attributeFilter: ['hidden'] });
  }

  addEventListener('keydown', e => {
    if (!e[MOD] || e.shiftKey || e.altKey || e.key.toLowerCase() !== 'n') return;
    if (e.ctrlKey && e.metaKey) return;
    e.preventDefault();
    e.stopPropagation();
    scrNewNote();
  }, true);

  // Save as you type. editview.js marks the doc dirty first; a note is never
  // dirty, because it is always about to be on disk.
  editTextarea?.addEventListener('input', () => {
    const d = doc_();
    if (!scrIs(d)) return;
    if (d.dirty) { d.dirty = false; drawTabs(); }
    clearTimeout(scrTimers.get(d.path));
    scrTimers.set(d.path, setTimeout(() => scrWrite(d), SCR_DELAY));
  });

  // Leaving a note saves what is pending; closing an empty one deletes it.
  on('tab:activated', ({ prevDoc }) => { if (scrIs(prevDoc) && scrTimers.has(prevDoc.path)) scrWrite(prevDoc); });
  on('tab:closed', async ({ doc }) => {
    if (!scrIs(doc)) return;
    if (scrTimers.has(doc.path)) await scrWrite(doc);
    const text = doc.editContent ?? null;
    if (text === '' || (text == null && !doc.size)) {
      apiPostJson('/api/pxi/scratch', { action: 'drop', path: doc.path }).catch(() => {});
    }
  });
  // Leaving edit mode reloads the tab from disk: save first.
  const scrFlush = () => { for (const d of S.tabs) if (scrIs(d) && scrTimers.has(d.path)) scrWrite(d); };
  new MutationObserver(() => { if (!document.body.classList.contains('editing-file')) scrFlush(); })
    .observe(document.body, { attributes: true, attributeFilter: ['class'] });
  addEventListener('pagehide', scrFlush);
}
