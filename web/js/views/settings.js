// Settings: the theme, the Q2's connection, the Home Screen, the library and Deck's version.

import { $, h, icon } from '../dom.js';
import { lib, rescan, getInfo } from '../library.js';
import { player } from '../player.js';
import { toast } from '../ui/toast.js';
import { number } from '../format.js';
import { accentName } from '../accent-core.js';
import { q2Accent, followingAccent, followAccent } from '../accent.js';
import { page } from './common.js';
import { eq } from './eq.js';
import { homeState, setStartWithWifi, setPrefer, localReachable, tailnetReachable, goTo, place, standalone, onInstallChange } from '../home.js';
import { addToHomeScreen, openAddSheet, addLabel } from './addhome.js';

const OUTPUTS = { jack: 'Headphones', bluetooth: 'Bluetooth', usb: 'USB', airplay: 'AirPlay' };

function group(title, rows, foot) {
  return h('section.group', null, title ? h('h2.group-title', null, title) : null, h('div.group-box', null, rows), foot ? h('p.group-foot', null, foot) : null);
}
const row = (label, value, extra) => h('div.group-row', null, h('span.grow', null, label), value != null ? h('span.group-value', null, value) : null, extra || null);

const WORKS = {
  local: 'Any Wi-Fi the Q2 is on',
  tailnet: 'Anywhere, with Tailscale on',
  lan: 'This Wi-Fi only',
  localhost: 'This computer',
};

