// Light or dark, and the accent, set on <html> before the page paints. The theme: the one picked in
// Settings, else the system's. The accent: the Q2's last one (accent.js keeps its variables here),
// unless Follow Q2 Accent is off; without one, tokens.css's black and white.
// window.DeckTheme.pick('light' | 'dark' | null) picks a theme, null following the system again;
// .setAccent(vars) and .follow(bool) are accent.js's.
(function () {
  'use strict';
  const KEY = 'deck-theme';
  const ACCENT = 'deck-accent-vars';
  const FOLLOW = 'deck-accent-follow';
  const root = document.documentElement;
  const dark = matchMedia('(prefers-color-scheme: dark)');
  const NAMES = ['--brand', '--accent', '--accent-fill', '--on-accent', '--accent-soft'];
  const get = (k) => { try { return localStorage.getItem(k); } catch { return null; } };
  const put = (k, v) => {
    try {
      if (v == null) localStorage.removeItem(k);
      else localStorage.setItem(k, v);
    } catch {
      // Kept for this visit only.
    }
  };
  let picked = get(KEY);
  if (picked !== 'light' && picked !== 'dark') picked = null;
  let follow = get(FOLLOW) !== '0';
  let vars = null;
  try { vars = JSON.parse(get(ACCENT) || 'null'); } catch { vars = null; }

  function apply() {
    const theme = picked ?? (dark.matches ? 'dark' : 'light');
    root.dataset.theme = theme;
    const set = follow && vars ? vars[theme] : null;
    for (const name of NAMES) {
      if (set?.[name]) root.style.setProperty(name, set[name]);
      else root.style.removeProperty(name);
    }
    for (const meta of document.querySelectorAll('meta[name=theme-color]')) {
      meta.content = theme === 'dark' ? '#0b0b0d' : '#f5f5f7';
      meta.removeAttribute('media');
    }
    window.dispatchEvent(new Event('deck-theme'));
  }

  apply();
  dark.addEventListener('change', apply);
  window.DeckTheme = {
    get picked() { return picked; },
    get following() { return follow; },
    pick(theme) {
      picked = theme;
      put(KEY, theme);
      apply();
    },
    // vars: { light: { '--brand': … }, dark: { … } }, or null for black and white.
    setAccent(next) {
      vars = next;
      put(ACCENT, next ? JSON.stringify(next) : null);
      apply();
    },
    follow(on) {
      follow = on;
      put(FOLLOW, on ? null : '0');
      apply();
    },
  };
})();
