// Settings' Add to Home Screen: to the address that keeps working first (q2deck.local, from the
// QR code's IP), then the browser's own Install where it has one, else a sheet with this phone's and
// browser's steps; on a computer, a code to scan with the phone too.

import { h, icon } from '../dom.js';
import { toast } from '../ui/toast.js';
import { homeState, localReachable, tailnetReachable, secureTailnet, goTo, place, canInstall, install } from '../home.js';
import { deviceOf, isPhone, addSteps, runs } from '../home-core.js';

export const device = () => deviceOf(navigator.userAgent, navigator.maxTouchPoints || 0);

// The button's label: what it does here.
export function addLabel(dev = device()) {
  if (isPhone(dev)) return 'Add to Home Screen';
  return dev === 'mac-safari' ? 'Add to Dock or Phone' : 'Add to Your Phone';
}

export async function addToHomeScreen() {
  const home = await homeState().catch(() => null);
  const where = place();
  if (home?.prefer === 'tailnet' && (where !== 'tailnet' ? await tailnetReachable() : await secureTailnet())) {
    goTo('tailnet', '#/settings?add=1'); // the sheet opens there: the secure address, where it answers
    return;
  }
  if (where === 'lan' && await localReachable()) {
    goTo('local', '#/settings?add=1');
    return;
  }
  if (canInstall()) {
    if (await install()) toast('Deck is on your Home Screen', 'ok');
    return;
  }
  openAddSheet();
}

export function openAddSheet() {
  document.querySelector('.add-dlg')?.close();
  const dev = device();
  const phone = isPhone(dev);
  const steps = addSteps(dev);
  const where = place();
  const title = phone ? 'Add Deck to Your Home Screen' : 'Deck on Your Phone';

  let code = null;
  if (!phone) {
    const here = where === 'tailnet' ? `?here=${location.protocol.replace(':', '')}` : '';
    const img = h('img', { src: `/api/home/qr${here}`, alt: 'A code that opens Deck on a phone', width: 212, height: 212 });
    code = h('figure.add-qr', null, img,
      h('figcaption', null, 'Scan it with your phone’s camera: Deck opens there, signed in, with the steps to add it.'));
    img.addEventListener('error', () => code.remove());
  }
  const list = steps.length ? h('ol.add-steps', null, steps.map((step) => h('li', null,
    h('span.add-icon', null, icon(step.icon)),
    h('span.add-text', null, runs(step.text).map(([text, bold]) => (bold ? h('b', null, text) : text)))))) : null;
  const note = where === 'lan'
    ? h('p.add-note', null, 'This is the Q2’s address on this Wi-Fi, so an icon added here works on this Wi-Fi only.')
    : where === 'tailnet' ? h('p.add-note', null, 'The icon opens Deck wherever this device has Tailscale on.') : null;

  const buttons = h('form.dlg-buttons', { method: 'dialog' });
  if (canInstall()) {
    buttons.append(h('button.btn', { type: 'submit', value: 'done' }, 'Not Now'), ' ',
      h('button.btn.primary', { type: 'button', autofocus: true, onclick: async () => {
        dlg.close();
        if (await install()) toast('Deck is on your Home Screen', 'ok');
      } }, 'Install'));
  } else {
    buttons.append(h('button.btn.primary', { autofocus: true }, 'Done'));
  }
  const dlg = h('dialog.dlg.add-dlg', { 'aria-labelledby': 'addTitle' },
    h('h2', { id: 'addTitle' }, title),
    code,
    code && list ? h('h3.keys-sub', null, dev === 'mac-safari' ? 'Or in this Mac’s Dock' : 'Or on this computer') : null,
    list, note, buttons);
  dlg.addEventListener('close', () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
  return dlg;
}
