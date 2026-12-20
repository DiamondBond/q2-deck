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
import { homeState, setStartWithWifi, setKeepWifi, setPrefer, localReachable, tailnetReachable, goTo, place, standalone, onInstallChange } from '../home.js';
import { addToHomeScreen, openAddSheet, addLabel, device } from './addhome.js';
import { hotspotButton, hotspotReady, openHotspotGuide } from './hotspot.js';
import { isPhone } from '../home-core.js';
import { lockScreen, lockScreenSupported } from '../lockscreen.js';

const OUTPUTS = { jack: 'Headphones', bluetooth: 'Bluetooth', usb: 'USB', airplay: 'AirPlay' };

function group(title, rows, foot) {
  return h('section.group', null, title ? h('h2.group-title', null, title) : null, h('div.group-box', null, rows), foot ? h('p.group-foot', null, foot) : null);
}
// Lock Screen Controls: the switch, and what they're doing now.
const LOCK_NOTE = {
  off: 'Shows the Q2’s song on this phone’s lock screen and in Control Center, with play, pause and skip.',
  armed: 'Tap anywhere in Deck to start them.',
  on: 'On: lock this phone to see them.',
  stopped: 'Stopped: the Q2 was idle or out of reach, or other audio played. Tap anywhere in Deck to start them again.',
};
// On a phone only: a computer has no lock screen, and its media keys work without the silence.
// settingsView's one watcher keeps the note and the switch up to date.
function lockScreenGroup() {
  if (!lockScreenSupported() || !isPhone(device())) return null;
  const sw = h('input.switch', { type: 'checkbox', role: 'switch', id: 'lockScreen', 'aria-describedby': 'lockScreenNote' });
  sw.checked = lockScreen.wanted;
  sw.addEventListener('change', () => lockScreen.set(sw.checked));
  const note = h('span.group-note', { id: 'lockScreenNote' }, LOCK_NOTE[lockScreen.status] || LOCK_NOTE.off);
  return group('Lock Screen', [
    h('label.group-row.switch-row', { for: 'lockScreen' }, h('span.grow', null, h('span.group-label', null, 'Lock Screen Controls'), note), sw),
  ], 'Experimental. A web page gets lock screen controls only while it plays sound, so Deck plays silence on this phone while they’re on: other audio here stops, it uses some battery, and they go after 15 minutes with the Q2 paused or a minute out of reach.');
}

const row = (label, value, extra) => h('div.group-row', null, h('span.grow', null, label), value != null ? h('span.group-value', null, value) : null, extra || null);

const WORKS = {
  local: 'Any Wi-Fi the Q2 is on',
  tailnet: 'Anywhere, with Tailscale on',
  lan: 'This Wi-Fi only',
  localhost: 'This computer',
};

