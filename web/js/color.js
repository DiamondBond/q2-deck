// Now Playing's colour, read from the song's picture: a flat background deepened so white reads on
// it. A song without a picture takes the Q2's accent, or a graphite grey in black and white. The
// change fades (a CSS transition on the registered --np-bg).

import { pickColor, backdrop, rgbToHex } from './color-core.js';
import { parseAccent, isNeutral } from './accent-core.js';
import { activeAccent } from './accent.js';

const GRAPHITE = { rgb: [58, 58, 62], vivid: false };
const cache = new Map();
let currentUrl;
let picked = null;

function sample(url) {
  if (cache.has(url)) return cache.get(url);
  const p = new Promise((resolve) => {
    const img = new Image();
    img.decoding = 'async';
    img.onload = () => {
      try {
        const n = 40;
        const canvas = document.createElement('canvas');
        canvas.width = n;
        canvas.height = n;
        const ctx = canvas.getContext('2d', { willReadFrequently: true });
        ctx.drawImage(img, 0, 0, n, n);
        resolve(pickColor(ctx.getImageData(0, 0, n, n).data));
      } catch {
        resolve(null);
      }
    };
    img.onerror = () => resolve(null);
    img.src = `${url}${url.includes('?') ? '&' : '?'}s=96`;
  });
  cache.set(url, p);
  if (cache.size > 100) cache.delete(cache.keys().next().value);
  return p;
}

function fallback() {
  const rgb = parseAccent(activeAccent());
  return rgb && !isNeutral(rgb) ? { rgb, vivid: true } : GRAPHITE;
}

function apply() {
  const c = picked || fallback();
  document.documentElement.style.setProperty('--np-bg', rgbToHex(backdrop(c.rgb, c.vivid)));
}

// The picture's URL (null: none): its colour applied once it's read.
export async function colorFrom(url) {
  if (url === currentUrl) return;
  currentUrl = url;
  if (!url) {
    picked = null;
    apply();
    return;
  }
  const c = await sample(url);
  if (currentUrl !== url) return;
  picked = c;
  apply();
}

// The accent changed: a song without a picture follows it.
addEventListener('deck-theme', () => { if (!picked) apply(); });
