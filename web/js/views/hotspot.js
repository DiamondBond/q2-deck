// Away from Wi-Fi: the phone's hotspot, which the Q2 joins once it's on. A web page can't turn a
// hotspot on, but on an iPhone a shortcut can (Shortcuts' Set Personal Hotspot) and a page can run a
// shortcut by its name: so one made once, Deck Hotspot, is a button here, on the card that comes up
// by itself when the Q2 can't be reached here or through Tailscale, and in Settings. The card's own
// button makes it the first time; the Q2 keeps that it's made, for every address's page. Other phones
// get the words.

import { h, icon } from '../dom.js';
import { toast } from '../ui/toast.js';
import { player, hurry } from '../player.js';
import { homeState, homeSnapshot, onHome, setHotspotButton, tailnetFromHere, goTo, tailnetOrLocal, standalone, place } from '../home.js';
import { device } from './addhome.js';
import { isPhone, runs, HOTSPOT_SHORTCUT, runShortcut, NEW_SHORTCUT, hotspotSteps, q2HotspotSteps } from '../home-core.js';

const READY = 'deck-hotspot';
const LOOK_MS = 120000; // how long to look for the Q2 often once the hotspot is on
const CARD_AFTER_MS = 3000; // offline this long (the banner's 2.5 s and a little): the card

export const hotspotButton = () => /^(iphone|ios-other)$/.test(device());
function readyHere() {
  try { return localStorage.getItem(READY) === '1'; } catch { return false; }
}
// Made on this phone: said at this address, or by the Q2 (made at another of its addresses).
export function hotspotReady() {
  return readyHere() || !!homeSnapshot()?.hotspotButton;
}
function setReady(on) {
  try {
    if (on) localStorage.setItem(READY, '1');
    else localStorage.removeItem(READY);
  } catch { /* the Q2 has it */ }
  setHotspotButton(on).catch(() => { /* the Q2 out of reach: told when it's back (syncReady) */ });
}
// Deck answered: what it keeps and what this address knows, made one.
function syncReady(home) {
  if (!hotspotButton() || !home) return;
  if (home.hotspotButton && !readyHere()) {
    try { localStorage.setItem(READY, '1'); } catch { /* asked of the Q2 each time */ }
  } else if (readyHere() && !home.hotspotButton) {
    setHotspotButton(true).catch(() => {});
  }
}

let waitingSince = 0;
let viaTailnet = null; // with the Q2 out of reach here: its tailnet address, which answers
let tailnetLook = 0;
let looked = false; // the tailnet's addresses looked at once in this spell
let everLive = false; // the page has reached the Q2 since it opened
let home = null; // /api/home as last had (or kept on the phone): Use Tailscale, the tailnet's addresses

// The tunnel: with the Tailscale app on the Q2 sharing Deck, its tailnet addresses, looked at every
// 4 s while the Q2 can't be reached here. One that answers, the page goes there (a tab, with Use
// Tailscale on), or the card offers it (an icon, which would open it outside itself). None: no tunnel,
// and the card's button is the hotspot.
const tunnelKnown = () => place() === 'tailnet' || !!home?.tailnetTry?.length;
async function lookThroughTailnet() {
  const origin = await tailnetFromHere();
  const first = !looked;
  looked = true;
  if (player.connection !== 'offline') return;
  if (!origin) {
    if (first) drawCard();
    return;
  }
  if (!standalone() && home?.prefer === 'tailnet') {
    goTo('tailnet', location.hash);
    return;
  }
  viaTailnet = origin;
  drawCard();
}

// The button is a link to the shortcut; pressed, the page, when it's back in front, looks for the Q2
// every 1.5 s for 2 minutes.
function hotspotPressed() {
  waitingSince = Date.now();
  hurry(LOOK_MS);
  setTimeout(drawCard); // after the link has gone
}

const textOf = (text) => runs(text).map(([t, bold]) => (bold ? h('b', null, t) : t));
const stepList = (steps) => h('ol.add-steps', null, steps.map((s) => h('li', null,
  h('span.add-icon', null, icon(s.icon)), h('span.add-text', null, textOf(s.text)))));

/* ---------- The card: the Q2 can't be found ---------- */

let card = null;
let shownFor = 0; // the offline spell the card is for; dismissed: not shown again in it
let dismissed = false;
let cardTimer = 0;