const hostOf = (origin) => origin?.replace(/^https?:\/\//, '');

// What Use Tailscale needs, or does, said plainly: on is one switch; Deck turns the Tailscale app's
// sharing on itself, having asked, and the note says what is left (a restart of Tailscale, Tailscale on this phone).
function tailscaleNote(home, reached) {
  const where = place();
  if (home.prefer !== 'tailnet') return 'Open Deck from anywhere your phone has Tailscale on.';
  if (where === 'tailnet' || reached) return 'On: Deck opens wherever this phone has Tailscale on. The Q2’s code goes there too.';
  if (home.tailscale === 'installed') return 'Q2 Apps on Tailscale is off on the Q2, so Deck isn’t shared. Turn this off, then on, to share it.';
  if (home.tailscale === 'restart') return 'Almost: Tailscale on the Q2 takes it when it next starts. Turn the Q2’s Wi-Fi off for 10 seconds, then on.';
  if (!home.tailscaleConnected) return 'Tailscale on the Q2 isn’t connected: open System settings → Network → Tailscale on the Q2 and sign in.';
  if (!home.tailnetTry?.length) return 'Waiting for Tailscale on the Q2 to share Deck.';
  return 'This phone can’t reach the Q2 through Tailscale: turn Tailscale on here, signed in to the same account as the Q2.';
}

// Asks before the Tailscale app's sharing is turned on: it isn't only Deck's.
function askShare() {
  return new Promise((resolve) => {
    const dlg = h('dialog.dlg.add-dlg.share-dlg', { 'aria-labelledby': 'shareTitle' },
      h('h2', { id: 'shareTitle' }, 'Turn On Q2 Apps on Tailscale?'),
      h('p.add-lead', null, 'Deck needs it to open through Tailscale. It shares every card app’s page with your Tailscale devices, such as File Browser’s, not only Deck’s.'),
      h('p.add-lead', null, 'It also turns on Use HTTPS, which puts the Q2’s Tailscale name in a public list of certificates.'),
      h('p.add-note', null, 'Turning Use Tailscale off leaves these on: turn them off in Tailscale on the Q2.'),
      h('form.dlg-buttons', { method: 'dialog' },
        h('button.btn', { value: '' }, 'Cancel'),
        h('button.btn.primary', { value: 'on' }, 'Turn On')));
    dlg.addEventListener('close', () => { dlg.remove(); resolve(dlg.returnValue === 'on'); });
    document.body.append(dlg);
    dlg.showModal();
  });
}

async function useTailscale(on, home, redraw) {
  const share = on && home.tailscale === 'installed';
  if (share && !(await askShare())) {
    redraw();
    return;
  }
  try {
    await setPrefer(on ? 'tailnet' : 'wifi', share);
    if (on && place() !== 'tailnet' && (await tailnetReachable({ again: true })) && !standalone()) {
      goTo('tailnet', '#/settings'); // there, to add it to the Home Screen
      return;
    }
  } catch (error) {
    toast(error.message, 'warn');
  }
  redraw();
}

// The Home Screen: the button that adds Deck, where this address works, Use Tailscale, and Start
// with Wi-Fi.
function homeGroup(home, reachable, reached, redraw) {
  const where = place();
  const installed = standalone();
  const rows = [installed
    ? row('On Your Home Screen', h('span.status-val', null, h('span.dot.ok'), 'Yes'))
    : h('button.group-row.group-btn.add-btn', { type: 'button', onclick: addToHomeScreen },
      icon('add-square'), h('span.grow', null, addLabel()), icon('forward', 'chev')),
  row('Works On', WORKS[where] || location.host)];
  const foot = [];

  if (home && (home.tailscale !== 'none' || home.prefer === 'tailnet')) {
    const sw = h('input.switch', { type: 'checkbox', role: 'switch', id: 'useTailscale', 'aria-describedby': 'useTailscaleNote' });
    sw.checked = home.prefer === 'tailnet';
    sw.addEventListener('change', () => { sw.disabled = true; useTailscale(sw.checked, home, redraw); });
    rows.push(h('label.group-row.switch-row', { for: 'useTailscale' },
      h('span.grow', null, h('span.group-label', null, 'Use Tailscale'),
        h('span.group-note', { id: 'useTailscaleNote' }, tailscaleNote(home, reached))), sw));
    if (home.prefer === 'tailnet' && where !== 'tailnet' && installed && reached) {
      rows.push(h('a.group-row.group-btn', { href: home.tailnetUrl }, icon('device'),
        h('span.grow', null, 'Open at ', h('b', null, hostOf(home.tailnet))), icon('forward', 'chev')));
      foot.push('This icon opens on Wi-Fi. Open Deck through Tailscale and add it again for one that works anywhere.');
    }
  }

  if (where === 'tailnet' && location.protocol === 'http:') {
    foot.push('An icon added at this plain address opens only while the Q2 can be reached, so it can’t bring up the hotspot card. Turn on HTTPS for your tailnet (Tailscale’s admin console → DNS → HTTPS Certificates): Deck moves to its secure address, and an icon added there opens anywhere.');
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
    if (home.startWithWifi && home.holdsWifi) {
      const keep = h('input.switch', { type: 'checkbox', role: 'switch', id: 'wifiKeep', 'aria-describedby': 'wifiKeepNote' });
      keep.checked = !!home.keepWifi;
      keep.addEventListener('change', async () => {
        keep.disabled = true;
        try {
          await setKeepWifi(keep.checked);
          toast(keep.checked ? 'Smart Wi-Fi leaves Wi-Fi on while Deck runs' : 'Smart Wi-Fi can turn Wi-Fi off, and Deck with it', 'ok');
        } catch (error) {
          keep.checked = !keep.checked;
          toast(error.message, 'warn');
        }
        redraw();
      });
      rows.push(h('label.group-row.switch-row', { for: 'wifiKeep' },
        h('span.grow', null, h('span.group-label', null, 'Keep Wi-Fi On'),
          h('span.group-note', { id: 'wifiKeepNote' }, 'With Smart Wi-Fi on, the Q2 keeps Wi-Fi on while it’s connected, so Deck can be reached. Standby and Auto Power-Off still apply. It uses more battery.')), keep));
    }
  } else if (home) {
    rows.push(row('Start with Wi-Fi', 'Update Q2 Pod'));
  }
  return group('Home Screen', rows, foot.join(' ') || null);
}

// Away from Wi-Fi, on a phone: the hotspot button (iPhone, iPad) and whether the Q2 looks for Wi-Fi.
function awayGroup(home, redraw) {
  if (!isPhone(device())) return null;
  const ios = hotspotButton();
  const remote = window.isSecureContext || !home?.tailnet?.startsWith('https:') ? '/bluetooth/' : home.tailnet + '/bluetooth/';
  const rows = [h('a.group-row.group-btn', { href: remote },
    icon('bluetooth'), h('span.grow', null, h('span.group-label', null, 'Bluetooth Remote'),
      h('span.group-note', null, 'Open once over HTTPS to control playback without Wi-Fi. Use Chrome on Android or Bluefy on iPhone.')), icon('forward', 'chev'))];
  if (ios) {
    rows.push(h('button.group-row.group-btn.hotspot-btn', { type: 'button', onclick: () => openHotspotGuide().then((d) => d.addEventListener('close', redraw)) },
      icon('hotspot'), h('span.grow', null, 'Hotspot Button'), h('span.group-value', null, hotspotReady() ? 'Ready' : 'Set Up'), icon('forward', 'chev')));
  }
  if (home && home.smartWifi !== null && home.smartWifi !== undefined) {
    rows.push(row('Smart Wi-Fi on the Q2', home.smartWifi ? h('span.status-val', null, h('span.dot', { class: 'wait' }), 'On') : 'Off'));
  }
  const foot = [ios
    ? 'When Deck can’t find the Q2, Turn On Hotspot turns on your iPhone’s hotspot, and the Q2 joins it in a few seconds.'
    : 'When Deck can’t find the Q2, turn on your phone’s hotspot: the Q2 joins it in a few seconds, once it has joined it before.'];
  if (home?.smartWifi) foot.push('Turn Smart Wi-Fi off on the Q2 (System settings → Power): while it’s on, the Q2 stops looking for Wi-Fi.');
  return group('Away From Wi-Fi', rows, foot.join(' '));
}

let askedToAdd = false; // #/settings?add=1 opens the steps once a page load

export function settingsView(route) {
  const p = page({ title: 'Settings', back: null });
  const body = h('div.page-body.settings');
  p.el.append(body);
  let home = null;
  let reachable = false;
  let reached = false; // this phone reaches Deck through Tailscale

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

    body.replaceChildren(...[ // a group with nothing to show is null, which replaceChildren would print
      group('Appearance', [h('div.group-row', null, seg), follow],
        'Off, or without a colour from the Q2, Deck is black and white.'),
      group('Q2', [
        row('Status', h('span.status-val', null, dot, status)),
        row('Address', location.host),
        row('Player Control', player.canPlay ? 'Available' : 'Update Q2 Pod'),
        s?.output ? row('Output', OUTPUTS[s.output] || s.output) : null,
        eq.installed ? h('a.group-row.group-btn', { href: '#/eq' }, icon('eq'), h('span.grow', null, 'EQ'), icon('forward', 'chev')) : null,
      ], player.canPlay ? null : 'This Q2 Pod has no player interface yet, so Deck can browse the card but not play. Update Q2 Pod to play from here.'),
      player.canPlay ? lockScreenGroup() : null,
      homeGroup(home, reachable, reached, () => homeState().then(async (state) => {
        home = state;
        reached = state.prefer === 'tailnet' && await tailnetReachable();
        draw();
      })),
      awayGroup(home, draw),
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
    ].filter(Boolean));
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
    if (state.prefer === 'tailnet' && place() !== 'tailnet' && (reached = await tailnetReachable())) draw();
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
  const offLock = lockScreen.onChange((st) => {
    const note = p.el.querySelector('#lockScreenNote');
    if (note) note.textContent = LOCK_NOTE[st] || LOCK_NOTE.off;
    const sw = p.el.querySelector('#lockScreen');
    if (sw) sw.checked = lockScreen.wanted;
  });
  return { el: p.el, destroy: () => { off(); offLib(); offInstall(); offLock(); }, onInfo: draw };
}
