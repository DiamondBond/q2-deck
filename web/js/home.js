// Deck on a Home Screen: a page opened at the Q2's IP (the QR code's) moves to its .local name,
// which keeps working on the next network, so what's added to a Home Screen from there does too; the
// offline page for an icon on a secure address (a tailnet's HTTPS); and Start with Wi-Fi.

import { getJSON, postJSON } from './api.js';
import { placeOf, shouldMove, moveTo } from './home-core.js';

const TRIED = 'deck-moved';

// The browser's own Install, where it offers one (Chrome and Edge, on a secure address such as a
// tailnet's HTTPS): kept from the start, as it comes once, and asked only from a press.
let installEvent = null;
const installWatch = new Set();
addEventListener('beforeinstallprompt', (event) => {
  event.preventDefault();
  installEvent = event;
  for (const f of installWatch) f();
});
addEventListener('appinstalled', () => {
  installEvent = null;
  for (const f of installWatch) f();
});
export const canInstall = () => !!installEvent;
export function onInstallChange(f) {
  installWatch.add(f);
  return () => installWatch.delete(f);
}
export async function install() {
  const event = installEvent;
  if (!event) return false;
  installEvent = null;
  await event.prompt();
  const choice = await event.userChoice.catch(() => null);
  return choice?.outcome === 'accepted';
}
const LOOK_MS = 2500;

export const standalone = () => matchMedia('(display-mode: standalone)').matches || navigator.standalone === true;

// The page's place: 'lan', 'local', 'tailnet', 'localhost' or 'other' (home-core.js).
export const place = () => placeOf(location.hostname);

let state = null;

// /api/home: { local, url, boot, startWithWifi, followsWifi }, kept for Settings.
export async function homeState({ fresh = false } = {}) {
  if (!state || fresh) state = await getJSON('/api/home');
  return state;
}

export async function setStartWithWifi(on) {
  const answer = await postJSON('/api/home', { startWithWifi: on });
  if (state) state = { ...state, startWithWifi: answer.startWithWifi, followsWifi: answer.followsWifi };
  return answer;
}

let reach = null;

// Whether this phone reaches Deck at its .local name, looked at once a page.
export function localReachable() {
  reach ??= homeState().then((home) => !!home?.local && answers(home.local, home.boot)).catch(() => false);
  return reach;
}

// Whether the .local name answers here, as this Deck: another device could have the name.
async function answers(local, boot) {
  try {
    const r = await fetch(`http://${local}/api/hello`, {
      mode: 'cors', credentials: 'omit', cache: 'no-store', signal: AbortSignal.timeout(LOOK_MS),
    });
    if (!r.ok) return false;
    const body = await r.json();
    return body?.app === 'deck' && body?.boot === boot;
  } catch {
    return false; // a phone that can't look .local up, or a network that doesn't carry it
  }
}

// From the Q2's IP, to its .local name when the phone reaches it there. Once a tab: Back stays.
export async function moveHome() {
  let tried = false;
  try { tried = sessionStorage.getItem(TRIED) === '1'; } catch { /* storage off: try */ }
  if (!shouldMove({ host: location.hostname, standalone: standalone(), local: true, tried })) return false;
  if (!(await localReachable())) return false;
  const home = await homeState();
  try { sessionStorage.setItem(TRIED, '1'); } catch { /* moving anyway */ }
  location.replace(moveTo(home.url, location.hash));
  return true;
}

// The offline page: where the address is secure (a tailnet's HTTPS; localhost for working on it), a
// service worker keeps the page so an icon opens it with the Q2 out of reach, and the page says so
// and reconnects. Plain http (the Wi-Fi addresses) has none: browsers allow workers only on secure ones.
export function keepOffline() {
  if (!window.isSecureContext || !('serviceWorker' in navigator)) return;
  if (location.protocol !== 'https:' && location.hostname !== 'localhost') return;
  navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => { /* the page works without */ });
}
