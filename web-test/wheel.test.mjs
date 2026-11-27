// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { WheelMath, ScrollAccumulator } from '../web/js/wheel-math.js';

const R = 100;
const pt = (deg, r = R) => [r * Math.cos((deg * Math.PI) / 180), r * Math.sin((deg * Math.PI) / 180)];

// A finger going from `from` to `to` degrees in steps of `by`: the ticks, summed.
function sweep(w, from, to, by, { start = true } = {}) {
  if (start) w.start(...pt(from));
  let sum = 0;
  const dir = Math.sign(to - from);
  for (let a = from + by * dir; dir > 0 ? a <= to : a >= to; a += by * dir) sum += w.move(...pt(a));
  return sum + w.end(); // lifted: the smoothing's tail
}

test('a full turn is perTurn ticks, either way, across the ±180° wrap', () => {
  assert.equal(sweep(new WheelMath({ perTurn: 20 }), 170, 170 + 360, 3), 20);
  assert.equal(sweep(new WheelMath({ perTurn: 20 }), -170, -170 - 360, 3), -20);
  assert.equal(sweep(new WheelMath({ perTurn: 20 }), 0, 720, 4), 40);
});

test('slow and fast turns give the same count: no drift', () => {
  assert.equal(sweep(new WheelMath(), 0, 360, 0.5), 20);
  assert.equal(sweep(new WheelMath(), 0, 360, 30), 20);
  assert.equal(sweep(new WheelMath({ perTurn: 24 }), 10, 100, 1), 6); // 90° of 15° steps
});

test('a tap, or a move under startPx, never turns', () => {
  const w = new WheelMath({ startPx: 8 });
  w.start(...pt(0));
  assert.equal(w.move(...pt(2)), 0); // ~3.5 px
  assert.equal(w.started, false);
  assert.equal(w.move(...pt(0)), 0);
  w.end();
  assert.equal(w.move(...pt(90)), 0); // after end, nothing
});

test('the dead zone: through the middle no turn, and no jump on the way out', () => {
  const w = new WheelMath({ deadZone: 40 });
  w.start(...pt(0));
  let sum = 0;
  for (let a = 3; a <= 30; a += 3) sum += w.move(...pt(a));
  const before = sum;
  // Straight through the centre to the opposite side.
  for (let r = R; r >= -R; r -= 10) sum += w.move(...pt(30, r));
  assert.equal(sum - before <= 1, true, 'no ticks for crossing the middle (beyond smoothing\'s tail)');
  const after = sum;
  for (let i = 0; i < 5; i++) sum += w.move(...pt(210));
  assert.equal(sum, after, 'coming out of the dead zone doesn\'t jump');
});

test('jitter on a step\'s edge doesn\'t tick back and forth', () => {
  const w = new WheelMath({ perTurn: 20, alpha: 1 });
  w.start(...pt(0));
  let ticks = [];
  for (let a = 1; a <= 18; a++) ticks.push(w.move(...pt(a))); // to one step (18°)
  assert.equal(ticks.reduce((a, b) => a + b), 1);
  ticks = [];
  for (let i = 0; i < 20; i++) ticks.push(w.move(...pt(i % 2 ? 22 : 13))); // ±5° about the edge
  assert.deepEqual(ticks.filter(Boolean), []);
});

test('reversing needs 30% of a step more, then counts whole steps back', () => {
  const w = new WheelMath({ perTurn: 20, alpha: 1, hysteresis: 0.3 });
  w.start(...pt(0));
  let sum = 0;
  for (let a = 2; a <= 72; a += 2) sum += w.move(...pt(a)); // 4 steps
  assert.equal(sum, 4);
  let back = 0;
  for (let a = 70; a >= 50; a -= 2) back += w.move(...pt(a)); // back 22°: 1.2 steps, under 1.3
  assert.equal(back, 0);
  for (let a = 48; a >= 44; a -= 2) back += w.move(...pt(a)); // back 28°: past 1.3
  assert.equal(back, -1);
  for (let a = 42; a >= -10; a -= 2) back += w.move(...pt(a)); // on back to -10°
  assert.equal(sum + back, -1 + 1, `ended at ${sum + back}`);
});

test('scroll: a trackpad\'s small deltas add up; lines and pages made pixels; capped a frame', () => {
  const s = new ScrollAccumulator({ per: 40, cap: 4 });
  for (let i = 0; i < 9; i++) s.add(4);
  assert.equal(s.take(), 0);
  s.add(4);
  assert.equal(s.take(), 1);
  s.add(-3, 1); // three lines: 48 px
  assert.equal(s.take(), -1);
  s.add(5000);
  assert.equal(s.take(), 4);
  assert.equal(s.take(), 4);
  assert.equal(s.take(), 0); // the fling wasn't saved up
});
