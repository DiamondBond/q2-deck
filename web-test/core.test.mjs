// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fold, level, buildIndex, search, highlight, sortKey, letterOf } from '../web/js/search-core.js';
import { reduce, view, settle, position, queueParts } from '../web/js/state-core.js';
import { lineAt, tidy } from '../web/js/lyrics-core.js';
import { pickColor, backdrop, inkOn, contrast, hexToRgb, rgbToHex, rgbToHsl, hslToRgb } from '../web/js/color-core.js';
import { clock, remaining, duration, count, initials, hue, quality } from '../web/js/format.js';

test('fold: case, accents, apostrophes, punctuation', () => {
  assert.equal(fold('Björk'), 'bjork');
  assert.equal(fold('  Sigur Rós — Ágætis  byrjun '), 'sigur ros agaetis byrjun');
  assert.equal(fold("Don't Stop Me Now"), 'dont stop me now');
  assert.equal(fold('Straße'), 'strasse');
  assert.equal(fold('Motörhead'), 'motorhead');
  assert.equal(fold('AC/DC'), 'ac dc');
  assert.equal(fold('Ｆｕｌｌ'), 'full');
  assert.equal(fold(null), '');
});

test('level: exact, prefix, word start, inside', () => {
  assert.equal(level('help', 'help'), 4);
  assert.equal(level('help me', 'help'), 3);
  assert.equal(level('the help', 'help'), 2);
  assert.equal(level('whelp', 'he'), 1);
  assert.equal(level('whelp', 'h'), 0); // one letter inside a word isn't a match
  assert.equal(level('abc', 'x'), 0);
});

const lib = {
  artists: [{ id: 'a1', name: 'The Beatles' }, { id: 'a2', name: 'Help Yourself' }, { id: 'a3', name: 'Björk' }],
  albums: [
    { id: 'b1', title: 'Help!', artist: 'The Beatles', artistId: 'a1' },
    { id: 'b2', title: 'Abbey Road', artist: 'The Beatles', artistId: 'a1' },
    { id: 'b3', title: 'Debut', artist: 'Björk', artistId: 'a3' },
    { id: 'b4', title: 'Strange Affair', artist: 'Help Yourself', artistId: 'a2' },
  ],
  tracks: [
    { id: 't1', t: 'Help!', a: 'The Beatles', al: 0 },
    { id: 't2', t: 'Yesterday', a: 'The Beatles', al: 0 },
    { id: 't3', t: 'Come Together', a: 'The Beatles', al: 1 },
    { id: 't4', t: 'Human Behaviour', a: 'Björk', al: 2 },
    { id: 't5', t: 'Helpless', a: 'Someone', al: 3 },
    { id: 't6', t: 'Whelping', a: 'Someone', al: 3 },
    { id: 't7', t: 'Cry for Help', a: 'Someone', al: 3 },
  ],
};
const index = buildIndex(lib);

test('search: exact beats prefix beats word start beats inside', () => {
  const r = search(index, 'help');
  const ids = r.songs.items.map((h) => lib.tracks[h.i].id);
  assert.deepEqual(ids, ['t1', 't5', 't2', 't7', 't6']); // t2 by its album, "Help!"
});

test('search: title beats artist beats album at the same kind of match', () => {
  const r = search(index, 'beatles');
  // Every Beatles song matches its artist at a word start; nothing matches a title.
  assert.equal(r.songs.total, 3);
  const r2 = search(index, 'debut');
  assert.equal(r2.songs.items[0].i, 3); // by its album only
  assert.equal(r2.albums.items[0].i, 2);
});

test('search: accents and case', () => {
  assert.equal(search(index, 'BJORK').artists.items[0].i, 2);
  assert.equal(search(index, 'björk').songs.total, 1);
});

test('search: words across fields', () => {
  const r = search(index, 'abbey beatles');
  assert.equal(r.albums.items[0].i, 1);
  const s = search(index, 'together beatles');
  assert.equal(lib.tracks[s.songs.items[0].i].id, 't3');
  assert.equal(search(index, 'together bjork').songs.total, 0);
});