const hostOf = (origin) => origin?.replace(/^https?:\/\//, '');

// Wi-Fi or Tailscale: the address Deck opens at, the Q2's code included. Tailscale only once this
// phone reaches Deck there, as an icon added there needs.
async function prefer(home, value, redraw) {
  if (value === home.prefer) return;
  try {
    if (value === 'tailnet') {
      const here = place() === 'tailnet';
      if (!here && !(await tailnetReachable())) {
        toast('This phone can’t reach the Q2 through Tailscale. Turn Tailscale on here, then try again.', 'warn');
        return;
      }
      await setPrefer('tailnet', here ? location.origin : home.tailnet);
      if (!here && !standalone()) {
        goTo('tailnet', '#/settings'); // there, to add it to the Home Screen
        return;
      }
      toast('Deck opens through Tailscale, the Q2’s code too', 'ok');
    } else {
      await setPrefer('wifi');
      toast('Deck opens on Wi-Fi, the Q2’s code too', 'ok');
    }
  } catch (error) {
    toast(error.message, 'warn');
  }
  redraw();
}

// The Home Screen: the button that adds Deck, where this address works, Wi-Fi or Tailscale, and
// Start with Wi-Fi.
function homeGroup(home, reachable, redraw) {
  const where = place();
  const installed = standalone();
  const rows = [installed
    ? row('On Your Home Screen', h('span.status-val', null, h('span.dot.ok'), 'Yes'))
    : h('button.group-row.group-btn.add-btn', { type: 'button', onclick: addToHomeScreen },
      icon('add-square'), h('span.grow', null, addLabel()), icon('forward', 'chev')),
  row('Works On', WORKS[where] || location.host)];
  const foot = [];

  if (home?.tailnet) {
    const pick = home.prefer === 'tailnet' ? 'tailnet' : 'wifi';
    rows.push(h('div.group-row.prefer-row', null, h('span.grow', null, 'Open Through'),
      h('div.seg', { role: 'radiogroup', 'aria-label': 'Open Deck through' },
        [['wifi', 'Wi-Fi'], ['tailnet', 'Tailscale']].map(([v, label]) => h('button', {
          type: 'button', role: 'radio', 'aria-checked': String(pick === v), onclick: () => prefer(home, v, redraw),
        }, label)))));
    if (pick === 'tailnet' && where !== 'tailnet') {
      if (installed) {
        rows.push(h('a.group-row.group-btn', { href: home.tailnetUrl }, icon('device'),
          h('span.grow', null, 'Open at ', h('b', null, hostOf(home.tailnet))), icon('forward', 'chev')));
        foot.push('This icon opens on Wi-Fi. Open Deck through Tailscale and add it again for one that works anywhere.');
      } else {
        foot.push('Add to Home Screen goes to Deck’s Tailscale address first, when this phone has Tailscale on.');
      }
    } else if (pick === 'tailnet') {
      foot.push('The icon and the Q2’s code open Deck wherever your phone has Tailscale on.');
    } else {
      foot.push('Tailscale works anywhere your phone has it on; Wi-Fi works without it, where the phone shares the Q2’s Wi-Fi.');
    }
  } else if (home?.tailscale === 'installed') {
    foot.push('To open Deck from anywhere, turn on Q2 Apps on Tailscale in the Q2’s Tailscale settings.');
  }

  if (where === 'lan' && home?.local && reachable) {
    if (installed) {
      rows.push(h('a.group-row.group-btn', { href: home.url }, icon('device'),
        h('span.grow', null, 'Open at ', h('b', null, home.local)), icon('forward', 'chev')));
      foot.unshift(`This icon is tied to the Q2's address on this Wi-Fi. Open Deck at ${home.local} and add it from there to have one that works on any Wi-Fi.`);
    } else if (home.prefer !== 'tailnet') {
      foot.unshift(`Deck moves to ${home.local} first, which works on any Wi-Fi the Q2 is on.`);
    }
  } else if (where === 'lan') {
    foot.unshift('This address changes with the network, so an icon added here works on this Wi-Fi only.');
  }
  if (home?.followsWifi) {
    const sw = h('input.switch', { type: 'checkbox', role: 'switch', id: 'wifiStart', 'aria-describedby': 'wifiStartNote' });
    sw.checked = !!home.startWithWifi;
    sw.addEventListener('change', async () => {
      sw.disabled = true;
      try {
        await setStartWithWifi(sw.checked);
        toast(sw.checked ? 'Deck starts when the Q2 joins Wi-Fi' : 'Deck starts from the Q2’s Apps', 'ok');
      } catch (error) {
        sw.checked = !sw.checked;
        toast(error.message, 'warn');
      }
      redraw();
    });
    rows.push(h('label.group-row.switch-row', { for: 'wifiStart' },
      h('span.grow', null, h('span.group-label', null, 'Start with Wi-Fi'),
        h('span.group-note', { id: 'wifiStartNote' }, 'The icon finds Deck without opening it on the Q2. Deck stays on while Wi-Fi is.')), sw));
  } else if (home) {
    rows.push(row('Start with Wi-Fi', 'Update Q2 Pod'));
  }
  return group('Home Screen', rows, foot.join(' ') || null);
}

let askedToAdd = false; // #/settings?add=1 opens the steps once a page load

export function settingsView(route) {
  const p = page({ title: 'Settings', back: null });
  const body = h('div.page-body.settings');
  p.el.append(body);
  let home = null;
  let reachable = false;

  let shownAccent;
  const draw = () => {
    shownAccent = q2Accent();
    const theme = window.DeckTheme?.picked ?? 'system';
    const seg = h('div.seg.theme-seg', { role: 'radiogroup', 'aria-label': 'Appearance' },
      [['system', 'Automatic'], ['light', 'Light'], ['dark', 'Dark']].map(([v, label]) => h('button', {
        type: 'button', role: 'radio', 'aria-checked': String(theme === v),
        onclick: () => { window.DeckTheme?.pick(v === 'system' ? null : v); draw(); },
      }, label)));

    const s = player.state;
    const info = player.info;
    const conn = player.connection;
    const status = conn === 'live' ? (s?.connected === false ? 'Waiting for the player' : 'Connected') : conn === 'connecting' ? 'Connecting…' : 'Reconnecting…';
    const dot = h('span.dot', { class: conn === 'live' && s?.connected !== false ? 'ok' : 'wait' });

    const li = info?.library;
    const scanning = li?.state === 'scanning';
    const rescanBtn = h('button.btn.small', { type: 'button', disabled: scanning }, icon('refresh'), scanning ? 'Scanning…' : 'Rescan');
    rescanBtn.addEventListener('click', async () => {
      rescanBtn.disabled = true;
      try {
        await rescan();
        toast('Looking at the card again', 'ok');
        player.info = await getInfo();
      } catch (error) {
        toast(error.message, 'warn');
      }
      draw();
    });

    const sent = q2Accent();
    const name = accentName(sent);
    const sw = h('input.switch', { type: 'checkbox', role: 'switch', id: 'followAccent', 'aria-describedby': 'followAccentNote' });
    sw.checked = followingAccent();
    sw.addEventListener('change', () => followAccent(sw.checked));
    const swatch = sent ? h('span.swatch', { 'aria-hidden': 'true' }) : null;
    if (swatch) swatch.style.background = sent;
    const note = h('span.group-note', { id: 'followAccentNote' }, 'Uses the accent picked on the Q2. ',
      sent ? h('span.accent-now', null, swatch, name || sent.toUpperCase()) : h('span.accent-now', null, 'Not shared by this Q2 Pod'));
    const follow = h('label.group-row.switch-row', { for: 'followAccent' },
      h('span.grow', null, h('span.group-label', null, 'Follow Q2 Accent'), note), sw);

    body.replaceChildren(
      group('Appearance', [h('div.group-row', null, seg), follow],
        'Off, or without a colour from the Q2, Deck is black and white.'),
      group('Q2', [
        row('Status', h('span.status-val', null, dot, status)),
        row('Address', location.host),
        row('Player Control', player.canPlay ? 'Available' : 'Update Q2 Pod'),
        s?.output ? row('Output', OUTPUTS[s.output] || s.output) : null,
        eq.installed ? h('a.group-row.group-btn', { href: '#/eq' }, icon('eq'), h('span.grow', null, 'EQ'), icon('forward', 'chev')) : null,
      ], player.canPlay ? null : 'This Q2 Pod has no player interface yet, so Deck can browse the card but not play. Update Q2 Pod to play from here.'),
      homeGroup(home, reachable, () => homeState().then((state) => { home = state; draw(); })),
      group('Library', [
        row('Songs', number(lib.tracks.length)),
        row('Albums', number(lib.albums.length)),
        row('Artists', number(lib.artists.length)),
        scanning ? row('Reading the card', `${number(li.scanned || 0)} of ${number(li.total || 0)}`) : null,
        h('div.group-row', null, h('span.grow.muted', null, 'Changed the card’s music?'), rescanBtn),
      ]),
      h('section.group.mouse-only', null, h('div.group-box', null,
        h('button.group-row.group-btn', { type: 'button', onclick: () => $('keysDlg').showModal() }, icon('keys'), h('span.grow', null, 'Keyboard Shortcuts'), h('kbd', null, '?')))),
      h('p.about', null, h('img', { src: 'icon.svg', alt: '', width: 40, height: 40 }),
        h('span', null, h('b', null, 'Deck'), ` ${info?.version ? `version ${info.version}` : ''}`), h('span.muted', null, 'A card app for Q2 Pod on the Shanling Q2.')),
    );
  };
  draw();
  if (route?.query?.add === '1' && !askedToAdd && !standalone()) {
    askedToAdd = true;
    requestAnimationFrame(() => openAddSheet());
  }
  const offInstall = onInstallChange(draw);
  homeState({ fresh: true }).then(async (state) => {
    home = state;
    draw();
    if (place() === 'lan' && state.local && (reachable = await localReachable())) draw();
  }).catch(() => { /* the group shows what it can */ });
  const off = player.subscribe(() => {
    // Only what can change while it's open: the status line.
    const val = body.querySelector('.status-val');
    if (!val) return;
    const conn = player.connection;
    const s = player.state;
    const text = conn === 'live' ? (s?.connected === false ? 'Waiting for the player' : 'Connected') : conn === 'connecting' ? 'Connecting…' : 'Reconnecting…';
    if (val.lastChild.textContent !== text || shownAccent !== q2Accent()) draw();
  });
  const offLib = lib.onChange(draw);
  return { el: p.el, destroy: () => { off(); offLib(); offInstall(); }, onInfo: draw };
}
