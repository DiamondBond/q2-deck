// The Q2's accent on the page: its variables worked out when the state brings a new one, kept by
// theme.js (and in localStorage, for the next visit's first paint).

import { accentVars, parseAccent, isNeutral } from './accent-core.js';

let applied;
let sent = null; // the Q2's accent as last sent, even a grey: Settings names it

// value: the state's accent, "#rrggbb" or null.
export function setAccent(value) {
  sent = value ?? null;
  const rgb = parseAccent(value);
  const key = rgb && !isNeutral(rgb) ? value.trim().toLowerCase() : null;
  if (key === applied) return;
  applied = key;
  window.DeckTheme?.setAccent(key ? accentVars(key) : null);
}

export const followingAccent = () => window.DeckTheme?.following ?? true;
export const followAccent = (on) => window.DeckTheme?.follow(on);

export const q2Accent = () => sent;
// The accent in use: the Q2's when it's followed and a colour, else null (black and white).
export const activeAccent = () => (followingAccent() ? applied ?? null : null);
