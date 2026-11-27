// Search over the library: text folded for matching, an index built once, ranked results, and the
// ranges of a name to highlight. Pure, so the worker and the tests use it as it is.
//
// Folding: lower case, accents off (é → e, ß → ss), apostrophes dropped (don't → dont), anything not a
// letter or digit a space. Ranking: an exact match beats a prefix, a prefix beats the start of a later
// word, that beats a match inside a word; at each of those the title beats the artist and the artist
// the album (see FIELD). A query whose words fall in different fields ("abbey beatles") still matches, below a
// whole-phrase match at the start of a word.

const MARKS = /[\u0300-\u036f\u1ab0-\u1aff\u1dc0-\u1dff\u20d0-\u20ff\ufe20-\ufe2f]/g;
const SPECIAL = { ß: 'ss', æ: 'ae', œ: 'oe', ø: 'o', đ: 'd', ð: 'd', ł: 'l', þ: 'th', ı: 'i', ŧ: 't', ħ: 'h' };
const SPECIAL_RE = /[ßæœøđðłþıŧħ]/g;
const APOS = /['’‘`ʼ]/g;
const APOS1 = /['’‘`ʼ]/;
const OTHER = /[^\p{L}\p{N}\p{M}]+/gu;

export function fold(text) {
  return String(text ?? '').toLowerCase().normalize('NFKD').replace(MARKS, '')
    .replace(SPECIAL_RE, (c) => SPECIAL[c]).replace(APOS, '').replace(OTHER, ' ').trim();
}

// One character folded, '' (dropped) or ' ' (a gap): highlight's map back to the original text.
function foldChar(c) {
  if (APOS1.test(c)) return '';
  const f = c.toLowerCase().normalize('NFKD').replace(MARKS, '').replace(SPECIAL_RE, (x) => SPECIAL[x]);
  if (!f) return '';
  return /^[\p{L}\p{N}\p{M}]+$/u.test(f) ? f : ' ';
}

// How a folded field holds the folded query: 4 exact, 3 at its start, 2 at a later word's start,
// 1 inside a word (two letters or more), 0 not at all.
export function level(field, q) {
  if (!q || !field) return 0;
  if (field === q) return 4;
  let at = field.indexOf(q);
  if (at < 0) return 0;
  if (at === 0) return 3;
  let inside = false;
  while (at >= 0) {
    if (field.charCodeAt(at - 1) === 32) return 2;
    inside = true;
    at = field.indexOf(q, at + 1);
  }
  return inside && q.length >= 2 ? 1 : 0;
}

// What a match in each field (title, artist, album) is worth less than the same in the title: an
// artist's exact name ranks over a title's prefix, an album's only under it, so searching "help"
// lists "Helpless" before every song on the album "Help!".
const FIELD = [0, 7, 11];

// fields: folded strings, the most important first. 0 when it doesn't match.
export function score(fields, q, words) {
  let best = 0;
  for (let k = 0; k < fields.length; k++) {
    const l = level(fields[k], q);
    if (l) best = Math.max(best, Math.max(1, l * 10 - FIELD[k]));
  }
  if (best || words.length < 2) return best;
  // Each word somewhere, at a word's start (or inside one, three letters or more).
  let sum = 0;
  for (const w of words) {
    let wb = 0;
    for (let k = 0; k < fields.length; k++) {
      const l = level(fields[k], w);
      if (l >= 2 || (l === 1 && w.length >= 3)) wb = Math.max(wb, (l >= 2 ? 2 : 1) * 3 + (3 - k));
    }
    if (!wb) return 0;
    sum += wb;
  }
  return 10 + Math.min(9.9, sum / words.length); // between a word-start phrase (2x) and inside (1x)
}

// The index: folded fields per item, and one string of them all to skip the most at once.
export function buildIndex(library) {
  const albums = library.albums || [];
  const songs = (library.tracks || []).map((t) => {
    const f = [fold(t.t), fold(t.a), fold(albums[t.al]?.title)];
    return { f, all: f.join('\u0001') };
  });
  const albumIdx = albums.map((a) => {
    const f = [fold(a.title), fold(a.artist)];
    return { f, all: f.join('\u0001') };
  });
  const artists = (library.artists || []).map((a) => {
    const f = [fold(a.name)];
    return { f, all: f[0] };
  });
  return { songs, albums: albumIdx, artists };
}

function rank(items, q, words, limit) {
  const hits = [];
  outer: for (let i = 0; i < items.length; i++) {
    const it = items[i];
    for (const w of words) if (!it.all.includes(w)) continue outer;
    const s = score(it.f, q, words);
    if (s) hits.push({ i, s, len: it.f[0].length });
  }
  hits.sort((a, b) => b.s - a.s || a.len - b.len || a.i - b.i);
  return { total: hits.length, items: hits.slice(0, limit) };
}

// { q, songs, albums, artists, top }: each list { total, items: [{ i, s }] } with i an index into
// the library's own array; top is { kind, i, s } or null.
export function search(index, query, limits = {}) {
  const q = fold(query);
  const empty = { total: 0, items: [] };
  if (!q) return { q, songs: empty, albums: empty, artists: empty, top: null };
  const words = q.split(' ');
  const songs = rank(index.songs, q, words, limits.songs ?? 50);
  const albums = rank(index.albums, q, words, limits.albums ?? 24);
  const artists = rank(index.artists, q, words, limits.artists ?? 12);
  let top = null;
  for (const [kind, list] of [['artist', artists], ['album', albums], ['song', songs]]) {
    const first = list.items[0];
    if (first && (!top || first.s > top.s)) top = { kind, i: first.i, s: first.s };
  }
  return { q, songs, albums, artists, top };
}

// Where the query's words fall in the original text: [[start, end], …], sorted, merged. A word's
// match at the start of a word is preferred to one inside a word.
export function highlight(text, query) {
  const words = fold(query).split(' ').filter(Boolean);
  if (!words.length || !text) return [];
  let folded = '';
  const from = []; // folded index → original index
  const chars = [...String(text)];
  let o = 0;
  let lastSpace = true;
  for (const c of chars) {
    const f = foldChar(c);
    if (f === ' ') {
      if (!lastSpace) { folded += ' '; from.push(o); lastSpace = true; }
    } else {
      for (const x of f) { folded += x; from.push(o); }
      if (f) lastSpace = false;
    }
    o += c.length;
  }
  from.push(o);
  const ranges = [];
  for (const w of words) {
    let at = folded.indexOf(w);
    let pick = -1;
    while (at >= 0) {
      if (at === 0 || folded[at - 1] === ' ') { pick = at; break; }
      if (pick < 0) pick = at;
      at = folded.indexOf(w, at + 1);
    }
    if (pick < 0) continue;
    const end = pick + w.length;
    // The original's end: just past the last character that made the match.
    const startO = from[pick];
    let endO = from[end - 1];
    endO += String(text).codePointAt(endO) > 0xffff ? 2 : 1;
    ranges.push([startO, endO]);
  }
  ranges.sort((a, b) => a[0] - b[0]);
  const merged = [];
  for (const r of ranges) {
    const last = merged[merged.length - 1];
    if (last && r[0] <= last[1]) last[1] = Math.max(last[1], r[1]);
    else merged.push([...r]);
  }
  return merged;
}

// A name's key for sorting and the letter index: folded, a leading "the " off.
export function sortKey(text) {
  const f = fold(text);
  return f.startsWith('the ') ? f.slice(4) : f;
}

// The letter a sort key files under: A–Z, else '#'.
export function letterOf(key) {
  const c = key.charAt(0);
  return c >= 'a' && c <= 'z' ? c.toUpperCase() : '#';
}
