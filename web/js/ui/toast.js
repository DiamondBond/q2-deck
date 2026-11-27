// Brief messages at the bottom: what a command couldn't do, or that it did.

import { $, h, icon } from '../dom.js';

let last = { text: '', at: 0 };

export function toast(text, kind = 'warn', ms = 3200) {
  if (!text) return;
  const now = Date.now();
  if (text === last.text && now - last.at < 1500) return; // a slider's burst of the same refusal
  last = { text, at: now };
  const box = $('toasts');
  while (box.children.length >= 3) box.firstElementChild.remove();
  const el = h('div.toast', { class: kind, role: kind === 'warn' ? 'alert' : 'status' },
    icon(kind === 'ok' ? 'check' : 'warn'), h('span', null, text));
  box.append(el);
  setTimeout(() => {
    el.classList.add('out');
    setTimeout(() => el.remove(), 260);
  }, ms);
}
