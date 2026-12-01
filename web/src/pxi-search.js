// web/src/pxi-search.js
// pxi: workspace search as a left sidebar view, laid out like VS Code's.
// px0's search box, option toggles, include field and results list are moved
// here from the right inspector (search.js keeps driving them); this adds
// replace (one line, one file, all), files to exclude, the "use exclude
// settings and ignore files" toggle, a saved exclude list per workspace,
// dismissing results and a right-click menu to exclude a file, folder or
// file type. Built on first open; leaving the view clears its results, and
// coming back runs the query again. Server: fork_search.go, fork_replace.go.
import { $, $$, S, esc, api, apiPostJson } from './state.js';
import { showToast } from './ui.js';
import { runSearch, cancelSearch, resultsEl } from './search.js';
import { reloadOpenTabs } from './tabs.js';

const SRCH_KEY = 'pxi.search';
const SRCH_ICON = {
  refresh: '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M13 8a5 5 0 1 1-1.5-3.6M13 2.5v3h-3"/></svg>',
  clear: '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M3 13h10M4.5 10.5l6-6 2 2-6 6H4.5z"/></svg>',
  collapse: '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="2.5" y="2.5" width="11" height="11" rx="1"/><path d="M5.5 8h5"/></svg>',
  more: '<svg viewBox="0 0 16 16" width="14" height="14" fill="currentColor"><circle cx="3.5" cy="8" r="1.2"/><circle cx="8" cy="8" r="1.2"/><circle cx="12.5" cy="8" r="1.2"/></svg>',
  book: '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M3 3.5h4a1.5 1.5 0 0 1 1 .5 1.5 1.5 0 0 1 1-.5h4v9H9a1 1 0 0 0-1 .5 1 1 0 0 0-1-.5H3z"/><path d="M8 4v9"/></svg>',
  replaceOne: '<svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M3 5h7M7.5 2.5 10 5 7.5 7.5M13 11H6M8.5 8.5 6 11l2.5 2.5"/></svg>',
  dismiss: '<svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.4"><path d="M4 4l8 8M12 4l-8 8"/></svg>',
};

let srchRoot = null;
let srchVisible = false;
let srchSaved = [];
let srchHover = null;
let srchHoverRow = null;
let srchState = { replace: false, details: true, useIgnore: true, exclude: '' };

function srchLoadState() {
  try { Object.assign(srchState, JSON.parse(localStorage.getItem(SRCH_KEY) || '{}')); } catch {}
}
function srchSaveState() {
  try { localStorage.setItem(SRCH_KEY, JSON.stringify(srchState)); } catch {}
}

// Extra parameters for px0's /api/search request (search.js).
export function srchParams() {
  if (!srchRoot) return {};
  return { exclude: $('#pxi-exclude', srchRoot).value, noignore: srchState.useIgnore ? '' : 1 };
}

// px0 opens the right inspector's search pane; pxi opens this view instead.
let srchOpen = null;
export function initSearchView(open) {
  srchOpen = open;
  const tab = $('.inspector-tab[data-itab="search"]');
  if (tab) tab.hidden = true;
}
export function srchShowFromPx0() {
  if (!srchOpen) return false;
  srchOpen();
  requestAnimationFrame(() => $('#q')?.select());
  return true;
}

