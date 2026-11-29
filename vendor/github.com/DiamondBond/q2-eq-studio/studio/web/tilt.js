// A tilt: the whole curve sloping up or down, in dB per octave. Loaded by index.html after eq.js as
// window.Q2Tilt and by tilt.test.mjs as a module. No dependency.
//
// A tilt of s dB/oct (positive is treble up, bass down) has the ideal curve
//   full:     T(f) = s·log2(f/500)
//   exclude:  T(f) = s·(−sp(log2(183/f)) + sp(log2(f/2170)))
// with sp(x) = log2(1 + 2^(10x))/10, so the midrange between 183 Hz and 2170 Hz is left flat. The Q2
// plays only peak and shelf filters, so each mode is a fixed set of shelves, each at round(s·c, 2) dB.
// The shelves come from `python3 tools/tilt.py`, which fits them; the constants here are its output.
(function (root, make) {
  if (typeof module === 'object' && module.exports) module.exports = make();
  else root.Q2Tilt = make();
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  const MAX = 2; // dB per octave, either way

  // ponytail: within 0.1 dB of T up to 16 kHz at every rate the Q2 plays; from 16 to 20 kHz the
  // shelves' bilinear cramping leaves up to about 0.3 dB. More HSC bands in tools/tilt.py if that matters.
  const SETS = Object.freeze({
    full: [
      { type: 'LSC', freq: 26, q: 1.05, c: -0.4676 },
      { type: 'LSC', freq: 48, q: 0.67, c: -0.8727 },
      { type: 'LSC', freq: 160, q: 0.44, c: -3.3996 },
      { type: 'HSC', freq: 1498, q: 0.44, c: 3.2508 },
      { type: 'HSC', freq: 5155, q: 0.63, c: 0.9639 },
      { type: 'HSC', freq: 9960, q: 0.82, c: 0.539 },
      { type: 'HSC', freq: 16222, q: 0.76, c: 0.6448 },
    ],
    mid: [
      { type: 'LSC', freq: 26, q: 0.96, c: -0.6426 },
      { type: 'LSC', freq: 56, q: 0.65, c: -1.8238 },
      { type: 'LSC', freq: 128, q: 0.86, c: -0.8129 },
      { type: 'HSC', freq: 3135, q: 0.81, c: 0.9686 },
      { type: 'HSC', freq: 6334, q: 0.72, c: 1.186 },
      { type: 'HSC', freq: 11308, q: 0.85, c: 0.5721 },
      { type: 'HSC', freq: 16715, q: 0.88, c: 0.4859 },
    ],
  });

  const clamp = (value, low, high) => Math.min(Math.max(value, low), high);

  // The tilt with a slope of two decimals within MAX, and no -0.
  function normalize(t) {
    const value = Number(t?.slope);
    const slope = clamp(Number.isFinite(value) ? +value.toFixed(2) : 0, -MAX, MAX);
    return { slope: slope || 0, exclude: !!t?.exclude };
  }

  // The shelves a tilt plays as: none when flat.
  function bands(tilt) {
    const { slope, exclude } = normalize(tilt);
    if (!slope) return [];
    return SETS[exclude ? 'mid' : 'full'].map(({ type, freq, q, c }) => ({
      on: true, channel: 'all', type, freq, gain: +(slope * c).toFixed(2), q,
    }));
  }

  const count = (tilt) => bands(tilt).length;

  // The preset as the Q2 should receive it: the tilt's shelves added after its own bands.
  const apply = (preset) => ({ ...preset, bands: [...preset.bands, ...bands(preset.tilt)] });

  // apply's inverse: the tilt's shelves taken out of a preset and set back as its tilt. Each set is
  // looked for whole, and the search starts from the end, where apply put them.
  function split(preset) {
    for (const name of ['full', 'mid']) {
      const set = SETS[name];
      const claimed = new Set();
      const at = [];
      for (const entry of set) {
        const i = preset.bands.findLastIndex((band, index) => !claimed.has(index) && band.on === true
          && band.channel === 'all' && band.type === entry.type && band.freq === entry.freq && band.q === entry.q);
        if (i < 0) break;
        claimed.add(i);
        at.push(i);
      }
      if (at.length < set.length) continue;

      const biggest = set.reduce((best, entry, i) => (Math.abs(entry.c) > Math.abs(set[best].c) ? i : best), 0);
      const slope = +(preset.bands[at[biggest]].gain / set[biggest].c).toFixed(2);
      if (!slope || Math.abs(slope) > MAX) continue;
      if (!at.every((i, j) => preset.bands[i].gain === +(slope * set[j].c).toFixed(2))) continue;

      return {
        ...preset,
        bands: preset.bands.filter((_, index) => !claimed.has(index)),
        tilt: { slope, exclude: name === 'mid' },
      };
    }
    return { ...preset, tilt: normalize(preset.tilt) };
  }

  return { SETS, MAX, normalize, bands, count, apply, split };
});
