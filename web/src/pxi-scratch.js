// web/src/pxi-scratch.js
// pxi: scratch notes. ⌘N (Ctrl+N off the Mac) opens an empty "Untitled" tab
// in edit mode, for pasting copied text or jotting a note, with no name or
// folder to pick. Notes are files in ~/.pxi/scratch (fork_scratch.go), outside
// every repository, addressed as "@scratch/<name>". They save as you type, so
// there is no ⌘S and no "unsaved changes" prompt; closing an empty note
// deletes it. The Notes pane (right activity bar) and "Scratch: Open Note…" in
// the command palette (which opens the pane) list the notes; the pane also gives a note a title.
// ⌘S in a note is Save As: the Mac Save panel (macos/Sources/NoteSave.swift),
// or a workspace path in a browser; once saved there, the note is deleted.
// Nothing runs until a note is open or the pane shows: one input listener, one
// timer per note, and the pane's list is dropped when another pane shows.
// Top-level names are prefixed scr (Node fallback bundler).
import { $, MOD, S, api, apiPostJson, doc_, esc } from './state.js';
import { on } from './bus.js';
import { openFile, drawTabs, closeTab } from './tabs.js';
import { showRightInspector } from './inspector.js';
import { enterEditMode, editTextarea } from './editview.js';
import { COMMANDS } from './palette.js';
import { showToast } from './ui.js';

const SCR_PREFIX = '@scratch/';
const SCR_DELAY = 400;
const scrTimers = new Map(); // note path -> pending save timer

const scrIs = d => !!d?.path?.startsWith(SCR_PREFIX);

async function scrWrite(d) {
  clearTimeout(scrTimers.get(d.path));
  scrTimers.delete(d.path);
  const content = d.editContent;
  if (content == null) return;
  try {
    await apiPostJson('/api/file/save', { path: d.path, content });
    d.size = new Blob([content]).size;
    scrPaneSoon();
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
  scrPaneSoon();
}

// ------------------------------------------------------------ Notes pane
// The pane's list, titles and Save As live in web/pxi/notes.js, loaded the
// first time the pane opens or ⌘S is pressed in a note; until then the pane is
// two empty elements.

let scrPane = null;
let scrNotesLoad = null;

function scrNotes() {
  if (!scrNotesLoad) scrNotesLoad = new Promise((ok, bad) => {
    const s = document.createElement('script');
    s.src = 'static/pxi/notes.js';
    s.onload = () => {
      window.pxiNotes.init({ api, apiPostJson, openFile, closeTab, showToast, showRightInspector, on, esc, S, doc_, scrWrite, scrNewNote, scrTimers, prefix: SCR_PREFIX, pane: scrPane });
      ok(window.pxiNotes);
    };
    s.onerror = () => { scrNotesLoad = null; bad(new Error('could not load the Notes pane')); };
    document.head.append(s);
  });
  return scrNotesLoad;
}

const scrPaneSoon = () => window.pxiNotes?.soon();

function scrBuildPane() {
  const tabs = $('#right-side .inspector-tabs');
  const tips = $('#pane-right-tips');
  if (!tabs || !tips) return;
  const tab = document.createElement('button');
  tab.className = 'inspector-tab';
  tab.dataset.itab = 'notes';
  tab.title = 'Notes: scratch notes, saved as you type';
  tab.textContent = 'Notes';
  tab.addEventListener('click', () => showRightInspector('notes'));
  tabs.append(tab);
  scrPane = document.createElement('section');
  scrPane.className = 'inspector-pane';
  scrPane.id = 'pane-right-notes';
  tips.after(scrPane);
  // px0's inspector.js says which pane shows (one fork: hook).
  on('inspector:tab', ({ tab: t }) => {
    const show = t === 'notes';
    scrPane.classList.toggle('active', show);
    if (show) scrNotes().then(n => n.show(), err => showToast('!', err.message));
    else window.pxiNotes?.hide();
  });
}

async function scrSaveAs(path) {
  try {
    (await scrNotes()).saveAs(path);
  } catch (err) {
    showToast('!', err.message);
  }
}

export function initScratch() {
  COMMANDS.push(
    { name: 'Scratch: New Note (⌘N)', run: scrNewNote },
    { name: 'Scratch: Open Note…', run: () => showRightInspector('notes') },
  );
  scrBuildPane();

  addEventListener('keydown', e => {
    if (!e[MOD] || e.shiftKey || e.altKey || e.key.toLowerCase() !== 'n') return;
    if (e.ctrlKey && e.metaKey) return;
    e.preventDefault();
    e.stopPropagation();
    scrNewNote();
  }, true);
  // The Mac app's File > Save Note As… (⌘S), in case the page doesn't get ⌘S.
  window.pxiNotesSaveAs = () => { const d = doc_(); if (!scrIs(d)) return false; scrSaveAs(d.path); return true; };
  // ⌘S in a note is Save As (edit mode's own ⌘S would save the note in place).
  addEventListener('keydown', e => {
    if (!e[MOD] || e.shiftKey || e.altKey || e.key.toLowerCase() !== 's') return;
    const d = doc_();
    if (!scrIs(d)) return;
    e.preventDefault();
    e.stopPropagation();
    scrSaveAs(d.path);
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
    if (text === '' || (text == null && !doc.size && doc.editContent !== null)) {
      apiPostJson('/api/pxi/scratch', { action: 'drop', path: doc.path }).catch(() => {});
    }
  });
  // Leaving edit mode reloads the tab from disk: save first.
  const scrFlush = () => { for (const d of S.tabs) if (scrIs(d) && scrTimers.has(d.path)) scrWrite(d); };
  new MutationObserver(() => { if (!document.body.classList.contains('editing-file')) scrFlush(); })
    .observe(document.body, { attributes: true, attributeFilter: ['class'] });
  addEventListener('pagehide', scrFlush);
}
