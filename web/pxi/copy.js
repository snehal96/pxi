// web/pxi/copy.js: selecting and copying code in the file view, fixed where
// px0's virtual rows let it go wrong. Not bundled (index.html loads it after
// app.js), and it reads only the page's DOM: rows are .row[data-l] with the
// line's text in .c, inside #rows. (Highlighted comments are span.c too, hence "> .c".)
//
// - A drag that starts in the code stays in the code. Past the last line it
//   runs to the end of the file; into the sidebar, the status bar or the blank
//   space under a short file (.env) it stops at the code's edge. WebKit used to
//   drop such a selection, or take the sidebar with it.
// - A selection whose ends scroll out of the rendered rows is remembered as
//   lines and columns, and ⌘C copies those lines from the file, not the rows
//   that replaced them.
// - ⌘C with nothing selected leaves the clipboard alone instead of emptying it.
// - In the Mac app, navigator.clipboard.writeText goes through the app, which
//   WebKit's own clipboard sometimes refuses there (Copy Path and the like).
(function () {
const rowsEl = document.getElementById('rows');
const vp = document.getElementById('viewport');
if (!rowsEl || !vp) return;

// ---------- positions: { l: line, c: column in the line's text }

function codeOf(node) {
  const el = node && (node.nodeType === 1 ? node : node.parentElement);
  const c = el && el.closest('.row > .c');
  return c && rowsEl.contains(c) ? c : null;
}

function posOf(node, off) {
  const code = codeOf(node);
  if (!code) return null;
  const r = document.createRange();
  r.selectNodeContents(code);
  r.setEnd(node, off);
  return { l: +code.parentElement.dataset.l, c: r.toString().length };
}

// A DOM point for a position, or null when its line is not rendered.
function pointOf(p) {
  const row = rowsEl.querySelector('.row[data-l="' + p.l + '"]');
  const code = row && row.querySelector(':scope > .c');
  if (!code) return null;
  const walk = document.createTreeWalker(code, NodeFilter.SHOW_TEXT);
  let at = 0;
  for (let n = walk.nextNode(); n; n = walk.nextNode()) {
    if (p.c <= at + n.length) return [n, p.c - at];
    at += n.length;
  }
  return [code, code.childNodes.length];
}

const same = (a, b) => !!a && !!b && a.l === b.l && a.c === b.c;
const before = (a, b) => a.l < b.l || (a.l === b.l && a.c < b.c);
const lastLen = row => (row.querySelector(':scope > .c')?.textContent || '').length;
const activePath = () => {
  const t = document.querySelector('#tabs .tab.active');
  return t && !t.querySelector('.tab-ref') ? t.title : ''; // a tab pinned to a commit is not the file on disk
};

// ---------- the selection, kept as positions

let kept = null; // { path, a, f }: the true ends, while one is out of the rendered rows
let shown = null; // { a, f }: the clamped ends put on screen for it

function onSelectionChange() {
  if (drag) clampDrag();
  const sel = getSelection();
  if (!sel.rangeCount || sel.isCollapsed) { if (!shown) kept = null; return; }
  const a = posOf(sel.anchorNode, sel.anchorOffset), f = posOf(sel.focusNode, sel.focusOffset);
  if (!a || !f) return;
  if (kept && shown && kept.path === activePath()) {
    // An end still where we clamped it is the remembered one; a moved end is new.
    const keepA = same(a, shown.a), keepF = same(f, shown.f);
    kept = { path: kept.path, a: keepA ? kept.a : a, f: keepF ? kept.f : f };
    shown = keepA || keepF ? { a: keepA ? shown.a : null, f: keepF ? shown.f : null } : null;
  } else {
    kept = { path: activePath(), a, f };
    shown = null;
  }
}

// The native selection's ends, as positions (null when it has none in the code).
function nativeEnds() {
  const sel = getSelection();
  if (!sel.rangeCount || sel.isCollapsed) return null;
  return { a: posOf(sel.anchorNode, sel.anchorOffset), f: posOf(sel.focusNode, sel.focusOffset) };
}
const differs = () => { const n = nativeEnds(); return !n || !same(n.a, kept.a) || !same(n.f, kept.f); };

// After every paint: px0 restores a selection only when both ends are rendered.
function onPaint() {
  if (!kept || drag) return;
  if (kept.path !== activePath()) { kept = shown = null; return; }
  const rows = rowsEl.children;
  if (!rows.length) return;
  const first = +rows[0].dataset.l, last = +rows[rows.length - 1].dataset.l;
  const pa = pointOf(kept.a), pf = pointOf(kept.f);
  if (pa && pf) { // back on screen: show it whole again
    if (shown) { shown = null; getSelection().setBaseAndExtent(pa[0], pa[1], pf[0], pf[1]); }
    return;
  }
  const [lo, hi] = before(kept.a, kept.f) ? [kept.a, kept.f] : [kept.f, kept.a];
  const sel = getSelection();
  if (hi.l < first || lo.l > last) { // entirely off screen: nothing to show, but ⌘C still copies it
    shown = { a: null, f: null };
    sel.removeAllRanges();
    return;
  }
  const clamp = p => (p.l < first ? { l: first, c: 0 } : p.l > last ? { l: last, c: lastLen(rows[rows.length - 1]) } : p);
  shown = { a: clamp(kept.a), f: clamp(kept.f) };
  const A = pointOf(shown.a), F = pointOf(shown.f);
  if (A && F) sel.setBaseAndExtent(A[0], A[1], F[0], F[1]);
}

// ---------- drags that start in the code

let drag = null; // { x, y, anchor: [node, offset] }

function clampDrag() {
  const sel = getSelection();
  const rows = rowsEl.children;
  if (!sel.rangeCount || !rows.length) return;
  const box = vp.getBoundingClientRect();
  const lastRow = rows[rows.length - 1];
  const lastBox = lastRow.getBoundingClientRect();
  const left = rows[0].querySelector(':scope > .c').getBoundingClientRect().left;
  // Over the code itself WebKit's own choice stands. Outside it, WebKit picks
  // a spot of its own (often line 1 under a short file), so the pointer decides.
  const overCode = drag.y >= box.top && drag.y < Math.min(box.bottom, lastBox.bottom) && drag.x >= left && drag.x < box.right - 16;
  if (overCode && codeOf(sel.focusNode)) return;
  let point = null;
  if (drag.y >= lastBox.bottom && lastBox.bottom <= box.bottom) {
    // Under the file's last line (the blank space a short file leaves): its end.
    point = pointOf({ l: +lastRow.dataset.l, c: lastLen(lastRow) });
  } else {
    const y = Math.max(box.top + 1, Math.min(drag.y, box.bottom - 2)); // into the status bar: the last line in view
    const x = Math.max(left + 1, Math.min(drag.x, box.right - 16));
    const r = document.caretRangeFromPoint?.(x, y);
    if (r && codeOf(r.startContainer)) point = [r.startContainer, r.startOffset];
    else {
      const row = [...rows].find(rw => { const b = rw.getBoundingClientRect(); return y >= b.top && y < b.bottom; });
      if (row) point = pointOf({ l: +row.dataset.l, c: drag.x < left ? 0 : lastLen(row) });
    }
  }
  const anchor = codeOf(sel.anchorNode) ? [sel.anchorNode, sel.anchorOffset] : drag.anchor;
  if (point && anchor) sel.setBaseAndExtent(anchor[0], anchor[1], point[0], point[1]);
}

document.addEventListener('mousedown', e => {
  drag = null;
  if (e.target.closest?.('#footer-sel, #sel-menu')) return; // its buttons act on the selection
  if (!e.shiftKey) kept = shown = null;
  if (e.button !== 0 || e.shiftKey || e.metaKey || e.ctrlKey || !codeOf(e.target)) return;
  const r = document.caretRangeFromPoint?.(e.clientX, e.clientY);
  drag = { x: e.clientX, y: e.clientY, anchor: r && codeOf(r.startContainer) ? [r.startContainer, r.startOffset] : null };
}, true);
addEventListener('mousemove', e => { if (drag) { drag.x = e.clientX; drag.y = e.clientY; } }, true);
addEventListener('mouseup', e => {
  if (!drag) return;
  drag.x = e.clientX; drag.y = e.clientY;
  clampDrag();
  drag = null;
}, true);
addEventListener('keydown', e => { if (e.key === 'Escape') kept = shown = null; }, true);
document.addEventListener('selectionchange', onSelectionChange);
new MutationObserver(onPaint).observe(rowsEl, { childList: true });

// ---------- copy

function inField(el) {
  return !!el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'IFRAME' || el.isContentEditable);
}

const native = window.webkit?.messageHandlers?.pxi;
function write(text) {
  if (window.pxiNativeCopy?.(text)) return Promise.resolve();
  return navigator.clipboard.writeText(text);
}

addEventListener('copy', e => {
  if (inField(document.activeElement) || rowsEl.classList.contains('all')) return; // px0 and the field handle these
  const sel = getSelection();
  if (kept && kept.path === activePath() && differs()) {
    e.preventDefault();
    e.stopImmediatePropagation();
    const [lo, hi] = before(kept.a, kept.f) ? [kept.a, kept.f] : [kept.f, kept.a];
    fetch(new URL('api/raw?path=' + encodeURIComponent(kept.path), document.baseURI))
      .then(r => (r.ok ? r.text() : Promise.reject(new Error(r.statusText))))
      .then(t => {
        const lines = t.split('\n').slice(lo.l - 1, hi.l).map(s => s.replace(/\r$/, ''));
        lines[lines.length - 1] = lines[lines.length - 1].slice(0, hi.c); // before the first line's cut: they may be one line
        lines[0] = lines[0].slice(lo.c);
        return write(lines.join('\n')).then(() => window.pxiNative?.lib?.showToast('✓', 'Copied ' + (hi.l - lo.l + 1) + ' lines'));
      })
      .catch(err => window.pxiNative?.lib?.showToast('!', 'Could not copy: ' + err.message));
    return;
  }
  // Nothing selected: an empty copy would wipe what the clipboard holds.
  if (!sel.rangeCount || sel.isCollapsed) e.preventDefault();
}, true);

if (native && navigator.clipboard) {
  const orig = navigator.clipboard.writeText.bind(navigator.clipboard);
  navigator.clipboard.writeText = t => (window.pxiNativeCopy?.(String(t)) ? Promise.resolve() : orig(t));
}
})();
