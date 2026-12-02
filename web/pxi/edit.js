// web/pxi/edit.js: edit-mode extras, loaded the first time a file is edited
// (web/src/pxi-edhl.js is the loader), so they cost nothing until then.
// Not bundled: a plain script that sets window.pxiEdit.
(function () {
let doc_ = () => null;
const apiPostJson = (path, body) => fetch(new URL(path.slice(1), document.baseURI), {
  method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
}).then(r => (r.ok ? r.json() : Promise.reject(new Error(r.statusText))));
// Syntax colours in edit mode. px0 edits in a plain <textarea>; this lays the
// same text, coloured, under a see-through textarea. Only the lines on screen
// are drawn (about one screenful of DOM), and colours come from the server's
// highlighter for a window around them (fork_edithl.go). Lines typed since the
// last reply show uncoloured for a moment, so the overlay text always matches
// the textarea exactly. Everything is dropped when edit mode closes.

const EHL_CONTEXT = 300; // lines lexed above the screen
const EHL_AFTER = 80; // and below it
const EHL_MAX_BYTES = 200 << 10; // larger windows stay uncoloured
const EHL_CACHE_MAX = 4000;

let ehlTa = null;
let ehlLineTop = null;
let ehlLayer = null;
let ehlInner = null;
let ehlRaf = 0;
let ehlTimer = 0;
let ehlBusy = false;
let ehlAgain = false;
let ehlPath = '';
let ehlByRaw = new Map(); // raw line -> html, from recent replies
let ehlByIdx = []; // [raw, html] by line number, from the last reply

function ehlEsc(s) {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function ehlReset() {
  ehlByRaw = new Map();
  ehlByIdx = [];
  ehlPath = '';
  if (ehlInner) ehlInner.replaceChildren();
}

function ehlOn() {
  return !!(ehlTa && ehlLayer && !ehlTa.closest('#editview')?.hidden && doc_()?.isEditing);
}

// First visible line (0-based) and one past the last.
function ehlVisible(n) {
  const top = ehlTa.scrollTop;
  const bottom = top + ehlTa.clientHeight;
  let lo = 0, hi = n - 1;
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1;
    if (ehlLineTop(mid + 1) <= top) lo = mid; else hi = mid - 1;
  }
  let end = lo;
  while (end < n && ehlLineTop(end + 1) < bottom) end++;
  return [lo, Math.min(n, end + 1)];
}

function ehlDraw() {
  ehlRaf = 0;
  if (!ehlOn()) {
    ehlLayer?.classList.remove('on');
    ehlTa?.classList.remove('pxi-hl');
    return;
  }
  const d = doc_();
  if (d.path !== ehlPath) {
    ehlReset();
    ehlPath = d.path;
  }
  const lines = ehlTa.value.split('\n');
  const [first, last] = ehlVisible(lines.length);
  let html = '';
  let missing = false;
  for (let i = first; i < last; i++) {
    const raw = lines[i];
    const at = ehlByIdx[i];
    let h = at && at[0] === raw ? at[1] : ehlByRaw.get(raw);
    if (h === undefined) {
      h = ehlEsc(raw);
      if (raw.trim()) missing = true;
    }
    html += '<div>' + (h || ' ') + '</div>';
  }
  ehlInner.innerHTML = html;
  ehlInner.style.width = ehlTa.clientWidth + 'px';
  ehlInner.style.transform = 'translate(' + (-ehlTa.scrollLeft) + 'px,' + (ehlLineTop(first + 1) - ehlTa.scrollTop) + 'px)';
  ehlLayer.classList.add('on');
  ehlTa.classList.add('pxi-hl');
  if (missing) ehlFetchSoon(lines, first, last);
}

function ehlFetchSoon() {
  clearTimeout(ehlTimer);
  ehlTimer = setTimeout(ehlFetch, 120);
}

async function ehlFetch() {
  if (!ehlOn()) return;
  if (ehlBusy) { ehlAgain = true; return; }
  const path = doc_().path;
  const lines = ehlTa.value.split('\n');
  const [first, last] = ehlVisible(lines.length);
  const from = Math.max(0, first - EHL_CONTEXT);
  const to = Math.min(lines.length, last + EHL_AFTER);
  const text = lines.slice(from, to).join('\n');
  if (text.length > EHL_MAX_BYTES) return;
  ehlBusy = true;
  try {
    const j = await apiPostJson('/api/pxi/edit/highlight', { path, text, from: first - from });
    if (path !== ehlPath || !Array.isArray(j?.lines)) return;
    if (ehlByRaw.size > EHL_CACHE_MAX) ehlByRaw = new Map();
    ehlByIdx = [];
    for (let k = 0; k < j.lines.length; k++) {
      const i = first + k;
      if (i >= to) break;
      ehlByIdx[i] = [lines[i], j.lines[k]];
      ehlByRaw.set(lines[i], j.lines[k]);
    }
    ehlSchedule();
  } catch {
    // Uncoloured text is still correct text; try again on the next edit.
  } finally {
    ehlBusy = false;
    if (ehlAgain) { ehlAgain = false; ehlFetchSoon(); }
  }
}

function ehlSchedule() {
  if (!ehlRaf) ehlRaf = requestAnimationFrame(ehlDraw);
}

/** Called once, with px0's textarea and line-top function. */
function initEditHighlight(ta, lineTop) {
  if (ehlTa) return;
  const wrap = ta?.parentElement;
  if (!wrap) return;
  ehlTa = ta;
  ehlLineTop = lineTop;
  ehlLayer = document.createElement('div');
  ehlLayer.id = 'pxi-edhl';
  ehlLayer.className = 'md-code';
  ehlLayer.setAttribute('aria-hidden', 'true');
  ehlInner = document.createElement('div');
  ehlInner.className = 'ehl-in';
  ehlLayer.append(ehlInner);
  wrap.insertBefore(ehlLayer, ta);
  ta.addEventListener('input', ehlSchedule);
  ta.addEventListener('scroll', ehlSchedule, { passive: true });
  new ResizeObserver(ehlSchedule).observe(ta);
  const view = ta.closest('#editview');
  if (view) {
    new MutationObserver(() => {
      if (view.hidden) ehlReset();
      ehlSchedule();
    }).observe(view, { attributes: true, attributeFilter: ['hidden'] });
  }
}

// VS Code's line-editing keys in edit mode. Each one is a few lines over the
// textarea's own text and runs through insertText, so ⌘Z undoes it. No state,
// no DOM, no memory beyond this code.
//
//   ⌘/            toggle line comment        ⌥↑ / ⌥↓        move line(s)
//   ⇧⌥↑ / ⇧⌥↓     copy line(s) up / down     ⇧⌘K            delete line(s)
//   ⌘] / ⌘[       indent / outdent           ⇧Tab           outdent
//   ⌘Enter        new line below             ⇧⌘Enter        new line above
//   ⌘L            select line (again: next)  ⌥← / ⌥→        word left / right
//

const EDK_INDENT = '    ';

const EDK_SLASH = 'js jsx ts tsx mjs cjs mts cts go java c h cc cpp cxx hpp hh cs swift kt kts rs scala sc dart php jsonc json5 zig groovy gradle proto fs fsx v sv vhd sol glsl hlsl'.split(' ');
const EDK_HASH = 'py pyi rb sh bash zsh fish yml yaml toml r pl pm conf cfg mk cmake tf tfvars hcl nim ex exs cr ps1 jl coffee gitignore gitattributes dockerignore env properties nix bzl star'.split(' ');
const EDK_DASH = 'sql lua hs elm ada'.split(' ');
const EDK_SEMI = 'clj cljs edn lisp el scm ini asm s'.split(' ');
const EDK_PCT = 'tex sty erl hrl'.split(' ');

// [open, close] for the open file; close is '' for a line comment.
function edkComment(path) {
  const name = (path || '').split('/').pop().toLowerCase();
  if (name === 'dockerfile' || name === 'makefile' || name.startsWith('.env') || name === 'gemfile' || name === 'rakefile') return ['#', ''];
  const ext = name.includes('.') ? name.split('.').pop() : '';
  if (EDK_SLASH.includes(ext)) return ['//', ''];
  if (EDK_HASH.includes(ext)) return ['#', ''];
  if (EDK_DASH.includes(ext)) return ['--', ''];
  if (EDK_SEMI.includes(ext)) return [';', ''];
  if (EDK_PCT.includes(ext)) return ['%', ''];
  if (ext === 'vim') return ['"', ''];
  if (['css', 'scss', 'less'].includes(ext)) return ext === 'css' ? ['/*', '*/'] : ['//', ''];
  if (['html', 'htm', 'xml', 'svg', 'md', 'markdown', 'vue', 'svelte', 'astro', 'xhtml', 'plist'].includes(ext)) return ['<!--', '-->'];
  return ['//', ''];
}

// The whole lines the selection touches: [start, end) offsets in the text.
// A selection ending at the start of a line does not take that line.
function edkLines(ta) {
  const v = ta.value;
  const a = ta.selectionStart;
  let b = ta.selectionEnd;
  if (b > a && v[b - 1] === '\n') b--;
  const start = v.lastIndexOf('\n', a - 1) + 1;
  let end = v.indexOf('\n', b);
  if (end < 0) end = v.length;
  return [start, end];
}

// Replace [from, to) with text through the editing pipeline (keeps undo),
// then select [selA, selB].
function edkPut(ta, from, to, text, selA, selB) {
  ta.setSelectionRange(from, to);
  // An empty insertText is a no-op in some engines; delete is the same edit.
  const done = text === '' ? from === to || document.execCommand('delete') : document.execCommand('insertText', false, text);
  if (!done) {
    ta.setRangeText(text, from, to, 'end');
    ta.dispatchEvent(new Event('input', { bubbles: true }));
  }
  ta.setSelectionRange(selA, selB);
}

function edkToggleComment(ta) {
  const [open, close] = edkComment(doc_()?.path);
  const [s, e] = edkLines(ta);
  const lines = ta.value.slice(s, e).split('\n');
  const body = lines.filter(l => l.trim());
  if (!body.length) return;
  const has = l => {
    const t = l.trimStart();
    return t.startsWith(open) && (!close || t.trimEnd().endsWith(close));
  };
  const remove = body.every(has);
  const ind = Math.min(...body.map(l => l.length - l.trimStart().length));
  const out = lines.map(l => {
    if (!l.trim()) return l;
    if (remove) {
      const i = l.indexOf(open);
      let rest = l.slice(i + open.length);
      if (rest.startsWith(' ')) rest = rest.slice(1);
      if (close) {
        const j = rest.lastIndexOf(close);
        rest = rest.slice(0, j).replace(/ $/, '') + rest.slice(j + close.length);
      }
      return l.slice(0, i) + rest;
    }
    return l.slice(0, ind) + open + ' ' + l.slice(ind) + (close ? ' ' + close : '');
  }).join('\n');
  const a = ta.selectionStart, b = ta.selectionEnd;
  const d = out.length - (e - s);
  if (a === b) {
    const firstDelta = out.split('\n')[0].length - lines[0].length;
    const p = Math.max(s, a + firstDelta);
    edkPut(ta, s, e, out, p, p);
  } else {
    edkPut(ta, s, e, out, s, Math.max(s, b + d));
  }
}

function edkMove(ta, dir) {
  const v = ta.value;
  const [s, e] = edkLines(ta);
  const a = ta.selectionStart, b = ta.selectionEnd;
  const block = v.slice(s, e);
  if (dir < 0) {
    if (s === 0) return;
    const ps = v.lastIndexOf('\n', s - 2) + 1;
    const prev = v.slice(ps, s - 1);
    edkPut(ta, ps, e, block + '\n' + prev, a - prev.length - 1, b - prev.length - 1);
  } else {
    if (e >= v.length) return;
    let ne = v.indexOf('\n', e + 1);
    if (ne < 0) ne = v.length;
    const next = v.slice(e + 1, ne);
    edkPut(ta, s, ne, next + '\n' + block, a + next.length + 1, b + next.length + 1);
  }
}

function edkCopy(ta, dir) {
  const [s, e] = edkLines(ta);
  const a = ta.selectionStart, b = ta.selectionEnd;
  const block = ta.value.slice(s, e);
  // Insert after the block; going down, the selection follows the copy.
  const shift = dir > 0 ? block.length + 1 : 0;
  edkPut(ta, e, e, '\n' + block, a + shift, b + shift);
}

function edkDelete(ta) {
  const v = ta.value;
  let [s, e] = edkLines(ta);
  if (e < v.length) e++;
  else if (s > 0) s--;
  const col = ta.selectionStart - (v.lastIndexOf('\n', ta.selectionStart - 1) + 1);
  const rest = v.slice(0, s) + v.slice(e);
  const ls = s > 0 && e >= v.length ? rest.lastIndexOf('\n', s - 1) + 1 : s;
  let le = rest.indexOf('\n', ls);
  if (le < 0) le = rest.length;
  const p = Math.min(ls + col, le);
  edkPut(ta, s, e, '', p, p);
}

function edkIndent(ta, out) {
  const [s, e] = edkLines(ta);
  const a = ta.selectionStart, b = ta.selectionEnd;
  const lines = ta.value.slice(s, e).split('\n');
  let first = 0, total = 0;
  const next = lines.map((l, i) => {
    let n;
    if (!out) n = EDK_INDENT + l;
    else if (l.startsWith('\t')) n = l.slice(1);
    else n = l.slice(Math.min(EDK_INDENT.length, l.length - l.trimStart().length));
    const d = n.length - l.length;
    if (i === 0) first = d;
    total += d;
    return n;
  }).join('\n');
  if (!total) return;
  edkPut(ta, s, e, next, Math.max(s, a + first), Math.max(s, b + total));
}

function edkNewLine(ta, above) {
  const v = ta.value;
  const [s, e] = edkLines(ta);
  const line = v.slice(s, v.indexOf('\n', s) < 0 ? v.length : v.indexOf('\n', s));
  const ind = line.match(/^[ \t]*/)[0];
  if (above) edkPut(ta, s, s, ind + '\n', s + ind.length, s + ind.length);
  else edkPut(ta, e, e, '\n' + ind, e + 1 + ind.length, e + 1 + ind.length);
}

function edkSelectLine(ta) {
  const v = ta.value;
  const [s, e] = edkLines(ta);
  const whole = ta.selectionStart === s && (ta.selectionEnd === e + 1 || ta.selectionEnd === v.length) && ta.selectionEnd > s;
  let end;
  if (whole) {
    end = v.indexOf('\n', ta.selectionEnd);
    end = end < 0 ? v.length : end + 1;
  } else {
    end = Math.min(v.length, e + 1);
  }
  ta.setSelectionRange(s, end);
}

/** Handles a keydown in px0's edit textarea; true when the key was used. */
function edkKeydown(e, ta) {
  const mod = e.metaKey || e.ctrlKey;
  const k = e.key;
  const code = e.code || '';
  const is = (c, ...keys) => code === c || keys.includes(k);
  let run = null;
  if (mod && !e.altKey && is('Slash', '/')) run = () => edkToggleComment(ta);
  else if (e.altKey && !mod && (k === 'ArrowUp' || k === 'ArrowDown')) {
    const dir = k === 'ArrowUp' ? -1 : 1;
    run = e.shiftKey ? () => edkCopy(ta, dir) : () => edkMove(ta, dir);
  } else if (mod && e.shiftKey && is('KeyK', 'k', 'K')) run = () => edkDelete(ta);
  else if (mod && !e.shiftKey && (is('BracketRight', ']') || is('BracketLeft', '['))) run = () => edkIndent(ta, is('BracketLeft', '['));
  else if (k === 'Tab' && e.shiftKey && !mod && !e.altKey) run = () => edkIndent(ta, true);
  else if (mod && k === 'Enter') run = () => edkNewLine(ta, e.shiftKey);
  else if (mod && !e.shiftKey && !e.altKey && is('KeyL', 'l', 'L')) run = () => edkSelectLine(ta);
  else if (e.altKey && !mod && (k === 'ArrowLeft' || k === 'ArrowRight')) {
    // The textarea's own word jump; keep px0's ⌥←/→ (back/forward) out of it.
    e.stopPropagation();
    return true;
  }
  if (!run) return false;
  e.preventDefault();
  e.stopPropagation();
  run();
  return true;
}

window.pxiEdit = {
  init(ta, lineTop, deps) {
    doc_ = deps.doc_;
    initEditHighlight(ta, lineTop);
    ehlSchedule();
  },
  schedule: ehlSchedule,
  keydown: edkKeydown,
};
})();
