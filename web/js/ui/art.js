// Album art: the right size for the place and the screen (?s= with a 2x for sharp screens), loaded
// as it nears the screen, faded in; with no picture, a flat colour from the album's id and its
// initials.

import { h } from '../dom.js';
import { hue, initials } from '../format.js';

const SIZES = [96, 192, 384, 768];
const fit = (px) => SIZES.find((s) => s >= px) ?? 768;
const dpr = () => Math.min(3, window.devicePixelRatio || 1);

let io = null;
function observer() {
  io ??= new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      io.unobserve(e.target);
      load(e.target);
    }
  }, { rootMargin: '400px 0px' });
  return io;
}

function withSize(url, s) {
  return `${url}${url.includes('?') ? '&' : '?'}s=${s}`;
}

function load(el) {
  const want = el._art;
  if (!want?.url) return;
  let img = el.querySelector('img');
  if (!img) {
    img = h('img', { alt: '', decoding: 'async', draggable: 'false' });
    img.addEventListener('load', () => img.classList.add('in'));
    img.addEventListener('error', () => {
      img.remove();
      placeholder(el, el._art);
    });
    el.append(img);
  }
  const one = fit(want.size);
  const two = fit(want.size * 2);
  img.classList.remove('in');
  img.src = withSize(want.url, one);
  if (two !== one && dpr() > 1.2) img.srcset = `${withSize(want.url, one)} 1x, ${withSize(want.url, two)} 2x`;
  else img.removeAttribute('srcset');
  if (img.complete && img.naturalWidth) img.classList.add('in');
}

function placeholder(el, want) {
  let ph = el.querySelector('.ph');
  if (!ph) {
    ph = h('span.ph', { 'aria-hidden': 'true' });
    el.prepend(ph);
  }
  const hh = hue(want.id || want.name || '');
  ph.style.background = `hsl(${hh} 32% 46%)`;
  ph.style.setProperty('--ph-size', `${Math.max(12, Math.round(want.size * 0.34))}px`);
  ph.textContent = want.size >= 40 ? initials(want.name) : '';
}

// el: a .art element. url: the picture without ?s (null when there's none). size: its CSS width.
// lazy: wait until it's near the screen (rows of a virtual list are there already: false).
export function setArt(el, { url, size, id, name, lazy = true }) {
  const prev = el._art;
  if (prev && prev.url === url && prev.id === id && prev.size === size) return;
  el._art = { url, size, id, name };
  el.querySelector('.ph')?.remove();
  const img = el.querySelector('img');
  if (!url) {
    img?.remove();
    placeholder(el, el._art);
    return;
  }
  if (img) {
    img.classList.remove('in');
    img.removeAttribute('srcset');
    img.removeAttribute('src');
  }
  if (lazy) observer().observe(el);
  else load(el);
}

export function art(cls, opts) {
  const el = h(`span.art${cls ? `.${cls}` : ''}`);
  setArt(el, opts);
  return el;
}
