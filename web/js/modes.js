// Shuffle and Repeat: buttons that show the Q2's mode and open a menu of the firmware's modes.
// Lit when not the usual (shuffle off, repeat "Play All").

import { h, icon, setIcon } from './dom.js';
import { openMenu } from './ui/menu.js';
import { player, setShuffle, setRepeat } from './player.js';
import { SHUFFLE, REPEAT } from './state-core.js';

const REPEAT_ICON = ['stop-after', 'stop-after', 'repeat', 'repeat-1', 'repeat', 'repeat'];
const REPEAT_BADGE = ['', 'A', '', '', 'A', ''];

function paint(btn, kind, s, withLabel) {
  const modes = s?.modes;
  const off = !player.canPlay || !s;
  btn.disabled = off;
  if (kind === 'shuffle') {
    const m = modes?.shuffle ?? 0;
    const label = SHUFFLE[m]?.label ?? 'Off';
    btn.classList.toggle('on', m !== 0);
    btn.setAttribute('aria-label', `Shuffle: ${label}`);
    btn.title = `Shuffle: ${label}`;
    if (withLabel) withLabel.textContent = m ? label : 'Shuffle';
  } else {
    const m = modes?.repeat ?? 2;
    const label = REPEAT[m]?.label ?? 'Play All';
    btn.classList.toggle('on', m !== 2);
    setIcon(btn, REPEAT_ICON[m] || 'repeat');
    if (REPEAT_BADGE[m]) btn.dataset.badge = REPEAT_BADGE[m];
    else delete btn.dataset.badge;
    btn.setAttribute('aria-label', `Repeat: ${label}`);
    btn.title = `Repeat: ${label}`;
    if (withLabel) withLabel.textContent = m === 2 ? 'Repeat' : label;
  }
}

function menuFor(btn, kind) {
  const s = player.state;
  if (kind === 'shuffle') {
    const m = s?.modes?.shuffle ?? 0;
    openMenu({ anchor: btn, items: [{ title: 'Shuffle' }, ...SHUFFLE.map((o) => ({ label: o.label, checked: o.value === m, run: () => setShuffle(o.value) }))] });
  } else {
    const m = s?.modes?.repeat ?? 2;
    openMenu({ anchor: btn, items: [{ title: 'Repeat' }, ...REPEAT.map((o) => ({ label: o.label, note: o.note, checked: o.value === m, run: () => setRepeat(o.value) }))] });
  }
}

// An existing button made a mode button. Returns a function that stops it following the player.
export function wireMode(btn, kind, label = null) {
  btn.addEventListener('click', () => menuFor(btn, kind));
  const update = (s) => paint(btn, kind, s, label);
  update(player.state);
  return player.subscribe(update);
}

// Two chips with their words, for the Queue page.
export function modeButtons() {
  const sl = h('span');
  const rl = h('span');
  const shuffle = h('button.chip.mode-btn', { type: 'button', 'aria-haspopup': 'menu' }, icon('shuffle'), sl);
  const repeat = h('button.chip.mode-btn', { type: 'button', 'aria-haspopup': 'menu' }, icon('repeat'), rl);
  const offs = [wireMode(shuffle, 'shuffle', sl), wireMode(repeat, 'repeat', rl)];
  return { el: h('div.chips', null, shuffle, repeat), destroy: () => offs.forEach((f) => f()) };
}