function drawCard() {
  if (!card) return;
  const ios = hotspotButton();
  const ready = ios && hotspotReady();
  const waited = waitingSince ? Date.now() - waitingSince : 0;
  const lookingNow = !looked && place() !== 'tailnet' && tunnelKnown();
  let text;
  if (viaTailnet) text = 'Found it through Tailscale.';
  else if (waitingSince && waited < 60000) text = 'Waiting for the Q2 to join your hotspot…';
  else if (waitingSince) text = 'Still looking. Is the Q2’s Wi-Fi on, and has it joined this hotspot before?';
  else if (lookingNow) text = 'Looking for it through Tailscale…';
  else if (tunnelKnown()) text = 'No Tailscale tunnel to it right now. If the Q2’s with you, turn on your hotspot.';
  else text = 'If the Q2’s with you, turn on your hotspot: it joins in a few seconds.';
  if (!viaTailnet && !waitingSince && ios && !ready) text += ' Set the button up once, and it’s one tap from then on.';
  const buttons = [];
  if (viaTailnet) buttons.push(h('a.btn.primary.small', { href: tailnetOrLocal('tailnet') }, 'Open Through Tailscale'));
  else if (ready) buttons.push(h('a.btn.primary.small', { href: runShortcut(HOTSPOT_SHORTCUT), onclick: hotspotPressed }, icon('hotspot'), waitingSince ? 'Again' : 'Turn On Hotspot'));
  else if (ios) buttons.push(h('button.btn.primary.small', { type: 'button', onclick: () => openHotspotGuide() }, icon('hotspot'), 'Set Up Hotspot'));
  else buttons.push(h('button.btn.small', { type: 'button', onclick: () => { waitingSince = Date.now(); hurry(LOOK_MS); drawCard(); } }, 'Hotspot’s On'));
  if (navigator.bluetooth?.requestDevice && window.isSecureContext) {
    buttons.push(h('a.btn.small', { href: '/bluetooth/' }, icon('bluetooth'), 'Bluetooth'));
  }
  card.replaceChildren(
    h('div.lost-text', null, h('b', null, 'Can’t find your Q2'), h('span', null, text)),
    h('div.lost-buttons', null, buttons,
      h('button.icon-btn.small', { type: 'button', 'aria-label': 'Close', onclick: () => { dismissed = true; show(false); } }, icon('close'))),
  );
}

// The card says what the banner does, and more: the banner steps aside while it's up.
function show(on) {
  card.hidden = !on;
  document.body.classList.toggle('lost-open', on);
}

function onConnection() {
  const off = player.connection === 'offline';
  clearTimeout(cardTimer);
  if (!off) {
    if (card) show(false);
    clearInterval(tailnetLook);
    tailnetLook = 0;
    looked = false;
    if (player.connection === 'live') {
      everLive = true;
      shownFor = 0;
      dismissed = false;
      waitingSince = 0;
      viaTailnet = null;
      homeState({ fresh: true }).catch(() => {}); // onHome: home, and the hotspot button made one
    }
    return;
  }
  if (!shownFor) shownFor = Date.now();
  if (!tailnetLook && tunnelKnown() && place() !== 'tailnet') {
    lookThroughTailnet();
    tailnetLook = setInterval(lookThroughTailnet, 4000);
  }
  if (dismissed) return;
  // Opened with the Q2 out of reach (an icon, the kept page): at once. Lost while open: after a
  // moment, so a blip doesn't bring it up.
  cardTimer = setTimeout(() => {
    if (player.connection !== 'offline' || dismissed) return;
    card ??= document.body.appendChild(h('div.lost', { role: 'status', 'aria-live': 'polite' }));
    show(true);
    drawCard();
  }, everLive ? CARD_AFTER_MS : 0);
}

// On a phone: the card, while the Q2 can't be reached.
export function initLost() {
  if (!isPhone(device())) return;
  home = homeSnapshot();
  onHome((s) => {
    home = s;
    syncReady(s);
  });
  player.subscribe(onConnection);
  setInterval(() => { if (card && !card.hidden && waitingSince) drawCard(); }, 5000);
}

/* ---------- The guide: making the shortcut once ---------- */

export async function openHotspotGuide() {
  document.querySelector('.hotspot-dlg')?.close();
  const home = await homeState().catch(() => null);
  let testing = false;
  const body = h('div');
  const buttons = h('form.dlg-buttons', { method: 'dialog' });
  const dlg = h('dialog.dlg.add-dlg.hotspot-dlg', { 'aria-labelledby': 'hotspotTitle' },
    h('h2', { id: 'hotspotTitle' }, 'Hotspot Button'), body, buttons);

  const steps = () => {
    body.replaceChildren(
      h('p.add-lead', null, 'When Deck can’t find the Q2, one tap turns on your iPhone’s hotspot, and the Q2 joins it. Set it up once:'),
      stepList(hotspotSteps()),
      h('h3.keys-sub', null, 'On the Q2'),
      stepList(q2HotspotSteps(home ? home.smartWifi : null)),
    );
    buttons.replaceChildren(
      h('a.btn', { href: NEW_SHORTCUT }, 'Open Shortcuts'),
      h('a.btn.primary', { href: runShortcut(HOTSPOT_SHORTCUT), onclick: () => { testing = true; } }, 'Test'),
    );
  };
  const asked = () => {
    body.replaceChildren(h('p.add-lead', null, 'Did your hotspot turn on?'),
      h('p.add-note', null, `If Shortcuts said it couldn’t find “${HOTSPOT_SHORTCUT}”, check the shortcut’s name.`));
    buttons.replaceChildren(
      h('button.btn', { type: 'button', onclick: () => { testing = false; steps(); } }, 'No'),
      h('button.btn.primary', { type: 'button', onclick: () => {
        setReady(true);
        dlg.close();
        toast('Hotspot button ready', 'ok');
        drawCard();
      } }, 'Yes'),
    );
  };
  const back = () => { if (document.visibilityState === 'visible' && testing) asked(); };
  document.addEventListener('visibilitychange', back);
  dlg.addEventListener('close', () => { document.removeEventListener('visibilitychange', back); dlg.remove(); });
  steps();
  document.body.append(dlg);
  dlg.showModal();
  return dlg;
}
