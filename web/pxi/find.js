// web/pxi/find.js: the rest of VS Code's find options, built on the first ⌘F
// (web/src/pxi-find.js loads it and holds the matching). Not bundled: a plain
// script that sets window.pxiFind. It adds Match Whole Word, Use Regular
// Expression and Find in Selection next to px0's Match Case, and the Replace
// row: Preserve Case, Replace and Replace All. Replacing edits the file in edit
// mode; from the viewer it switches the file to edit mode first, so ⌘Z undoes
// it and nothing is saved until ⌘S. Styles: web/pxi/shell.css.
(function () {
const mac = /mac|iphone|ipad/i.test(navigator.platform);
const alt = k => (mac ? '⌥⌘' : 'Alt+') + k;
const icon = d => '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + d + '</svg>';
let D, bar, rrow, rin, rtog;

const on = k => !!document.getElementById('find-' + k)?.classList.contains('on');

function button(id, title, html, cls) {
  const b = document.createElement('button');
  b.type = 'button';
  b.id = 'find-' + id;
  b.title = title;
  b.innerHTML = html;
  if (cls) { b.className = cls; b.setAttribute('aria-pressed', 'false'); }
  return b;
}

function build() {
  bar = document.getElementById('findbar');
  bar.classList.add('fx');
  const cs = document.getElementById('find-case');
  cs.title = 'Match Case (' + alt('C') + ')';
  cs.classList.add('fx-opt');
  cs.after(button('word', 'Match Whole Word (' + alt('W') + ')', '<u>ab</u>', 'fx-opt'),
    button('re', 'Use Regular Expression (' + alt('R') + ')', '.*', 'fx-opt'));
  document.getElementById('find-next').after(button('sel', 'Find in Selection (' + alt('L') + ')',
    icon('<path d="M2 4h12M2 8h12M2 12h7"/>'), 'fx-opt'));
  rtog = button('rtog', 'Toggle Replace (' + alt('F') + ')', icon('<path d="M6 4l4 4-4 4"/>'));
  bar.prepend(rtog);

  rrow = document.createElement('div');
  rrow.id = 'find-rrow';
  rrow.hidden = true;
  rin = document.createElement('input');
  rin.id = 'find-rinput';
  rin.type = 'text';
  rin.spellcheck = false;
  rin.autocomplete = 'off';
  rin.placeholder = 'Replace';
  rin.setAttribute('aria-label', 'Replace');
  rrow.append(rin,
    button('keep', 'Preserve Case (' + alt('P') + ')', 'AB', 'fx-opt'),
    button('rone', 'Replace (' + (mac ? '⇧⌘1' : 'Ctrl+Shift+1') + ' or Enter)', icon('<path d="M2 5h8M7 2l3 3-3 3"/><rect x="8.5" y="9" width="5.5" height="5" rx="1"/>')),
    button('rall', 'Replace All (' + alt('Enter') + ')', icon('<path d="M2 5h6M5 2l3 3-3 3"/><rect x="9" y="2" width="5" height="4.5" rx="1"/><rect x="9" y="9.5" width="5" height="4.5" rx="1"/>')));
  bar.append(rrow);

  for (const k of ['word', 're', 'sel', 'keep']) document.getElementById('find-' + k).addEventListener('click', () => toggle(k));
  rtog.addEventListener('click', () => showReplace(rrow.hidden));
  document.getElementById('find-rone').addEventListener('click', replaceOne);
  document.getElementById('find-rall').addEventListener('click', replaceAll);
  window.pxiFindKey = onKey; // shortcuts.js asks first, before its own keys (⌥W closes a tab)
  // Closing the bar ends Find in Selection, as in VS Code.
  new MutationObserver(() => {
    if (!bar.hidden || !on('sel')) return;
    document.getElementById('find-sel').classList.remove('on');
    D.fx.sel = null;
  }).observe(bar, { attributes: true, attributeFilter: ['hidden'] });
}

function showReplace(show) {
  rrow.hidden = !show;
  bar.classList.toggle('fx-r', show);
  rtog.setAttribute('aria-expanded', String(show));
  if (show) (D.findInput.value ? rin : D.findInput).focus();
}

// The scope for Find in Selection: the selection when ⌘F opened the bar, else the cursor's line.
function scope() {
  if (D.fx.pick) return D.fx.pick;
  const d = D.doc_(), t = D.editTextarea;
  if (d?.isEditing && t) {
    const v = t.value, at = t.selectionStart;
    const e = v.indexOf('\n', at);
    return { a: v.lastIndexOf('\n', at - 1) + 1, b: e < 0 ? v.length : e, c: 1 };
  }
  return { a: d?.cur || 1, b: d?.cur || 1 };
}

function toggle(k) {
  if (k === 'case') { document.getElementById('find-case').click(); return; }
  const b = document.getElementById('find-' + k);
  const now = b.classList.toggle('on');
  b.setAttribute('aria-pressed', String(now));
  if (k === 'keep') return;
  if (k === 'sel') D.fx.sel = now ? scope() : null;
  const d = D.doc_();
  if (!d?.isEditing) D.runFind();
  else if (D.findInput.value) D.executeFind(0);
}

// True when the key was the find bar's.
function onKey(e) {
  if (bar.hidden) return false;
  const inBar = bar.contains(document.activeElement);
  const opt = e.altKey && !e.shiftKey && (mac ? e.metaKey && !e.ctrlKey : !e.metaKey && !e.ctrlKey && inBar);
  const k = opt && { KeyC: 'case', KeyW: 'word', KeyR: 're', KeyL: 'sel', KeyP: 'keep' }[e.code];
  const plain = !e.altKey && !e.metaKey && !e.ctrlKey;
  let run = null;
  if (k) run = () => toggle(k);
  else if (opt && e.key === 'Enter') run = replaceAll;
  else if (!rrow.hidden && e.shiftKey && (mac ? e.metaKey : e.ctrlKey) && e.code === 'Digit1') run = replaceOne;
  else if (e.key === 'Tab' && plain && !rrow.hidden && e.target === (e.shiftKey ? rin : D.findInput)) run = () => (e.shiftKey ? D.findInput : rin).focus();
  else if (e.key === 'Enter' && plain && !e.shiftKey && e.target === rin) run = replaceOne;
  if (!run) return false;
  e.preventDefault();
  e.stopPropagation();
  run();
  return true;
}

// Replacing works on the file's text in edit mode; switch to it first if the file allows.
async function editable() {
  const d = D.doc_();
  if (!d) return false;
  if (!d.isEditing) {
    await D.enterEditMode();
    if (D.doc_() !== d || !d.isEditing) {
      D.showToast('Replace', 'This file can’t be edited here.');
      return false;
    }
  }
  return true;
}

// The match behind a hit, run on its line as the find did, so ^, $ and groups mean the same.
function matchAt(text, h, rx) {
  const from = text.lastIndexOf('\n', h.start - 1) + 1;
  const end = text.indexOf('\n', h.start);
  const line = text.slice(from, end < 0 ? text.length : end), col = h.start - from;
  rx.lastIndex = 0;
  for (let m; (m = rx.exec(line));) {
    if (m.index === col && m[0]) return m;
    if (m.index > col) break;
    if (!m[0]) rx.lastIndex++;
  }
  return null;
}

// The replacement for one match: $1, $<name>, $& and \n, \t with a regular expression.
function replacement(m) {
  let r = rin.value;
  if (on('re')) {
    r = r.replace(/\\([nt\\])/g, (_, c) => (c === 'n' ? '\n' : c === 't' ? '\t' : '\\'))
      .replace(/\$(\$|&|\d{1,2}|<([^>]+)>)/g, (t, k, name) =>
        k === '$' ? '$' : k === '&' ? m[0] : name ? (m.groups?.[name] ?? '')
          : m[+k] ?? (k.length > 1 && m[+k[0]] != null ? m[+k[0]] + k[1] : t));
  }
  if (on('keep') && r) {
    const s = m[0];
    if (s === s.toUpperCase()) r = r.toUpperCase();
    else if (s === s.toLowerCase()) r = r.toLowerCase();
    else if (s[0] === s[0].toUpperCase()) r = r[0].toUpperCase() + r.slice(1);
  }
  return r;
}

// Puts text in place of [a, b) as typing would, so ⌘Z undoes it.
function put(a, b, text) {
  const t = D.editTextarea, top = t.scrollTop;
  t.focus();
  t.setSelectionRange(a, b);
  if (!document.execCommand(text ? 'insertText' : 'delete', false, text)) {
    t.setRangeText(text, a, b, 'end');
    t.dispatchEvent(new Event('input'));
  }
  t.scrollTop = top;
}

function grow(by) {
  if (D.fx.sel?.c) D.fx.sel.b += by;
}

async function replaceOne() {
  if (!await editable()) return;
  // As in VS Code, the first press only finds when nothing is found yet.
  if (!D.isFindCurrent() || !D.S.find?.editing) { await D.executeFind(0); rin.focus(); return; }
  const f = D.S.find, h = f.hits[f.active];
  const m = h && matchAt(D.editTextarea.value, h, f.rx);
  if (!m) return;
  const r = replacement(m);
  put(h.start, h.end, r);
  grow(r.length - (h.end - h.start));
  await D.executeFind(0);
  const hits = D.S.find?.hits || [];
  const next = hits.findIndex(x => x.start >= h.start + r.length);
  if (hits.length) D.jumpToHit(next < 0 ? 0 : next);
  rin.focus();
}

async function replaceAll() {
  if (!await editable()) return;
  await D.executeFind(0);
  const f = D.S.find, hits = f?.hits || [];
  if (!hits.length) { rin.focus(); return; }
  const text = D.editTextarea.value, a = hits[0].start, b = hits[hits.length - 1].end;
  let out = '', at = a;
  for (const h of hits) {
    const m = matchAt(text, h, f.rx);
    out += text.slice(at, h.start) + (m ? replacement(m) : text.slice(h.start, h.end));
    at = h.end;
  }
  put(a, b, out + text.slice(at, b));
  grow(out.length + (b - at) - (b - a));
  D.showToast('Replaced', hits.length + (hits.length === 1 ? ' match' : ' matches'));
  await D.executeFind(0);
  rin.focus();
}

window.pxiFind = (deps, replace) => {
  D = deps;
  if (!bar) build();
  // Each ⌘F scopes Find in Selection to the selection it was pressed on.
  if (on('sel') && D.fx.pick) D.fx.sel = D.fx.pick;
  showReplace(!!replace);
  if (!replace) D.findInput.focus();
};
})();
