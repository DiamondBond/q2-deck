// The Queue page: what plays next, shuffle and repeat at hand.

import { h } from '../dom.js';
import { queuePane } from '../panes.js';
import { page, scroller } from './common.js';
import { modeButtons } from '../modes.js';

export function queueView() {
  const p = page({ title: 'Queue', back: null });
  const modes = modeButtons('chip');
  p.head.append(h('div.queue-modes', null, modes.el));
  const body = h('div.page-body.queue-page');
  p.el.append(body);
  const pane = queuePane(body, { scroller: scroller() });
  return { el: p.el, destroy: () => { pane.destroy(); modes.destroy(); } };
}
