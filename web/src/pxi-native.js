// web/src/pxi-native.js
// pxi: the bridge to the Mac app's native title bar (macos/Sources): its back
// and forward buttons walk px0's navigation history, its search box opens
// quick open, and it takes the theme's colours. Only active inside the app;
// adds no DOM.
import { S, api } from './state.js';
import { openFile } from './tabs.js';
import { showToast } from './ui.js';
import { go } from './history.js';
import { openPalette } from './palette.js';
import { openClaude } from './pxi-claude.js';

export function initNative() {
  const bridge = window.webkit?.messageHandlers?.pxi;
  if (!bridge) return; // a browser, not the Mac app
  // ⌘C and px0's Copy buttons: the app writes the clipboard (TitleBar.swift).
  // WebKit's own clipboard API can refuse a write inside the app's window.
  window.pxiNativeCopy = (text, html) => {
    if (typeof text !== 'string') return false;
    bridge.postMessage({ type: 'copy', text, html: typeof html === 'string' ? html : '' });
    return true;
  };
  window.pxiNative = {
    back: () => go(-1),
    forward: () => go(1),
    quickOpen: () => openPalette('file'),
    commands: () => openPalette('command'),
    // A notification was clicked.
    openClaude: (session, where) => openClaude({ session, where }),
    // For scripts the app loads on demand (web/pxi/session.js).
    lib: { api, openFile, showToast },
  };
  const nativePost = () => {
    const cs = getComputedStyle(document.body);
    const v = n => cs.getPropertyValue(n).trim();
    bridge.postMessage({
      type: 'theme',
      bar: v('--pxi-activity-bg') || v('--bg2'),
      fg: v('--fg'),
      dim: v('--dim'),
      field: v('--pxi-input-bg') || v('--bg'),
      // "auto": the window follows the system, so the page can too (pxi-theme.js).
      scheme: document.documentElement.hasAttribute('data-pxi-theme-auto') ? 'auto'
        : getComputedStyle(document.documentElement).colorScheme || 'dark',
      name: S.meta?.name || '',
    });
  };
  nativePost();
  new MutationObserver(nativePost).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-pxi-theme-auto'] });
}
