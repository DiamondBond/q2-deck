// Settings: the theme, the Q2's connection, the library and Deck's version.

import { $, h, icon } from '../dom.js';
import { lib, rescan, getInfo } from '../library.js';
import { player } from '../player.js';
import { toast } from '../ui/toast.js';
import { number } from '../format.js';
import { accentName } from '../accent-core.js';
import { q2Accent, followingAccent, followAccent } from '../accent.js';
import { page } from './common.js';
import { eq } from './eq.js';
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
  stopped: 'Stopped while the Q2 was idle or other audio played. Tap anywhere in Deck to start them again.',
};
function lockScreenGroup() {
  if (!lockScreenSupported()) return null;
  const sw = h('input.switch', { type: 'checkbox', role: 'switch', id: 'lockScreen', 'aria-describedby': 'lockScreenNote' });
  sw.checked = lockScreen.wanted;
  sw.addEventListener('change', () => lockScreen.set(sw.checked));
  const note = h('span.group-note', { id: 'lockScreenNote' }, LOCK_NOTE[lockScreen.status] || LOCK_NOTE.off);
  const off = lockScreen.onChange((s) => {
    if (!note.isConnected) return off();
    note.textContent = LOCK_NOTE[s] || LOCK_NOTE.off;
    sw.checked = lockScreen.wanted;
  });
  return group('Lock Screen', [
    h('label.group-row.switch-row', { for: 'lockScreen' }, h('span.grow', null, h('span.group-label', null, 'Lock Screen Controls'), note), sw),
  ], 'Experimental. A web page gets lock screen controls only while it plays sound, so Deck plays silence on this phone while they’re on: other audio here stops, it uses some battery, and they go after 15 minutes with the Q2 paused.');
}

const row = (label, value, extra) => h('div.group-row', null, h('span.grow', null, label), value != null ? h('span.group-value', null, value) : null, extra || null);

export function settingsView() {
  const p = page({ title: 'Settings', back: null });
  const body = h('div.page-body.settings');
  p.el.append(body);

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
      player.canPlay ? lockScreenGroup() : null,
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
  return { el: p.el, destroy: () => { off(); offLib(); }, onInfo: draw };
}
