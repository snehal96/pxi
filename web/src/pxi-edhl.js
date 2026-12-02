// web/src/pxi-edhl.js
// Loader for edit mode's extras (web/pxi/edit.js): syntax colours under the
// textarea and VS Code's line-editing keys. The script loads the first time a
// file is edited, so pages that never edit don't carry it.
// Top-level names are prefixed edl (Node fallback bundler).
import { doc_ } from './state.js';

/** Calls the loaded script (schedule, keydown); undefined until it loads. */
export const edlCall = (fn, ...a) => window.pxiEdit?.[fn](...a);

/** Called once from initEditView; loads the script when edit mode first opens. */
export function edlInit(ta, lineTop) {
  const view = ta.closest('#editview');
  const mo = new MutationObserver(() => {
    if (view.hidden) return;
    mo.disconnect();
    const s = document.createElement('script');
    s.src = 'static/pxi/edit.js';
    s.onload = () => edlCall('init', ta, lineTop, { doc_ });
    document.head.append(s);
  });
  mo.observe(view, { attributes: true, attributeFilter: ['hidden'] });
}