test('search: top result prefers the better score, then artist over album over song', () => {
  assert.deepEqual(search(index, 'the beatles').top, { kind: 'artist', i: 0, s: 40 });
  assert.equal(search(index, 'help').top.kind, 'album'); // "Help!" exact as album and song: album first
  assert.equal(search(index, '').top, null);
});

test('search: limits and totals', () => {
  const r = search(index, 'h', { songs: 2 });
  assert.equal(r.songs.items.length, 2);
  assert.ok(r.songs.total >= 2);
});

test('highlight: ranges in the original text', () => {
  assert.deepEqual(highlight('Björk', 'bjo'), [[0, 3]]);
  assert.deepEqual(highlight('Cry for Help', 'help'), [[8, 12]]);
  assert.deepEqual(highlight('Whelping help', 'help'), [[9, 13]]); // a word's start first
  assert.deepEqual(highlight("Don't Stop", 'dont'), [[0, 5]]);
  assert.deepEqual(highlight('Come Together', 'tog come'), [[0, 4], [5, 8]]);
  assert.deepEqual(highlight('Straße', 'strasse'), [[0, 6]]);
  assert.deepEqual(highlight('abc', ''), []);
  assert.deepEqual(highlight('😀 Smile', 'smile'), [[3, 8]]);
});

test('sortKey and letterOf', () => {
  assert.equal(sortKey('The Beatles'), 'beatles');
  assert.equal(sortKey('Theatre'), 'theatre');
  assert.equal(letterOf(sortKey('Énigma')), 'E');
  assert.equal(letterOf(sortKey('2Pac')), '#');
  assert.equal(letterOf(''), '#');
});

test('state: state, then patches merge top-level keys and stamp the position', () => {
  let s = reduce(null, 'patch', { v: 1 }, 0);
  assert.equal(s, null);
  s = reduce(null, 'state', { v: 1, playback: { status: 'playing', posMs: 1000, lenMs: 5000 }, volume: { level: 3, max: 100 } }, 100);
  assert.equal(s.playback.at, 100);
  const s2 = reduce(s, 'patch', { v: 2, volume: { level: 4, max: 100 } }, 200);
  assert.equal(s2.volume.level, 4);
  assert.equal(s2.playback.at, 100); // untouched
  assert.equal(s2.v, 2);
  const s3 = reduce(s2, 'patch', { v: 3, playback: { status: 'paused', posMs: 1500, lenMs: 5000 } }, 300);
  assert.equal(s3.playback.at, 300);
  assert.equal(s.volume.level, 3); // never changed in place
});

test('state: position counts on while playing, held to the length', () => {
  const pb = { status: 'playing', posMs: 1000, lenMs: 5000, at: 100 };
  assert.equal(position(pb, 600), 1500);
  assert.equal(position(pb, 99999), 5000);
  assert.equal(position({ ...pb, status: 'paused' }, 600), 1000);
  assert.equal(position(null, 1), 0);
});

test('state: overlays lay over and settle', () => {
  const server = { v: 5, volume: { level: 10, max: 100 } };
  const o = {
    key: 'volume', sentAt: 0, v: null, ackAt: 0,
    apply: (s) => ({ ...s, volume: { ...s.volume, level: 50 } }),
    done: (s) => s.volume.level === 50,
  };
  assert.equal(view(server, [o]).volume.level, 50);
  assert.equal(settle([o], server, 100).length, 1); // not answered, not shown yet
  assert.equal(settle([o], { ...server, volume: { level: 50 } }, 100).length, 0);
  const answered = { ...o, v: 6, ackAt: 100 };
  assert.equal(settle([answered], { ...server, v: 6 }, 500).length, 1); // within grace
  assert.equal(settle([answered], { ...server, v: 6 }, 2000).length, 0);
  assert.equal(settle([o], server, 9000).length, 0); // never answered
});

test('queueParts: own order and upNext', () => {
  const items = [0, 1, 2, 3, 4].map((i) => ({ i }));
  const a = queueParts(items, { pos: 2, upNext: [] });
  assert.deepEqual(a.history.map((x) => x.i), [0, 1]);
  assert.equal(a.current.i, 2);
  assert.deepEqual(a.next.map((x) => x.i), [3, 4]);
  const b = queueParts(items, { pos: 2, upNext: [4, 0] });
  assert.deepEqual(b.next.map((x) => x.i), [4, 0]);
  assert.deepEqual(b.rest.map((x) => x.i), [1, 3]);
});

