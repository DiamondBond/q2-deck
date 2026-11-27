// Small DOM helpers: elements built in code (never from HTML strings), icons from the sprite.

export const $ = (id) => document.getElementById(id);

const SVG = 'http://www.w3.org/2000/svg';

// h('button.row.big', { type: 'button', onclick: fn, dataset: { id } }, child, …)
export function h(spec, attrs, ...children) {
  const [tag, ...classes] = spec.split('.');
  const el = document.createElement(tag || 'div');
  if (classes.length) el.className = classes.join(' ');
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (v == null || v === false) continue;
      if (k === 'class') el.className = el.className ? `${el.className} ${v}` : v;
      else if (k === 'text') el.textContent = v;
      else if (k === 'dataset') Object.assign(el.dataset, v);
      else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? '' : v);
    }
  }
  append(el, children);
  return el;
}

function append(el, children) {
  for (const c of children) {
    if (c == null || c === false) continue;
    if (Array.isArray(c)) append(el, c);
    else el.append(c instanceof Node ? c : String(c));
  }
}

export function icon(name, cls) {
  const svg = document.createElementNS(SVG, 'svg');
  svg.setAttribute('class', cls ? `i ${cls}` : 'i');
  svg.setAttribute('aria-hidden', 'true');
  const use = document.createElementNS(SVG, 'use');
  use.setAttribute('href', `#i-${name}`);
  svg.append(use);
  return svg;
}

// The icon inside an element swapped: <svg><use href="#i-play"> → #i-pause.
export function setIcon(el, name) {
  const use = el.querySelector('use');
  const href = `#i-${name}`;
  if (use && use.getAttribute('href') !== href) use.setAttribute('href', href);
}

export function setText(el, text) {
  text = text ?? '';
  if (el.textContent !== text) el.textContent = text;
}

// Text with the query's matches in <mark>: ranges from search-core's highlight.
export function marked(text, ranges) {
  const frag = document.createDocumentFragment();
  let at = 0;
  for (const [a, b] of ranges) {
    if (a > at) frag.append(text.slice(at, a));
    frag.append(h('mark', null, text.slice(a, b)));
    at = b;
  }
  if (at < text.length) frag.append(text.slice(at));
  return frag;
}

export const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
export const coarse = matchMedia('(hover: none), (pointer: coarse)');
export const phone = matchMedia('(max-width: 699px)');
export const desktop = matchMedia('(min-width: 1100px)');

// Fires `fn` at most every `ms`, the last call always landing.
export function throttle(fn, ms) {
  let last = 0;
  let timer = 0;
  let args = null;
  const run = () => {
    timer = 0;
    last = performance.now();
    fn(...args);
  };
  const t = (...a) => {
    args = a;
    const wait = ms - (performance.now() - last);
    if (wait <= 0) run();
    else if (!timer) timer = setTimeout(run, wait);
  };
  t.flush = () => { if (timer) { clearTimeout(timer); run(); } };
  return t;
}

// A press that waits `ms` (a long press), cancelled by moving or lifting: for the touch menu.
export function onLongPress(el, fn, ms = 480) {
  let timer = 0;
  let start = null;
  const cancel = () => { clearTimeout(timer); timer = 0; };
  el.addEventListener('pointerdown', (e) => {
    if (e.pointerType === 'mouse') return;
    start = [e.clientX, e.clientY];
    const target = e.target;
    timer = setTimeout(() => {
      timer = 0;
      el.dataset.longPressed = '1';
      navigator.vibrate?.(8);
      fn(e, target);
    }, ms);
  });
  el.addEventListener('pointermove', (e) => {
    if (timer && start && Math.hypot(e.clientX - start[0], e.clientY - start[1]) > 8) cancel();
  });
  el.addEventListener('pointerup', cancel);
  el.addEventListener('pointercancel', cancel);
  // The click after a long press isn't a tap.
  el.addEventListener('click', (e) => {
    if (el.dataset.longPressed) {
      delete el.dataset.longPressed;
      e.preventDefault();
      e.stopImmediatePropagation();
    }
  }, true);
  el.addEventListener('contextmenu', (e) => { if (e.pointerType !== 'mouse' && coarse.matches) e.preventDefault(); });
}
