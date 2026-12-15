// web/src/pxi-remote.js
// pxi: the Remote view (activity bar): browse a folder on an SSH host and read
// its files (fork_remote.go). The view is web/pxi/remote.js, a plain script
// loaded the first time the view opens, so it is not in the bundle.
// Top-level names are prefixed rmt (Node fallback bundler).
import { $, api, apiPostJson, esc } from './state.js';
import { showToast } from './ui.js';
import { openFile } from './tabs.js';
import { fileKind } from './tree.js';

let rmtWant = false;
let rmtLoading = false;

export function setRemoteVisible(on) {
  rmtWant = on;
  if (window.pxiRemote) return window.pxiRemote(on);
  if (!on || rmtLoading) return;
  rmtLoading = true;
  const s = document.createElement('script');
  s.src = 'static/pxi/remote.js';
  s.onload = () => {
    window.pxiRemoteInit({ $, api, apiPostJson, esc, showToast, openFile, fileKind });
    window.pxiRemote(rmtWant);
  };
  s.onerror = () => { rmtLoading = false; s.remove(); showToast('!', 'Could not load the Remote view'); };
  document.head.append(s);
}