function srchEnsureDom() {
  if (srchRoot) return;
  srchLoadState();
  srchRoot = document.createElement('section');
  srchRoot.id = 'srch-view';
  srchRoot.innerHTML =
    '<header class="panel-head srch-head"><span>Search</span>' +
    '<button class="mini" data-srch="refresh" title="Refresh">' + SRCH_ICON.refresh + '</button>' +
    '<button class="mini" data-srch="clear" title="Clear Search Results">' + SRCH_ICON.clear + '</button>' +
    '<button class="mini" data-srch="collapse" title="Collapse All">' + SRCH_ICON.collapse + '</button></header>' +
    '<div class="srch-form">' +
    '<button type="button" class="srch-rtoggle" data-srch="toggle-replace" title="Toggle Replace" aria-expanded="false">›</button>' +
    '<div class="srch-fields"><div class="srch-row srch-qrow"></div>' +
    '<div class="srch-row srch-rrow"><input id="pxi-replace" type="text" spellcheck="false" placeholder="Replace" autocomplete="off">' +
    '<button type="button" class="mini" data-srch="replace-all" title="Replace All (⌘Enter)">' + SRCH_ICON.replaceOne + '</button></div></div></div>' +
    '<div class="srch-more"><button type="button" class="mini" data-srch="details" title="Toggle Search Details">' + SRCH_ICON.more + '</button></div>' +
    '<div class="srch-details">' +
    '<label class="srch-label" for="glob">files to include</label><div class="srch-row srch-irow"></div>' +
    '<label class="srch-label" for="pxi-exclude">files to exclude</label>' +
    '<div class="srch-row"><input id="pxi-exclude" type="text" spellcheck="false" placeholder="e.g. *.log, dist/, **/*.test.ts" autocomplete="off">' +
    '<button type="button" class="opt srch-ign" data-srch="use-ignore" title="Use Exclude Settings and Ignore Files">' + SRCH_ICON.book + '</button></div>' +
    '<div class="srch-saved"></div></div>';
  const side = $('#side');
  side.insertBefore(srchRoot, side.querySelector('.side-foot'));

  // px0's controls move in, keeping their ids and listeners.
  const q = $('#q'), opts = $('#q')?.parentElement?.querySelector('.opts'), glob = $('#glob');
  if (q) $('.srch-qrow', srchRoot).append(q);
  if (opts) $('.srch-qrow', srchRoot).append(opts);
  if (glob) { glob.placeholder = 'e.g. *.ts, src/**/include'; $('.srch-irow', srchRoot).append(glob); }
  if (resultsEl) srchRoot.append(resultsEl);
  resultsEl?.classList.add('srch-results');

  const ex = $('#pxi-exclude', srchRoot);
  ex.value = srchState.exclude || '';
  ex.addEventListener('input', () => { srchState.exclude = ex.value; srchSaveState(); runSearch(); });
  $('#pxi-replace', srchRoot).addEventListener('keydown', e => {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); srchReplace({}); }
  });
  srchRoot.addEventListener('click', srchClick);
  resultsEl?.addEventListener('contextmenu', srchMenu);
  resultsEl?.addEventListener('mouseover', srchHoverOn);
  resultsEl?.addEventListener('mouseleave', srchHoverOff);
  resultsEl?.addEventListener('scroll', () => srchHoverOff(), { passive: true });
  srchApplyState();
}

function srchApplyState() {
  srchRoot.classList.toggle('srch-replacing', srchState.replace);
  srchRoot.classList.toggle('srch-detailed', srchState.details);
  const t = $('[data-srch="toggle-replace"]', srchRoot);
  t.setAttribute('aria-expanded', String(srchState.replace));
  $('[data-srch="use-ignore"]', srchRoot).classList.toggle('on', srchState.useIgnore);
}

export function setSearchVisible(on) {
  if (on === srchVisible) return;
  srchVisible = on;
  if (on) {
    srchEnsureDom();
    srchLoadSaved();
    // Results shown by px0 itself (references) stay; a query runs again.
    if ($('#q')?.value.trim() && !resultsEl?.querySelector('.rfile')) runSearch();
    requestAnimationFrame(() => $('#q')?.focus());
  } else if (srchRoot) {
    cancelSearch();
    srchCloseMenu();
    srchHoverOff();
    resultsEl?.replaceChildren(); // a closed view keeps no result rows
  }
}

async function srchLoadSaved() {
  try { srchSaved = (await api('/api/pxi/search/exclude')).patterns || []; } catch { srchSaved = []; }
  srchDrawSaved();
}

