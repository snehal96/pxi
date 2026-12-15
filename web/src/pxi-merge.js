// web/src/pxi-merge.js
// pxi: a 3-way merge view for a file with conflicts (git status "!"). A
// toggle in the editor toolbar switches between it and px0's text view with
// the conflict markers; the choice is remembered. The view is web/pxi/merge.js,
// loaded the first time it shows, and fork_merge.go gives it each conflict's base.
// Top-level names are prefixed mrg (the Node fallback bundler shares one scope).
import { $, doc_, api, apiPostJson } from './state.js';
import { on } from './bus.js';
import { showToast } from './ui.js';
import { reloadOpenTabs } from './tabs.js';

const MRG_KEY = 'pxi.mergeView';
const mrgPaths = new Set();
let mrgBtn = null;
let mrgLoading = false;

const mrgWanted = () => { try { return localStorage.getItem(MRG_KEY) !== 'text'; } catch { return true; } };

// Called with each git status: the files that have conflicts.
export function pxiConflicts(statuses) {
  mrgPaths.clear();
  for (const p in statuses) if (statuses[p] === '!') mrgPaths.add(p);
  mrgSync();
}

function mrgSync() {
  const d = doc_();
  const c = !!d && mrgPaths.has(d.path) && !d.diffRef && !d.isEditing; // over the text or the diff view
  const want = c && mrgWanted() ? d.path : '';
  if (mrgBtn) {
    // Only what changed: the observer below watches these attributes.
    if (mrgBtn.hidden !== !c) mrgBtn.hidden = !c;
    if (mrgBtn.classList.contains('on') !== !!want) mrgBtn.classList.toggle('on', !!want);
  }
  if (window.pxiMerge) { window.pxiMerge(want); return; }
  if (!want || mrgLoading) return;
  mrgLoading = true;
  const s = document.createElement('script');
  s.src = 'static/pxi/merge.js';
  s.onload = () => { window.pxiMergeInit({ doc_, api, apiPostJson, showToast, reloadOpenTabs }); mrgSync(); };
  s.onerror = () => { mrgLoading = false; s.remove(); };
  document.head.append(s);
}

export function initMerge() {
  const sw = $('#view-switches');
  if (sw) {
    mrgBtn = document.createElement('button');
    mrgBtn.id = 'pxi-merge-btn';
    mrgBtn.type = 'button';
    mrgBtn.hidden = true;
    mrgBtn.title = '3-way merge view (off: the text with conflict markers)'; // icon: shell.css
    mrgBtn.addEventListener('mousedown', e => e.preventDefault());
    mrgBtn.addEventListener('click', () => {
      try { localStorage.setItem(MRG_KEY, mrgWanted() ? 'text' : '3way'); } catch {}
      mrgSync();
    });
    sw.prepend(mrgBtn);
    // Edit and diff mode change these controls; that is when to check again.
    new MutationObserver(mrgSync).observe(sw, { subtree: true, attributes: true, attributeFilter: ['class', 'hidden'] });
  }
  on('tab:activated', mrgSync);
  on('tab:closed', mrgSync);
  on('tabs:cleared', mrgSync);
}
