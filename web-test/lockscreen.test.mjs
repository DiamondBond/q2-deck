// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { positionFor, idleCheck, silenceWav, IDLE_MS, AWAY_MS } from '../web/js/lockscreen-core.js';

const state = (over = {}) => ({
  playback: { status: 'playing', posMs: 61200, lenMs: 241000 },
  track: { id: '9f3c', path: 'Artist/Album/03 Song.flac', title: 'Song', artist: 'Artist', albumArtist: 'AA', album: 'Album', art: '/api/art/album/77aa' },
  ...over,
});

test('positionFor: seconds, kept inside the song', () => {
  assert.deepEqual(positionFor(state(), 61200), { duration: 241, position: 61.2, playbackRate: 1 });
  assert.deepEqual(positionFor(state(), 999999), { duration: 241, position: 241, playbackRate: 1 });
  assert.deepEqual(positionFor(state(), -5), { duration: 241, position: 0, playbackRate: 1 });
  assert.equal(positionFor(state({ playback: { status: 'playing', lenMs: 0 } }), 0), null);
  assert.equal(positionFor(state({ track: null }), 0), null);
});

test('idleCheck: 15 minutes idle or a minute away ends it; playing again starts the clock over', () => {
  const t0 = 1_000_000;
  let c = idleCheck(null, state(), 'live', t0);
  assert.deepEqual(c, { since: { idle: 0, away: 0 }, stop: false });
  const paused = state({ playback: { status: 'paused', posMs: 0, lenMs: 1000 } });
  c = idleCheck(c.since, paused, 'live', t0 + 1000);
  assert.deepEqual(c, { since: { idle: t0 + 1000, away: 0 }, stop: false });
  assert.equal(idleCheck(c.since, paused, 'live', t0 + 1000 + IDLE_MS - 1).stop, false);
  assert.equal(idleCheck(c.since, paused, 'live', t0 + 1000 + IDLE_MS).stop, true);
  assert.deepEqual(idleCheck(c.since, state(), 'live', t0 + 5000), { since: { idle: 0, away: 0 }, stop: false });
  assert.equal(idleCheck(null, state({ track: null }), 'live', t0).since.idle, t0); // nothing loaded is idle
  const away = idleCheck(null, state(), 'offline', t0);
  assert.deepEqual(away.since, { idle: 0, away: t0 });
  assert.equal(idleCheck(away.since, state(), 'offline', t0 + AWAY_MS).stop, true);
  assert.equal(idleCheck(away.since, state(), 'connecting', t0 + AWAY_MS - 1).stop, false);
});

test('silenceWav: a 16-bit mono WAV, nearly silent, the same each time', () => {
  const w = silenceWav(2, 8000);
  const v = new DataView(w.buffer);
  const str = (at, n) => String.fromCharCode(...w.subarray(at, at + n));
  assert.equal(str(0, 4), 'RIFF');
  assert.equal(str(8, 4), 'WAVE');
  assert.equal(str(36, 4), 'data');
  assert.equal(v.getUint32(4, true), w.length - 8);
  assert.equal(v.getUint16(20, true), 1);
  assert.equal(v.getUint16(22, true), 1);
  assert.equal(v.getUint32(24, true), 8000);
  assert.equal(v.getUint16(34, true), 16);
  assert.equal(v.getUint32(40, true), 2 * 8000 * 2);
  let loud = 0;
  let nonzero = 0;
  for (let i = 44; i < w.length; i += 2) {
    const s = v.getInt16(i, true);
    loud = Math.max(loud, Math.abs(s));
    if (s) nonzero++;
  }
  assert.equal(loud, 1); // −90 dB at most
  assert.ok(nonzero > 0 && nonzero < 16000 / 10, `${nonzero}`);
  assert.deepEqual(silenceWav(2, 8000), w);
  assert.equal(silenceWav().length, 44 + 10 * 8000 * 2);
});
