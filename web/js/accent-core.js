// The page's accent from the one picked on the Q2: for each theme, variants that read on its
// surfaces. No accent, or a grey one, is black and white: ink on light, white on dark. Pure.

import { hexToRgb, rgbToHex, rgbToHsl, hslToRgb, contrast, luminance } from './color-core.js';

// The surfaces an accent sits on in each theme (tokens.css).
export const SURFACES = {
  light: ['#ffffff', '#f5f5f7', '#ececef', '#e9e9ee'],
  dark: ['#0b0b0d', '#161618', '#121214', '#1f1f22', '#232327'],
};
const BG = { light: '#f5f5f7', dark: '#0b0b0d' };

export const MONO = {
  light: { brand: '#111111', accent: '#111111', fill: '#111111', on: '#ffffff', soft: '#e3e3e8' },
  dark: { brand: '#f2f2f2', accent: '#f2f2f2', fill: '#f2f2f2', on: '#000000', soft: '#2c2c31' },
};

const WHITE = [255, 255, 255];
const BLACK = [0, 0, 0];

// "#rrggbb" (or "rrggbb", "#rgb") → [r, g, b], or null when it isn't a colour.
export function parseAccent(value) {
  if (typeof value !== 'string') return null;
  const m = value.trim().match(/^#?([0-9a-f]{3}|[0-9a-f]{6})$/i);
  return m ? hexToRgb(m[1]) : null;
}

// A grey: its channels within `spread` of each other.
export function isNeutral(rgb, spread = 12) {
  return Math.max(...rgb) - Math.min(...rgb) <= spread;
}

// Lightness moved a step at a time (toward 0 or 1) until ok(rgb), or as far as it goes.
function shift(rgb, lighter, ok) {
  const [h, s] = rgbToHsl(rgb);
  let l = rgbToHsl(rgb)[2];
  let c = rgb;
  while (!ok(c)) {
    l += lighter ? 0.01 : -0.01;
    if (l < 0 || l > 1) break;
    c = hslToRgb([h, s, Math.max(0, Math.min(1, l))]);
  }
  return c.map(Math.round);
}

const against = (theme, min) => (c) => SURFACES[theme].every((s) => contrast(c, hexToRgb(s)) >= min);

// { brand, accent, fill, on, soft } as "#rrggbb" for the theme:
// brand: icons, the scrubber, focus rings (3:1 on every surface);
// accent: text and links (4.5:1);
// fill: a button's background, with `on` its text (4.5:1 between them);
// soft: a selected row's background, the accent faint on the page.
export function scheme(value, theme) {
  const rgb = parseAccent(value);
  if (!rgb || isNeutral(rgb)) return { ...MONO[theme] };
  const lighter = theme === 'dark';
  const brand = shift(rgb, lighter, against(theme, 3));
  const bg = hexToRgb(BG[theme]);
  const k = theme === 'dark' ? 0.24 : 0.14;
  const soft = brand.map((v, i) => Math.round(v * k + bg[i] * (1 - k)));
  // Text reads on the surfaces and on a selected row.
  const accent = shift(rgb, lighter, (c) => against(theme, 4.5)(c) && contrast(c, soft) >= 4.5);
  // A button keeps white text, as the Q2's own do, the colour deepened until it reads; only a
  // light colour takes black.
  const onWhite = luminance(rgb) < 0.4;
  const on = onWhite ? WHITE : BLACK;
  const fill = shift(rgb, !onWhite, (c) => contrast(c, on) >= 4.5);
  return { brand: rgbToHex(brand), accent: rgbToHex(accent), fill: rgbToHex(fill), on: rgbToHex(on), soft: rgbToHex(soft) };
}

// The Q2's accents by name. Graphite is a grey (and in Light Mode a lighter one).
const NAMES = [
  ['#424242', 'Graphite'], ['#d8d8d8', 'Graphite'], ['#e8123f', 'Crimson'], ['#13838d', 'Tidal'],
  ['#8c732c', 'Champagne'], ['#2a6ad8', 'Cobalt'], ['#447cdd', 'Cobalt'], ['#c45400', 'Tangerine'], ['#903868', 'Plum'],
  ['#647f34', 'Green'],
];

// The Q2's name for an accent (the nearest of them, when close), or null.
export function accentName(value) {
  const rgb = parseAccent(value);
  if (!rgb) return null;
  let best = null;
  let bestD = Infinity;
  for (const [hex, name] of NAMES) {
    const c = hexToRgb(hex);
    const d = Math.hypot(c[0] - rgb[0], c[1] - rgb[1], c[2] - rgb[2]);
    if (d < bestD) { bestD = d; best = name; }
  }
  if (bestD <= 24) return best;
  return isNeutral(rgb) ? 'Graphite' : null;
}

// Both themes' variables, as theme.js sets them on <html>.
export function accentVars(value) {
  const vars = {};
  for (const theme of ['light', 'dark']) {
    const s = scheme(value, theme);
    vars[theme] = { '--brand': s.brand, '--accent': s.accent, '--accent-fill': s.fill, '--on-accent': s.on, '--accent-soft': s.soft };
  }
  return vars;
}