function srchDrawSaved() {
  const el = $('.srch-saved', srchRoot);
  if (!srchSaved.length) { el.replaceChildren(); return; }
  el.innerHTML = '<span class="srch-label">saved excludes</span>' + srchSaved.map(p =>
    '<span class="srch-chip" title="Excluded from search and Quick Open while the book icon is on">' + esc(p) +
    '<button type="button" data-srch-unsave="' + esc(p) + '" title="Stop excluding">×</button></span>').join('');
}

async function srchSaveExcludes(change) {
  try {
    srchSaved = (await apiPostJson('/api/pxi/search/exclude', change)).patterns || [];
  } catch (e) {
    showToast('!', e.message, 4000);
    return;
  }
  srchDrawSaved();
  runSearch();
}

function srchClick(e) {
  const un = e.target.closest('[data-srch-unsave]');
  if (un) { srchSaveExcludes({ remove: [un.dataset.srchUnsave] }); return; }
  const b = e.target.closest('[data-srch]');
  if (!b) return;
  const act = b.dataset.srch;
  if (act === 'refresh') runSearch();
  else if (act === 'clear') {
    cancelSearch();
    $('#q').value = '';
    $('#pxi-replace', srchRoot).value = '';
    resultsEl?.replaceChildren();
    $('#q').focus();
  } else if (act === 'collapse') {
    for (const g of $$('[data-group]', resultsEl)) g.style.display = 'none';
    for (const a of $$('.rfile .ar', resultsEl)) a.innerHTML = '&#9654;';
  } else if (act === 'toggle-replace') {
    srchState.replace = !srchState.replace;
    srchSaveState();
    srchApplyState();
    if (srchState.replace) $('#pxi-replace', srchRoot).focus();
  } else if (act === 'details') {
    srchState.details = !srchState.details;
    srchSaveState();
    srchApplyState();
  } else if (act === 'use-ignore') {
    srchState.useIgnore = !srchState.useIgnore;
    srchSaveState();
    srchApplyState();
    runSearch();
  } else if (act === 'replace-all') {
    srchReplace({});
  } else if (act === 'row-replace' && srchHoverRow) {
    const r = srchHoverRow;
    srchReplace(r.classList.contains('rline') ? { path: r.dataset.p, line: +r.dataset.n } : { path: r.dataset.toggle });
  } else if (act === 'row-dismiss' && srchHoverRow) {
    srchDismiss(srchHoverRow);
  }
}

// One floating bar serves every result row, so results add no buttons.
function srchHoverOn(e) {
  const row = e.target.closest('.rline, .rfile');
  if (!row || row === srchHoverRow) return;
  if (!srchHover) {
    srchHover = document.createElement('div');
    srchHover.className = 'srch-hover';
    srchHover.innerHTML =
      '<button type="button" class="mini srch-hover-rep" data-srch="row-replace" title="Replace">' + SRCH_ICON.replaceOne + '</button>' +
      '<button type="button" class="mini" data-srch="row-dismiss" title="Dismiss">' + SRCH_ICON.dismiss + '</button>';
    srchRoot.append(srchHover);
  }
  srchHoverRow = row;
  const box = srchRoot.getBoundingClientRect(), r = row.getBoundingClientRect();
  srchHover.style.top = (r.top - box.top + srchRoot.scrollTop) + 'px';
  srchHover.style.height = r.height + 'px';
  srchHover.hidden = false;
}

function srchHoverOff(e) {
  if (e && srchHover?.contains(e.relatedTarget)) return;
  srchHoverRow = null;
  if (srchHover) srchHover.hidden = true;
}

