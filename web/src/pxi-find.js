// web/src/pxi-find.js
// pxi: VS Code's find options in the find bar. px0 has Match Case; pxi adds
// Match Whole Word, Use Regular Expression, Find in Selection and Replace.
// This file holds what every find runs (the matching); the extra buttons, their
// keys and the Replace row are built on the first ⌘F by web/pxi/find.js.
// Top-level names start with fx (the Node fallback bundler shares one scope).
import { $ } from './state.js';

const fxOn = k => !!$('#find-' + k)?.classList.contains('on');
// Find in Selection: pick is the selection when the bar opened, sel the scope in use.
export const fx = { pick: null, sel: null };

// The query as a global RegExp, or null when it is not a valid pattern.
export function fxRegex(q, cs = fxOn('case'), word = fxOn('word'), re = fxOn('re')) {
  let src = re ? q : q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  if (word) src = '\\b(?:' + src + ')\\b';
  try { return new RegExp(src, cs ? 'g' : 'gi'); } catch { return null; }
}

// Everything a find depends on besides the query and Match Case.
export const fxKey = () => (fxOn('word') ? 'w' : '') + (fxOn('re') ? 'r' : '') + (fx.sel ? fx.sel.a + '-' + fx.sel.b : '');
export const fxParams = () => ({ word: fxOn('word') ? 1 : '', re: fxOn('re') ? 1 : '' });

// [start, end) of each non-empty match in s.
export function fxMatches(rx, s) {
  const out = [];
  rx.lastIndex = 0;
  for (let m; (m = rx.exec(s));) {
    if (m[0]) out.push([m.index, rx.lastIndex]);
    else rx.lastIndex++;
  }
  return out;
}

// Edit-mode hits: one per match, with offsets into the whole text.
export function fxLineHits(lines, rx) {
  const hits = [];
  let off = 0;
  lines.forEach((l, i) => {
    fxMatches(rx, l).forEach(([s, e], n) => hits.push({ line: i + 1, n, start: off + s, end: off + e }));
    off += l.length + 1;
  });
  return hits.filter(fxIn);
}

// Whether a hit is inside the Find in Selection scope (lines, or characters when editing).
export function fxIn(h) {
  const s = fx.sel;
  return !s || (s.c ? h.start == null || (h.start >= s.a && h.end <= s.b) : h.line >= s.a && h.line <= s.b);
}

// Marks each match in one line of code, also where it crosses syntax colours;
// returns the <mark>s of each match.
export function fxMark(el, rx) {
  if (!el) return [];
  const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT), nodes = [];
  for (let n = w.nextNode(); n; n = w.nextNode()) nodes.push(n);
  const ms = fxMatches(rx, nodes.map(n => n.nodeValue).join('')), parts = [], out = ms.map(() => []);
  let at = 0;
  for (const n of nodes) {
    const len = n.nodeValue.length;
    ms.forEach(([s, e], k) => { const a = Math.max(s, at), b = Math.min(e, at + len); if (a < b) parts.push([n, a - at, b - at, k]); });
    at += len;
  }
  // Last first: splitting a text node keeps the offsets before the split valid.
  for (let i = parts.length - 1; i >= 0; i--) {
    const [n, a, b, k] = parts[i];
    const mid = a ? n.splitText(a) : n;
    if (b - a < mid.nodeValue.length) mid.splitText(b - a);
    const mk = document.createElement('mark');
    mid.replaceWith(mk);
    mk.append(mid);
    out[k].unshift(mk);
  }
  return out;
}

// The selection as ⌘F opens the bar, for Find in Selection.
export function fxSnap(d, ta) {
  fx.pick = null;
  if (d.isEditing) {
    if (ta.selectionStart < ta.selectionEnd) fx.pick = { a: ta.selectionStart, b: ta.selectionEnd, c: 1 };
    return;
  }
  const s = getSelection(), row = n => +((n?.nodeType === 1 ? n : n?.parentElement)?.closest('.row[data-l]')?.dataset.l || 0);
  let a = d.selAnchor?.line, b = d.cur;
  if (!a && s && !s.isCollapsed) { a = row(s.anchorNode); b = row(s.focusNode); }
  if (a && b) fx.pick = { a: Math.min(a, b), b: Math.max(a, b) };
}

// Builds the buttons and the Replace row once (web/pxi/find.js), then opens it if asked.
let fxLoading = 0;
export function fxLoad(deps, replace) {
  if (window.pxiFind) return window.pxiFind(deps, replace);
  if (fxLoading++) return;
  const s = document.createElement('script');
  s.src = 'static/pxi/find.js';
  s.onload = () => window.pxiFind(deps, replace);
  document.head.append(s);
}
