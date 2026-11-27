// Colour from an album's picture: the one Now Playing is painted with. Pure: pixels in, colours out.

export function hexToRgb(hex) {
  const h = hex.replace('#', '');
  const n = parseInt(h.length === 3 ? [...h].map((c) => c + c).join('') : h, 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

export const rgbToHex = (rgb) => `#${rgb.map((v) => Math.round(Math.max(0, Math.min(255, v))).toString(16).padStart(2, '0')).join('')}`;

export function rgbToHsl([r, g, b]) {
  r /= 255; g /= 255; b /= 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const l = (max + min) / 2;
  if (max === min) return [0, 0, l];
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  let h;
  if (max === r) h = (g - b) / d + (g < b ? 6 : 0);
  else if (max === g) h = (b - r) / d + 2;
  else h = (r - g) / d + 4;
  return [h * 60, s, l];
}

export function hslToRgb([h, s, l]) {
  h = ((h % 360) + 360) % 360 / 360;
  if (!s) return [l * 255, l * 255, l * 255];
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
  const p = 2 * l - q;
  const f = (t) => {
    if (t < 0) t += 1;
    if (t > 1) t -= 1;
    if (t < 1 / 6) return p + (q - p) * 6 * t;
    if (t < 1 / 2) return q;
    if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
    return p;
  };
  return [f(h + 1 / 3) * 255, f(h) * 255, f(h - 1 / 3) * 255];
}

export function luminance([r, g, b]) {
  const c = [r, g, b].map((v) => {
    v /= 255;
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
}

export function contrast(a, b) {
  const x = luminance(a);
  const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

// The picture's colour: RGBA pixels (a small copy of it) → { rgb, vivid } or null when it has none
// to give (all transparent). Pixels are binned by hue and lightness; a bin counts for how many
// pixels it holds, more for saturated mid-tones. The best bin of colour wins; a grey picture gives
// its average, not vivid.
export function pickColor(data) {
  const bins = new Map();
  let total = 0;
  const avg = [0, 0, 0];
  for (let p = 0; p < data.length; p += 4) {
    if (data[p + 3] < 128) continue;
    const rgb = [data[p], data[p + 1], data[p + 2]];
    avg[0] += rgb[0]; avg[1] += rgb[1]; avg[2] += rgb[2];
    total++;
    const [h, s, l] = rgbToHsl(rgb);
    if (s < 0.22 || l < 0.12 || l > 0.9) continue;
    const key = Math.floor(h / 20) * 4 + Math.min(3, Math.floor(l * 4));
    const w = s * s * (1 - Math.abs(l - 0.5) * 1.4);
    let bin = bins.get(key);
    if (!bin) bins.set(key, bin = { w: 0, r: 0, g: 0, b: 0, n: 0 });
    bin.w += w;
    bin.r += rgb[0] * w; bin.g += rgb[1] * w; bin.b += rgb[2] * w;
    bin.n++;
  }
  if (!total) return null;
  let best = null;
  for (const bin of bins.values()) if (!best || bin.w > best.w) best = bin;
  // Colour from a speck (under 3% of the picture, weighted) doesn't speak for it.
  if (best && best.n / total >= 0.03 && best.w > 0) {
    return { rgb: [best.r / best.w, best.g / best.w, best.b / best.w], vivid: true };
  }
  return { rgb: avg.map((v) => v / total), vivid: false };
}

// Lightness moved, a step at a time, until `ok(rgb)` or it reaches `to`.
function walk(hsl, to, ok) {
  const [h, s] = hsl;
  let l = hsl[2];
  const step = to > l ? 0.01 : -0.01;
  let rgb = hslToRgb([h, s, l]);
  while (!ok(rgb) && (step > 0 ? l < to : l > to)) {
    l += step;
    rgb = hslToRgb([h, s, l]);
  }
  return rgb;
}

const WHITE = [255, 255, 255];

// The Now Playing background: the colour deepened until white text on it reads (4.5:1), its
// saturation held back from neon, and never quite black.
export function backdrop(rgb, vivid = true) {
  let [h, s, l] = rgbToHsl(rgb);
  s = vivid ? Math.min(Math.max(s, 0.35), 0.72) : Math.min(s, 0.12);
  l = Math.min(l, 0.46);
  return walk([h, s, Math.max(l, 0.14)], 0.1, (c) => contrast(c, WHITE) >= 4.5);
}

// The colour as an accent on `surface` (a bar's background): lightened or deepened until it stands
// 3:1 from it, for a scrubber's fill or a lit icon.
export function inkOn(rgb, surface, min = 3) {
  const darkSurface = luminance(surface) < 0.2;
  const [h, s, l] = rgbToHsl(rgb);
  return walk([h, Math.max(s, 0.45), l], darkSurface ? 0.92 : 0.12, (c) => contrast(c, surface) >= min);
}