function srchDismiss(row) {
  srchHoverOff();
  if (row.classList.contains('rfile')) {
    resultsEl.querySelector('[data-group="' + CSS.escape(row.dataset.toggle) + '"]')?.remove();
    row.remove();
    return;
  }
  const group = row.parentElement;
  row.remove();
  const head = group && resultsEl.querySelector('[data-toggle="' + CSS.escape(group.dataset.group) + '"]');
  const left = group?.querySelectorAll('.rline').length || 0;
  if (head) {
    if (!left) { head.remove(); group.remove(); } else { const c = $('.cnt', head); if (c) c.textContent = left; }
  }
}

async function srchReplace(scope) {
  const q = $('#q')?.value || '';
  if (!q.trim()) return;
  const replace = $('#pxi-replace', srchRoot).value;
  const opt = id => $(id)?.classList.contains('on');
  if (!scope.path) {
    const files = $$('.rfile', resultsEl).length;
    let n = 0;
    for (const c of $$('.rfile .cnt', resultsEl)) n += +c.textContent || 0;
    if (!files) return;
    if (!confirm('Replace ' + n + ' occurrence' + (n === 1 ? '' : 's') + ' across ' + files + ' file' + (files === 1 ? '' : 's') +
      ' with "' + replace + '"? This changes the files on disk.')) return;
  }
  const skip = S.tabs.filter(t => t.dirty).map(t => t.path);
  let r;
  try {
    r = await apiPostJson('/api/pxi/search/replace', {
      q, re: opt('#o-re'), case: opt('#o-case'), word: opt('#o-word'),
      glob: $('#glob')?.value || '', exclude: $('#pxi-exclude', srchRoot).value,
      noignore: !srchState.useIgnore, replace, skip, ...scope,
    });
  } catch (e) {
    showToast('!', e.message, 5000);
    return;
  }
  let msg = r.message;
  if (r.skipped?.length) msg += '; skipped ' + r.skipped.length + ' with unsaved edits';
  if (r.failed?.length) msg += '; could not write ' + r.failed.length;
  showToast(r.failed?.length ? '!' : '✓', msg, 4000);
  await reloadOpenTabs({ onlyIfChanged: true });
  runSearch();
}

function srchCloseMenu() {
  document.getElementById('srch-menu')?.remove();
  document.removeEventListener('mousedown', srchMenuAway, true);
}
function srchMenuAway(e) {
  if (!e.target.closest('#srch-menu')) srchCloseMenu();
}

function srchMenu(e) {
  const row = e.target.closest('.rline, .rfile');
  if (!row) return;
  const path = row.dataset.p || row.dataset.toggle;
  if (!path || path.startsWith('/')) return; // results outside the workspace
  e.preventDefault();
  srchCloseMenu();
  const slash = path.lastIndexOf('/');
  const dir = slash > 0 ? path.slice(0, slash) : '';
  const name = path.slice(slash + 1);
  const dot = name.lastIndexOf('.');
  const ext = dot > 0 ? name.slice(dot) : '';
  const items = [['/' + path, 'Exclude This File']];
  if (dir) items.push([dir + '/', 'Exclude Folder ' + dir + '/']);
  if (ext) items.push(['*' + ext, 'Exclude All ' + ext + ' Files']);
  const menu = document.createElement('div');
  menu.id = 'srch-menu';
  menu.className = 'rmt-menu';
  menu.innerHTML = items.map(([p, l]) => '<button type="button" data-pat="' + esc(p) + '">' + esc(l) + '</button>').join('') +
    '<button type="button" data-copy="' + esc(path) + '">Copy Path</button>';
  menu.style.left = e.clientX + 'px';
  menu.style.top = e.clientY + 'px';
  menu.addEventListener('click', ev => {
    const b = ev.target.closest('button');
    if (!b) return;
    srchCloseMenu();
    if (b.dataset.pat) srchSaveExcludes({ add: [b.dataset.pat] });
    else navigator.clipboard?.writeText(b.dataset.copy).then(() => showToast('✓', 'Copied ' + b.dataset.copy));
  });
  document.body.append(menu);
  document.addEventListener('mousedown', srchMenuAway, true);
}
