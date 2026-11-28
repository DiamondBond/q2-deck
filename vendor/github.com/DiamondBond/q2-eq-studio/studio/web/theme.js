// Light or dark, set on <html> before the page paints: the one picked here, else the system's.
// window.Q2Theme.pick('light' | 'dark' | null) picks one, null following the system again. Each
// change, picked or the system's, is a q2-theme event on window, for app.js to redraw the graph.
(function () {
  'use strict';
  const KEY = 'eq-studio-theme';
  const root = document.documentElement;
  const dark = matchMedia('(prefers-color-scheme: dark)');
  let picked = null;
  try {
    const stored = localStorage.getItem(KEY);
    if (stored === 'light' || stored === 'dark') picked = stored;
  } catch {
    // Private browsing: the system's, then.
  }

  function apply() {
    const theme = picked ?? (dark.matches ? 'dark' : 'light');
    root.dataset.theme = theme;
    for (const meta of document.querySelectorAll('meta[name=theme-color]')) meta.content = theme === 'dark' ? '#0d0e10' : '#f2f2f7';
    window.dispatchEvent(new Event('q2-theme'));
  }

  apply();
  dark.addEventListener('change', apply);
  window.Q2Theme = {
    get picked() { return picked; },
    pick(theme) {
      picked = theme;
      try {
        if (theme) localStorage.setItem(KEY, theme);
        else localStorage.removeItem(KEY);
      } catch {
        // Kept for this visit only.
      }
      apply();
    },
  };
})();
