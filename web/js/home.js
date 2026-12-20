// Deck on a Home Screen: a page opened at the Q2's IP (the QR code's) moves to its .local name,
// which keeps working on the next network, or, when Deck prefers Tailscale, to its tailnet address,
// which works anywhere the phone has Tailscale on; so what's added to a Home Screen from there does
// too. The offline page for an icon on a secure address (a tailnet's HTTPS); Start with Wi-Fi.

import { getJSON, postJSON } from './api.js';
import { placeOf, moveTarget, moveTo, signInAt } from './home-core.js';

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
const SNAPSHOT = 'deck-home';

// What the page needs of /api/home with the Q2 out of reach (an icon on a secure address opens the
// kept page then): kept on the phone as Deck answers it. No key: none of its sign-in addresses.
function keep(home) {
  state = home;
  const { prefer, tailnetTry, id, boot, hotspotButton } = home || {};
  try { localStorage.setItem(SNAPSHOT, JSON.stringify({ prefer, tailnetTry, id, boot, hotspotButton })); } catch { /* the page works without */ }
  for (const f of homeWatch) f(home);
  return home;
}
const homeWatch = new Set();
export const onHome = (f) => homeWatch.add(f);

// /api/home: { local, url, boot, startWithWifi, followsWifi, … }, kept for Settings.
export async function homeState({ fresh = false } = {}) {
  if (!state || fresh) keep(await getJSON('/api/home'));
  return state;
}

// /api/home as Deck last answered it, here or on an earlier visit; null for never.
export function homeSnapshot() {
  if (state) return state;
  try { return JSON.parse(localStorage.getItem(SNAPSHOT)) || null; } catch { return null; }
}

// A change to /api/home: the state it answers is kept.
async function setHome(body) {
  return keep(await postJSON('/api/home', body));
}

// The phone's hotspot shortcut made (or not): kept on the Q2, for a page at any of its addresses.
export const setHotspotButton = (on) => setHome({ hotspotButton: on });

export const setStartWithWifi = (on) => setHome({ startWithWifi: on });

export const setKeepWifi = (on) => setHome({ keepWifi: on });

// 'wifi' or 'tailnet'; share, asked for first: the Tailscale app's sharing turned on too.
export const setPrefer = (prefer, share) => setHome(share ? { prefer, share } : { prefer });

let reach = null;
let tailReach = null;

// Whether this phone reaches Deck at its .local name, looked at once a page.
export function localReachable() {
  reach ??= homeState().then((home) => !!home?.local && answers(`http://${home.local}`, home)).catch(() => false);
  return reach;
}

// The first of origins, in their order, that answers as this Deck; all asked at once. null for none.
async function firstAnswering(origins, home) {
  const ok = await Promise.all(origins.map((o) => (o === location.origin ? true : answers(o, home))));
  return origins.find((_, i) => ok[i]) ?? null;
}

// Whether this phone reaches Deck at its tailnet address (Tailscale on here, and on the Q2 sharing
// its apps' pages), looked at once a page unless asked again: every address Deck offers, at once, the
// likeliest kept. Deck keeps the one reached; the page moves there with goTo('tailnet').
export function tailnetReachable({ again = false } = {}) {
  if (again) tailReach = null;
  tailReach ??= homeState({ fresh: again }).then(async (home) => {
    const origin = await firstAnswering(home?.tailnetTry || [], home);
    if (!origin) return false;
    reached = origin;
    // Already at one of them: learnTailnet keeps it, and only the HTTPS one is better.
    if (place() === 'tailnet' && !origin.startsWith('https:')) return true;
    if (origin !== home.tailnet || !home.tailnetConfirmed) await setHome({ tailnet: origin }).catch(() => {});
    return true;
  }).catch(() => false);
  return tailReach;
}

let reached = null; // the tailnet address this page reached Deck at

