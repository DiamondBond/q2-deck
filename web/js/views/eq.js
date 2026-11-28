// EQ: EQ Studio's editor (the server's /eq/) in a frame, there while EQ Studio is installed on the
// card, which each page load asks. Deck's theme and accent go into it as they change.

import { h } from '../dom.js';
import { getJSON } from '../api.js';
import { go } from '../router.js';
import { accentVars } from '../accent-core.js';
import { activeAccent } from '../accent.js';

export const eq = { installed: false };

// Whether EQ Studio is installed. The sidebar's EQ shows if it is.
export async function checkEQ() {
  try {
    eq.installed = (await getJSON('/api/eq')).installed === true;
  } catch {
    eq.installed = false;
  }
  document.querySelector('.sidebar [data-nav=eq]').hidden = !eq.installed;
}

const SHARED = ['--accent', '--accent-fill', '--on-accent', '--accent-soft']; // the editor's names too

export function eqView() {
  if (!eq.installed) {
    queueMicrotask(() => go('#/', { replace: true }));
    return null;
  }
  const frame = h('iframe.eq-frame', { src: '/eq/', title: 'EQ' });
  // The editor in Deck's colours, its own theme button hidden: Deck's Settings picks the theme.
  const sync = () => {
    const doc = frame.contentDocument;
    const theme = frame.contentWindow?.Q2Theme;
    if (!doc || !theme) return;
    const vars = accentVars(activeAccent())[document.documentElement.dataset.theme];
    for (const name of SHARED) doc.documentElement.style.setProperty(name, vars[name]);
    doc.getElementById('theme')?.setAttribute('hidden', '');
    theme.pick(window.DeckTheme?.picked ?? null); // last: a pick has the editor read its colours again
  };
  frame.addEventListener('load', () => {
    sync();
    frame.classList.add('ready');
  });
  addEventListener('deck-theme', sync);
  return {
    el: h('div.eq-page', null, frame),
    title: 'EQ',
    onLibrary() {}, // the editor stays as it is, mid-edit
    destroy: () => removeEventListener('deck-theme', sync),
  };
}