test('lyrics: line at a time', () => {
  const lines = [{ ms: 1000 }, { ms: 2000 }, { ms: 3000 }];
  assert.equal(lineAt(lines, 0), -1);
  assert.equal(lineAt(lines, 900), 0); // with the lead
  assert.equal(lineAt(lines, 2500), 1);
  assert.equal(lineAt(lines, 99999), 2);
  assert.equal(lineAt([], 5), -1);
});

test('lyrics: tidy', () => {
  const out = tidy({ synced: true, lines: [{ ms: 0, text: '' }, { ms: 1, text: ' a ' }, { ms: 2, text: '' }, { ms: 3, text: '' }, { ms: 4, text: 'b' }, { ms: 5, text: '' }] });
  assert.deepEqual(out.map((l) => l.text), ['a', '♪', 'b']);
  assert.deepEqual(tidy(null), []);
});

function pixels(list) {
  const data = new Uint8ClampedArray(list.length * 4);
  list.forEach((rgb, i) => data.set([...rgb, 255], i * 4));
  return data;
}

test('color: the vivid colour wins over the grey bulk', () => {
  const px = [];
  for (let i = 0; i < 80; i++) px.push([30, 30, 30]);
  for (let i = 0; i < 20; i++) px.push([200, 40, 40]);
  const c = pickColor(pixels(px));
  assert.equal(c.vivid, true);
  assert.ok(c.rgb[0] > 150 && c.rgb[1] < 80);
});

test('color: a grey picture gives its average, not vivid', () => {
  const c = pickColor(pixels([[100, 100, 100], [120, 120, 120]]));
  assert.equal(c.vivid, false);
  assert.equal(Math.round(c.rgb[0]), 110);
  assert.equal(pickColor(new Uint8ClampedArray(8)), null);
});

test('color: backdrop reads with white text; ink stands from its surface', () => {
  for (const hex of ['#ffeb3b', '#00e5ff', '#F2542D', '#111111', '#ffffff', '#3f51b5']) {
    const bg = backdrop(hexToRgb(hex));
    assert.ok(contrast(bg, [255, 255, 255]) >= 4.5, `${hex} → ${rgbToHex(bg)}`);
    assert.ok(contrast(inkOn(hexToRgb(hex), [255, 255, 255]), [255, 255, 255]) >= 3, hex);
    assert.ok(contrast(inkOn(hexToRgb(hex), [22, 22, 24]), [22, 22, 24]) >= 3, hex);
  }
  assert.deepEqual(hslToRgb(rgbToHsl([10, 200, 90])).map(Math.round), [10, 200, 90]);
});

test('format', () => {
  assert.equal(clock(61200), '1:01');
  assert.equal(clock(3725000), '1:02:05');
  assert.equal(clock(-5), '0:00');
  assert.equal(remaining(1000, 241000), '-4:00');
  assert.equal(remaining(240500, 241000), '-0:01');
  assert.equal(remaining(0, 0), '--:--');
  assert.equal(duration(2880000), '48 minutes');
  assert.equal(duration(4320000), '1 hour, 12 minutes');
  assert.equal(duration(3600000), '1 hour');
  assert.equal(duration(20000), '1 minute');
  assert.equal(count(1, 'song'), '1 song');
  assert.equal(count(12000, 'song'), `${(12000).toLocaleString()} songs`);
  assert.equal(initials('The Dark Side of the Moon'), 'DM');
  assert.equal(initials('Björk'), 'B');
  assert.equal(initials(''), '♪');
  assert.equal(hue('abc'), hue('abc'));
  assert.ok(hue('abc') >= 0 && hue('abc') < 360);
  assert.equal(quality({ codec: 'FLAC', bits: 16, sampleRate: 44100 }), 'FLAC 16/44.1');
  assert.equal(quality({ codec: 'MP3', kbps: 320 }), 'MP3 320 kbps');
});