// With the Q2 out of reach here: the tailnet's addresses Deck gave when it last answered, looked at
// again (Tailscale on now?); the one that answers, else null. Nothing is asked of the Q2 here.
export async function tailnetFromHere() {
  if (!state?.tailnetTry?.length || place() === 'tailnet') return null;
  const origin = await firstAnswering(state.tailnetTry, state);
  if (origin) reached = origin;
  return origin;
}

// At a plain-HTTP tailnet address: the tailnet's HTTPS one, where this phone reaches Deck there (an
// icon added at it opens with the Q2 out of reach, and says so), else null.
export async function secureTailnet() {
  if (place() !== 'tailnet' || location.protocol === 'https:') return null;
  if (!(await tailnetReachable())) return null;
  return reached?.startsWith('https:') && reached !== location.origin ? reached : null;
}

// At a tailnet address: Deck keeps it as reached, for the Q2's code and the other devices.
export async function learnTailnet() {
  if (place() !== 'tailnet') return;
  try {
    const home = await homeState();
    if (home.tailnet !== location.origin || !home.tailnetConfirmed) await setHome({ tailnet: location.origin });
  } catch { /* not an address Deck takes as its tailnet's */ }
}

// Whether origin answers here, as this Deck (its id; its run's mark from a Deck before ids): another
// device could have the name.
async function answers(origin, { id, boot }) {
  try {
    const r = await fetch(`${origin}/api/hello`, {
      mode: 'cors', credentials: 'omit', cache: 'no-store', signal: AbortSignal.timeout(LOOK_MS),
    });
    if (!r.ok) return false;
    const body = await r.json();
    return body?.app === 'deck' && (id ? body.id === id : body.boot === boot);
  } catch {
    return false; // a phone that can't look .local up, or a network that doesn't carry it
  }
}

// To the tailnet's address when Deck prefers it and the phone reaches it there, else from the Q2's IP
// to its .local name when the phone reaches that. Once a tab: Back stays.
export async function moveHome() {
  let tried = false;
  try { tried = sessionStorage.getItem(TRIED) === '1'; } catch { /* storage off: try */ }
  if (tried || standalone()) return false;
  let home;
  try { home = await homeState(); } catch { return false; }
  const where = place();
  if (where === 'tailnet' && home.prefer === 'tailnet' && await secureTailnet()) {
    goTo('tailnet', location.hash); // from the plain address to the secure one
    return true;
  }
  const tailnetOk = home.prefer === 'tailnet' && where !== 'tailnet' && await tailnetReachable();
  const localOk = !tailnetOk && where === 'lan' && await localReachable();
  const target = moveTarget({ place: where, standalone: false, tried, prefer: home.prefer, tailnetOk, localOk });
  if (!target) return false;
  goTo(target, location.hash);
  return true;
}

// Off to target's sign-in address ('tailnet', the one this page reached if it did, or 'local'), at
// hash; once a tab.
export function goTo(target, hash) {
  try { sessionStorage.setItem(TRIED, '1'); } catch { /* moving anyway */ }
  location.replace(moveTo(tailnetOrLocal(target), hash));
}

// The sign-in address for target.
export function tailnetOrLocal(target) {
  if (target !== 'tailnet') return state.url;
  return (reached && signInAt(reached, state.tailnetUrl || state.url)) || state.tailnetUrl;
}

// The offline page: where the address is secure (a tailnet's HTTPS; localhost for working on it), a
// service worker keeps the page so an icon opens it with the Q2 out of reach, and the page says so
// and reconnects. Plain http (the Wi-Fi addresses) has none: browsers allow workers only on secure ones.
export function keepOffline() {
  if (!window.isSecureContext || !('serviceWorker' in navigator)) return;
  if (location.protocol !== 'https:' && location.hostname !== 'localhost') return;
  if (navigator.bluetooth?.requestDevice) {
    navigator.serviceWorker.register('/bluetooth/sw.js').catch(() => {});
  }
  navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => { /* the page works without */ });
}
