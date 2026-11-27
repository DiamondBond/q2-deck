// Menus: a popover at the pointer or under its button; on a phone, an action sheet from the bottom.
// items: [{ label, icon, note, checked, danger, run }] with '-' a separator and { title } a heading.

import { $, h, icon, phone } from '../dom.js';

let open = null;

export function closeMenu(instant = false) {
  if (!open) return;
  const { root, scrim, returnTo, onKey } = open;
  open = null;
  document.removeEventListener('keydown', onKey, true);
  if (instant) {
    root.remove();
    scrim.remove();
  } else {
    root.classList.add('out');
    scrim.classList.add('out');
    setTimeout(() => { root.remove(); scrim.remove(); }, 260);
  }
  if (returnTo?.isConnected) returnTo.focus({ preventScroll: true });
}

export const menuOpen = () => !!open;

// anchor: the button it opened from, or a pointer event (a right click, a long press).
export function openMenu({ items, head, anchor, sheet = phone.matches }) {
  closeMenu(true);
  const layer = $('layer');
  const scrim = h('div.scrim', { class: sheet ? null : 'clear' });
  const list = h('div.menu-list', { role: 'menu' });
  const buttons = [];
  for (const item of items) {
    if (!item) continue;
    if (item === '-') {
      list.append(h('div.menu-sep', { role: 'separator' }));
      continue;
    }
    if (item.title) {
      list.append(h('p.menu-title', null, item.title));
      continue;
    }
    const checkable = item.checked !== undefined;
    const b = h('button.menu-item', {
      type: 'button',
      role: checkable ? 'menuitemradio' : 'menuitem',
      'aria-checked': checkable ? String(!!item.checked) : null,
      class: item.danger ? 'danger' : null,
      disabled: item.disabled,
      tabindex: '-1',
    },
    checkable ? icon('check', 'check') : item.icon ? icon(item.icon) : null,
    h('span.grow', null, item.label, item.note ? h('span.note', null, item.note) : null),
    checkable && item.icon ? icon(item.icon) : null);
    b.addEventListener('click', () => {
      closeMenu();
      item.run?.();
    });
    buttons.push(b);
    list.append(b);
  }
  const root = h(sheet ? 'div.sheet' : 'div.menu', { role: 'presentation' });
  if (head) root.append(head);
  root.append(list);
  if (sheet) root.append(h('button.menu-cancel', { type: 'button', onclick: () => closeMenu() }, 'Cancel'));
  scrim.addEventListener('pointerdown', (e) => { e.preventDefault(); closeMenu(); });
  scrim.addEventListener('contextmenu', (e) => e.preventDefault());
  layer.append(scrim, root);

  if (!sheet) place(root, anchor);

  const onKey = (e) => {
    const i = buttons.indexOf(document.activeElement);
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closeMenu();
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      e.stopPropagation();
      const enabled = buttons.filter((b) => !b.disabled);
      const at = enabled.indexOf(document.activeElement);
      const nextAt = e.key === 'ArrowDown' ? (at + 1) % enabled.length : (at - 1 + enabled.length) % enabled.length;
      enabled[nextAt]?.focus();
    } else if (e.key === 'Tab') {
      e.preventDefault();
    } else if ((e.key === 'Enter' || e.key === ' ') && i >= 0) {
      e.preventDefault();
      buttons[i].click();
    }
  };
  document.addEventListener('keydown', onKey, true);
  const returnTo = anchor instanceof Element ? anchor : document.activeElement;
  open = { root, scrim, returnTo, onKey };
  const first = buttons.find((b) => b.getAttribute('aria-checked') === 'true') || buttons.find((b) => !b.disabled);
  // A keyboard user lands in the menu; a pointer's menu doesn't show a ring until a key is pressed.
  first?.focus({ preventScroll: true });
}

function place(root, anchor) {
  const vw = innerWidth;
  const vh = innerHeight;
  const r = root.getBoundingClientRect();
  let x;
  let y;
  let ox = 'left';
  let oy = 'top';
  if (anchor instanceof Element) {
    const a = anchor.getBoundingClientRect();
    x = a.right - r.width;
    if (x < 8) x = a.left;
    y = a.bottom + 6;
    if (y + r.height > vh - 8) {
      y = a.top - r.height - 6;
      oy = 'bottom';
    }
    ox = x === a.left ? 'left' : 'right';
  } else {
    x = anchor?.clientX ?? vw / 2;
    y = anchor?.clientY ?? vh / 2;
    if (x + r.width > vw - 8) { x -= r.width; ox = 'right'; }
    if (y + r.height > vh - 8) { y -= r.height; oy = 'bottom'; }
  }
  x = Math.max(8, Math.min(x, vw - r.width - 8));
  y = Math.max(8, Math.min(y, vh - r.height - 8));
  root.style.left = `${x}px`;
  root.style.top = `${y}px`;
  root.style.setProperty('--ox', ox);
  root.style.setProperty('--oy', oy);
}

// A menu's heading: a picture, a title and a line under it.
export function menuHead(art, title, sub) {
  return h('div.menu-head', null, art, h('div', null, h('p.t', null, title), sub ? h('p.s', null, sub) : null));
}
