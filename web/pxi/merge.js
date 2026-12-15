// web/pxi/merge.js: the 3-way merge view for a file with conflicts. Not
// bundled: web/src/pxi-merge.js loads this plain script the first time a
// conflicted file shows in it, and sets window.pxiMerge(path) ('' to close).
//
// Each conflict shows Current (ours), Result and Incoming (theirs) side by side,
// with Base (the common ancestor) on request; the code between conflicts is
// folded. Save writes the file, keeping the markers of conflicts not decided
// yet; Complete Merge saves it and stages it (git add), which marks it resolved.
// The view's DOM goes when it closes. A file with unsaved choices keeps them
// for when it shows again, for that one file only. Styles: web/pxi/shell.css.
(function () {
let D;
let root = null;      // the view's element, only while it shows
let shown = '';       // path shown
let st = null;        // { path, eol, segs, dirty }: the file being merged
const CTX = 3;        // unchanged lines kept in view around a conflict

const esc = s => s.replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const name = p => p.split('/').pop();

// ---------------------------------------------------------------- parsing

const isMark = (l, ch, n) => l.length >= n && l.slice(0, n) === ch.repeat(n) && (l.length === n || l[n] === ' ');

// The conflict that starts at lines[i], or null when the markers don't close.
function block(lines, i, n) {
  const c = { ours: [], base: null, theirs: [], oursLabel: lines[i].slice(n + 1), baseLabel: '', theirsLabel: '', raw: null, result: null };
  let part = 'ours';
  for (let j = i + 1; j < lines.length; j++) {
    const l = lines[j];
    if (isMark(l, '<', n)) return null;
    if (part === 'ours' && isMark(l, '|', n)) { part = 'base'; c.base = []; c.baseLabel = l.slice(n + 1); continue; }
    if (part !== 'theirs' && l === '='.repeat(n)) { part = 'theirs'; continue; }
    if (part === 'theirs' && isMark(l, '>', n)) {
      c.theirsLabel = l.slice(n + 1);
      c.raw = lines.slice(i, j + 1);
      return { c, end: j };
    }
    c[part].push(l);
  }
  return null;
}

// The file as segments: { lines } unchanged, or a conflict.
function parse(text, eol) {
  const lines = text.split(eol), segs = [];
  let clean = [];
  for (let i = 0; i < lines.length; i++) {
    const m = /^(<{7,})(?: |$)/.exec(lines[i]);
    const b = m && block(lines, i, m[1].length);
    if (!b) { clean.push(lines[i]); continue; }
    if (clean.length) segs.push({ lines: clean });
    clean = [];
    segs.push(b.c);
    i = b.end;
  }
  segs.push({ lines: clean });
  return segs;
}

const conflicts = () => st.segs.filter(s => s.raw);
const resLines = c => (c.result === '' ? [] : c.result.split('\n'));

function serialize() {
  const out = [];
  for (const s of st.segs) out.push(...(!s.raw ? s.lines : s.result === null ? s.raw : resLines(s)));
  return out.join(st.eol);
}

// git writes the markers without a base by default: take each conflict's base
// from the same merge done again with diff3 markers (fork_merge.go).
async function addBases() {
  const need = conflicts().filter(c => c.base === null);
  if (!need.length) return;
  let j;
  try { j = await D.api('/api/pxi/merge/base', { path: st.path }); } catch { return; }
  const used = new Set();
  const all = parse(j.diff3 || '', st.eol).filter(s => s.raw && s.base !== null);
  const same = (a, b) => a.join('\n') === b.join('\n');
  for (const c of need) {
    const k = all.findIndex((x, i) => !used.has(i) && same(x.ours, c.ours) && same(x.theirs, c.theirs));
    if (k >= 0) { used.add(k); c.base = all[k].base; }
  }
}

// ---------------------------------------------------------------- view

function lineHTML(lines, base) {
  if (!lines.length) return '<span class="mrg-none">(nothing)</span>';
  const inBase = base ? new Set(base) : null;
  return lines.map(l => '<span' + (inBase && !inBase.has(l) ? ' class="mrg-chg"' : '') + '>' + (esc(l) || ' ') + '</span>').join('\n');
}

function foldHTML(lines, k, before, after) {
  // Lines kept in view: the last CTX before a conflict, the first CTX after one.
  const head = after ? Math.min(CTX, lines.length) : 0;
  const tail = before ? Math.min(CTX, lines.length - head) : 0;
  const hidden = lines.length - head - tail;
  const pre = a => (a.length ? '<pre class="mrg-ctx">' + a.map(l => esc(l) || ' ').join('\n') + '</pre>' : '');
  if (hidden <= 1) return pre(lines);
  return pre(lines.slice(0, head)) +
    '<button type="button" class="mrg-fold" data-fold="' + k + '">⋯ ' + hidden + ' unchanged lines</button>' +
    pre(lines.slice(lines.length - tail));
}

function cardHTML(c, k) {
  const label = (t, l) => '<span class="mrg-label" title="' + esc(l) + '">' + esc(l || t) + '</span>';
  return '<section class="mrg-c" data-c="' + k + '">' +
    '<div class="mrg-cols">' +
    '<div class="mrg-col mrg-ours"><header><b>Current</b>' + label('ours', c.oursLabel) +
    '<button type="button" data-a="ours">Accept Current</button></header><pre>' + lineHTML(c.ours, c.base) + '</pre></div>' +
    '<div class="mrg-col mrg-res"><header><b>Result</b><span class="mrg-state"></span>' +
    '<button type="button" data-a="both">Accept Both</button><button type="button" data-a="reset" title="Back to the conflict">Reset</button></header>' +
    '<textarea spellcheck="false" placeholder="Accept a side, or type the result"></textarea></div>' +
    '<div class="mrg-col mrg-theirs"><header><b>Incoming</b>' + label('theirs', c.theirsLabel) +
    '<button type="button" data-a="theirs">Accept Incoming</button></header><pre>' + lineHTML(c.theirs, c.base) + '</pre></div>' +
    '</div>' +
    '<div class="mrg-base"><header><b>Base</b>' + (c.base === null ? '<span class="mrg-label">not available</span>' : label('base', c.baseLabel || 'common ancestor')) +
    '</header><pre>' + (c.base === null ? '' : lineHTML(c.base, null)) + '</pre></div>' +
    '</section>';
}

function render() {
  const cs = conflicts();
  const body = root.querySelector('.mrg-body');
  if (!cs.length) {
    body.innerHTML = '<div class="mrg-empty">No conflict markers in this file. If it looks right, Complete Merge marks it resolved.</div>';
  } else {
    let html = '';
    st.segs.forEach((s, k) => {
      html += s.raw ? cardHTML(s, k) : foldHTML(s.lines, k, !!st.segs[k + 1]?.raw, !!st.segs[k - 1]?.raw);
    });
    body.innerHTML = html;
    for (const card of body.querySelectorAll('.mrg-c')) fillCard(card);
  }
  count();
}

function fillCard(card) {
  const c = st.segs[+card.dataset.c];
  const ta = card.querySelector('textarea');
  ta.value = c.result ?? '';
  ta.rows = Math.min(30, Math.max(2, ta.value.split('\n').length, c.ours.length, c.theirs.length));
  card.classList.toggle('done', c.result !== null);
  card.querySelector('.mrg-state').textContent = c.result === null ? 'Unresolved' : c.result === '' ? 'Resolved: empty' : 'Resolved';
}

function count() {
  const cs = conflicts(), left = cs.filter(c => c.result === null).length;
  root.querySelector('.mrg-count').textContent = !cs.length ? '' : left ? left + ' of ' + cs.length + (cs.length === 1 ? ' conflict' : ' conflicts') + ' left' : 'All ' + cs.length + ' resolved';
  const done = root.querySelector('[data-a="done"]');
  done.disabled = left > 0;
  done.title = left ? 'Resolve every conflict first' : 'Save and mark the file resolved (git add)';
  root.querySelector('[data-a="save"]').disabled = !st.dirty;
}

function set(card, result) {
  const c = st.segs[+card.dataset.c];
  c.result = result;
  st.dirty = true;
  fillCard(card);
  count();
}

function go(dir) {
  const cards = [...root.querySelectorAll('.mrg-c')];
  if (!cards.length) return;
  const body = root.querySelector('.mrg-body'), mid = body.scrollTop + 60;
  const open = cards.filter(c => !c.classList.contains('done'));
  const list = open.length ? open : cards;
  const next = dir > 0 ? list.find(c => c.offsetTop > mid) || list[0] : [...list].reverse().find(c => c.offsetTop < mid - 4) || list[list.length - 1];
  body.scrollTop = next.offsetTop - 50;
  next.classList.remove('flash');
  void next.offsetWidth;
  next.classList.add('flash');
}

async function save() {
  try {
    await D.apiPostJson('/api/file/save', { path: st.path, content: serialize() });
  } catch (e) {
    D.showToast('!', 'Could not save: ' + e.message, 5000);
    return false;
  }
  st.dirty = false;
  count();
  D.reloadOpenTabs();
  return true;
}

async function onClick(e) {
  const b = e.target.closest('button');
  if (!b || !root || !st) return;
  if (b.dataset.fold) {
    const s = st.segs[+b.dataset.fold];
    b.previousElementSibling?.classList.contains('mrg-ctx') && b.previousElementSibling.remove();
    b.nextElementSibling?.classList.contains('mrg-ctx') && b.nextElementSibling.remove();
    b.outerHTML = '<pre class="mrg-ctx">' + s.lines.map(l => esc(l) || ' ').join('\n') + '</pre>';
    return;
  }
  const a = b.dataset.a, card = b.closest('.mrg-c'), c = card && st.segs[+card.dataset.c];
  if (a === 'ours') set(card, c.ours.join('\n'));
  else if (a === 'theirs') set(card, c.theirs.join('\n'));
  else if (a === 'both') set(card, [...c.ours, ...c.theirs].join('\n'));
  else if (a === 'reset') set(card, null);
  else if (a === 'all-ours' || a === 'all-theirs') {
    for (const k of conflicts()) if (k.result === null) k.result = (a === 'all-ours' ? k.ours : k.theirs).join('\n');
    st.dirty = true;
    for (const el of root.querySelectorAll('.mrg-c')) fillCard(el);
    count();
  } else if (a === 'prev' || a === 'next') go(a === 'next' ? 1 : -1);
  else if (a === 'base') root.classList.toggle('mrg-show-base');
  else if (a === 'save') { if (await save()) D.showToast('✓', 'Saved ' + name(st.path)); }
  else if (a === 'done') {
    if ((st.dirty && !await save())) return;
    try {
      await D.apiPostJson('/api/git/stage', { path: st.path });
      D.showToast('✓', name(st.path) + ' marked resolved');
      st = null; // git status closes the view: the file has no conflicts now
    } catch (err) { D.showToast('!', 'Could not mark it resolved: ' + err.message, 5000); }
  }
}

async function show(path) {
  shown = path;
  root = document.createElement('div');
  root.id = 'pxi-merge';
  root.innerHTML =
    '<div class="mrg-head"><b class="mrg-name">' + esc(name(path)) + '</b><span class="mrg-count">Loading…</span>' +
    '<button type="button" data-a="prev" title="Previous conflict">↑</button><button type="button" data-a="next" title="Next conflict">↓</button>' +
    '<span class="mrg-sep"></span>' +
    '<button type="button" data-a="all-ours" title="Every unresolved conflict takes Current">All Current</button>' +
    '<button type="button" data-a="all-theirs" title="Every unresolved conflict takes Incoming">All Incoming</button>' +
    '<button type="button" data-a="base" class="mrg-basebtn" title="Show the common ancestor of each conflict">Base</button>' +
    '<span class="mrg-gap"></span>' +
    '<button type="button" data-a="save" disabled>Save</button>' +
    '<button type="button" data-a="done" class="primary" disabled>Complete Merge</button></div>' +
    '<div class="mrg-body"></div>';
  root.addEventListener('click', onClick);
  root.addEventListener('input', e => {
    const card = e.target.closest('.mrg-c');
    if (card && st && e.target.tagName === 'TEXTAREA') {
      const c = st.segs[+card.dataset.c];
      c.result = e.target.value;
      st.dirty = true;
      card.classList.add('done');
      card.querySelector('.mrg-state').textContent = c.result === '' ? 'Resolved: empty' : 'Resolved';
      count();
    }
  });
  document.getElementById('editor').append(root);
  document.body.classList.add('pxi-merge-view');
  if (st && st.path === path && st.dirty) { render(); return; } // unsaved choices from before
  let text;
  try {
    const r = await fetch(new URL('api/raw?path=' + encodeURIComponent(path), document.baseURI));
    if (!r.ok) throw new Error(r.status === 413 ? 'the file is too large' : 'HTTP ' + r.status);
    text = await r.text();
  } catch (e) {
    if (shown === path && root) root.querySelector('.mrg-count').textContent = 'Could not read the file: ' + e.message;
    return;
  }
  if (shown !== path || !root) return;
  const eol = text.includes('\r\n') ? '\r\n' : '\n';
  st = { path, eol, segs: parse(text, eol), dirty: false };
  await addBases();
  if (shown === path && root) render();
}

function hide() {
  if (root) root.remove(); // its rows and listeners go with it
  root = null;
  shown = '';
  document.body.classList.remove('pxi-merge-view');
  if (st && !st.dirty) st = null;
}

window.pxiMergeInit = deps => { D = deps; };
window.pxiMerge = path => {
  if (path === shown) return;
  hide();
  if (path) show(path);
};
})();
