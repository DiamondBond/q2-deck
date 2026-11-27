// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseHeader, FrameReader, rgb565ToRgba, angleOf, WheelTracker, toScreen, ScrollTicks, KIND, HEADER } from '../web/js/screen-core.js';

function frame({ kind = 2, flags = 1, x = 0, y = 0, w = 0, h = 0, payload = new Uint8Array(0) }) {
  const out = new Uint8Array(HEADER + payload.length);
  const v = new DataView(out.buffer);
  out.set([0x51, 0x32, 0x53, 0x43]); // "Q2SC"
  v.setUint8(4, kind);
  v.setUint8(5, flags);
  v.setUint16(8, x, true);
  v.setUint16(10, y, true);
  v.setUint16(12, w, true);
  v.setUint16(14, h, true);
  v.setUint32(16, payload.length, true);
  out.set(payload, HEADER);
  return out;
}

test('header', () => {
  const f = frame({ kind: 1, x: 0, y: 0, w: 375, h: 320, payload: new Uint8Array(7) });
  assert.equal(HEADER, 20);
  assert.deepEqual(parseHeader(new DataView(f.buffer)), { kind: 1, flags: 1, x: 0, y: 0, w: 375, h: 320, len: 7 });
  assert.equal(parseHeader(new DataView(new Uint8Array(20).buffer)), null);
});

test('frames cut from chunks however they split', () => {
  const a = frame({ kind: 2, flags: 0, x: 3, y: 4, w: 2, h: 1, payload: Uint8Array.from([1, 2, 3, 4]) });
  const b = frame({ kind: KIND.ALIVE });
  const c = frame({ kind: 2, w: 9, h: 9, payload: Uint8Array.from([9, 8, 7]) });
  const d = frame({ kind: KIND.OFF });
  const all = new Uint8Array([...a, ...b, ...c, ...d]);
  for (const size of [1, 3, 7, 19, 20, 21, 100]) {
    const r = new FrameReader();
    const got = [];
    for (let i = 0; i < all.length; i += size) got.push(...r.push(all.slice(i, i + size)));
    assert.deepEqual(got.map((f) => f.kind), [2, 4, 2, 3], `chunks of ${size}`);
    assert.deepEqual([...got[0].payload], [1, 2, 3, 4]);
    assert.equal(got[0].x, 3);
    assert.deepEqual([...got[2].payload], [9, 8, 7]);
    assert.equal(r.buf.length, 0);
  }
});

test('a stream out of step throws', () => {
  assert.throws(() => new FrameReader().push(new Uint8Array(20).fill(7)));
});

test('a real deflate-raw payload inflates to the rectangle', async () => {
  const { deflateRawSync } = await import('node:zlib');
  const raw = Uint8Array.from([0xff, 0xff, 0x1f, 0x00]); // white, blue
  const f = frame({ kind: 2, w: 2, h: 1, payload: new Uint8Array(deflateRawSync(raw)) });
  const [got] = new FrameReader().push(f);
  const stream = new Blob([got.payload]).stream().pipeThrough(new DecompressionStream('deflate-raw'));
  const px = new Uint8Array(await new Response(stream).arrayBuffer());
  const rgba = new Uint8ClampedArray(8);
  rgb565ToRgba(px, rgba);
  assert.deepEqual([...rgba], [255, 255, 255, 255, 0, 0, 255, 255]);
});

test('RGB565 to RGBA', () => {
  // white, black, pure red, pure green, pure blue (little-endian u16s)
  const src = Uint8Array.from([0xff, 0xff, 0x00, 0x00, 0x00, 0xf8, 0xe0, 0x07, 0x1f, 0x00]);
  const dst = new Uint8ClampedArray(20);
  assert.equal(rgb565ToRgba(src, dst), 5);
  assert.deepEqual([...dst], [255, 255, 255, 255, 0, 0, 0, 255, 255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 255]);
});

test('angles: clockwise from the top', () => {
  assert.equal(Math.round(angleOf(0, -1)), 0);
  assert.equal(Math.round(angleOf(1, 0)), 90);
  assert.equal(Math.round(angleOf(0, 1)), 180);
  assert.equal(Math.round(angleOf(-1, 0)), 270);
});

test('wheel: a full turn is perTurn ticks, either way, across 0°', () => {
  const w = new WheelTracker(28);
  w.start(350);
  let sum = 0;
  for (let a = 350; a <= 350 + 360; a += 5) sum += w.move(a % 360);
  assert.equal(sum, 28);
  w.start(10);
  sum = 0;
  for (let a = 10; a >= 10 - 360; a -= 7) sum += w.move((a + 360) % 360);
  assert.ok(sum <= -27 && sum >= -28, String(sum));
  // A jitter back and forth under a step sends nothing.
  w.start(100);
  assert.equal(w.move(105) + w.move(98) + w.move(104), 0);
});

test('screen points held to the screen', () => {
  const rect = { left: 10, top: 20, width: 750, height: 640 };
  assert.deepEqual(toScreen(10, 20, rect), { x: 0, y: 0 });
  assert.deepEqual(toScreen(760, 660, rect), { x: 374, y: 319 });
  assert.deepEqual(toScreen(385, 340, rect), { x: 187, y: 160 });
  assert.deepEqual(toScreen(-50, 9999, rect), { x: 0, y: 319 });
});

test('scroll deltas into ticks', () => {
  const s = new ScrollTicks(50);
  assert.equal(s.add(30), 0);
  assert.equal(s.add(30), 1);
  assert.equal(s.add(-120), -2);
  assert.equal(s.add(1, 1) + s.add(1, 1) + s.add(1, 1), 0); // three lines: 50 px less the -10 left
  assert.equal(s.add(1, 1), 1);
});
