// Away from Wi-Fi: the phone's hotspot, which the Q2 joins once it's on. A web page can't turn a
// hotspot on, but on an iPhone a shortcut can (Shortcuts' Set Personal Hotspot) and a page can run a
// shortcut by its name: so one made once, Deck Hotspot, is a button here, on the card that says the
// Q2 can't be found and in Settings, whose guide makes it. Other phones get the words.

import { h, icon } from '../dom.js';
import { toast } from '../ui/toast.js';
import { player, hurry } from '../player.js';
import { homeState, tailnetFromHere, goTo, tailnetOrLocal, standalone } from '../home.js';
import { device } from './addhome.js';
import { isPhone, runs, HOTSPOT_SHORTCUT, runShortcut, NEW_SHORTCUT, hotspotSteps, q2HotspotSteps } from '../home-core.js';

const READY = 'deck-hotspot';
const LOOK_MS = 120000; // how long to look for the Q2 often once the hotspot is on
const CARD_AFTER_MS = 3000; // offline this long (the banner's 2.5 s and a little): the card

export const hotspotButton = () => /^(iphone|ios-other)$/.test(device());
export function hotspotReady() {
  try { return localStorage.getItem(READY) === '1'; } catch { return false; }
}
function setReady(on) {
  try {
    if (on) localStorage.setItem(READY, '1');
    else localStorage.removeItem(READY);
  } catch { /* the guide asks again next time */ }
}

let waitingSince = 0;
let viaTailnet = null; // with the Q2 out of reach here: its tailnet address, which answers
let tailnetLook = 0;
let home = null; // /api/home as last had, for whether Deck prefers Tailscale

// Away, with Use Tailscale on: the tailnet's addresses looked at every 4 s while the Q2 can't be
// reached here; one that answers, the page goes there (a tab), or the card offers it (an icon, which
// would open it outside itself).
async function lookThroughTailnet() {
  const origin = await tailnetFromHere();
  if (!origin || player.connection !== 'offline') return;
  if (!standalone()) {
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
  const tailscale = home?.prefer === 'tailnet';
  const waited = waitingSince ? Date.now() - waitingSince : 0;
  let text;
  if (viaTailnet) text = 'Found it through Tailscale.';
  else if (waitingSince && waited < 60000) text = 'Waiting for the Q2 to join your hotspot…';
  else if (waitingSince) text = 'Still looking. Is the Q2’s Wi-Fi on, and has it joined this hotspot before?';
  else if (tailscale) text = 'Away from home? Turn on Tailscale on this phone, and Deck finds the Q2 through it. With the Q2 here and no Wi-Fi, turn on your hotspot.';
  else if (ready) text = 'Away from your Wi-Fi? Turn on your hotspot and the Q2 joins it in a few seconds.';
  else if (ios) text = 'Away from your Wi-Fi? Set up the hotspot button once, and it’s one tap from here on.';
  else text = 'Away from your Wi-Fi? Turn on your phone’s hotspot: the Q2 joins it in a few seconds.';
  const buttons = [];
  if (viaTailnet) buttons.push(h('a.btn.primary.small', { href: tailnetOrLocal('tailnet') }, 'Open Through Tailscale'));
  else if (ready) buttons.push(h(tailscale ? 'a.btn.small' : 'a.btn.primary.small', { href: runShortcut(HOTSPOT_SHORTCUT), onclick: hotspotPressed }, icon('hotspot'), waitingSince ? 'Again' : 'Turn On Hotspot'));
  else if (ios) buttons.push(h(tailscale ? 'button.btn.small' : 'button.btn.primary.small', { type: 'button', onclick: () => openHotspotGuide() }, 'Set Up Hotspot'));
  else buttons.push(h('button.btn.small', { type: 'button', onclick: () => { waitingSince = Date.now(); hurry(LOOK_MS); drawCard(); } }, 'Hotspot’s On'));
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
    if (player.connection === 'live') {
      shownFor = 0;
      dismissed = false;
      waitingSince = 0;
      viaTailnet = null;
      homeState().then((s) => { home = s; }).catch(() => {});
    }
    return;
  }
  if (!shownFor) shownFor = Date.now();
  if (!tailnetLook && home?.prefer === 'tailnet') {
    lookThroughTailnet();
    tailnetLook = setInterval(lookThroughTailnet, 4000);
  }
  if (dismissed) return;
  cardTimer = setTimeout(() => {
    if (player.connection !== 'offline' || dismissed) return;
    card ??= document.body.appendChild(h('div.lost', { role: 'status', 'aria-live': 'polite' }));
    show(true);
    drawCard();
  }, CARD_AFTER_MS);
}

// On a phone: the card, while the Q2 can't be reached.
export function initLost() {
  if (!isPhone(device())) return;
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

export { setReady as setHotspotReady };
