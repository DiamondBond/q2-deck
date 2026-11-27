// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { InputQueue, HeldKeys } from '../web/js/screen-input.js';

function fake(delay = 5) {
  const sent = [];
  const send = (op, fields) => new Promise((r) => {
    sent.push({ op, ...fields });
    setTimeout(() => r({ ok: true }), delay);
  });
  return { sent, send };
}

test('one at a time, in order: a key\'s down before its up', async () => {
  const { sent, send } = fake();
  const q = new InputQueue(send);
  q.key('play', 'down');
  q.key('play', 'up');
  q.key('return', 'down');
  q.key('return', 'up');
  await q.idle;
  assert.deepEqual(sent.map((s) => `${s.name} ${s.action}`), ['play down', 'play up', 'return down', 'return up']);
});

test('waiting ticks add up, to ±50; waiting moves keep the latest', async () => {
  const { sent, send } = fake();
  const q = new InputQueue(send);
  q.key('centre', 'down'); // in flight
  q.wheel(3);
  q.wheel(4);
  q.wheel(-2);
  q.touch('d', 1, 1);
  q.touch('m', 2, 2);
  q.touch('m', 3, 3);
  q.touch('u', 3, 3);
  q.wheel(40);
  q.wheel(20);
  await q.idle;
  assert.deepEqual(sent.slice(1).map((s) => (s.op === 'wheel' ? `w${s.ticks}` : `${s.phase}${s.x}`)), ['w5', 'd1', 'm3', 'u3', 'w40', 'w20']);
});

test('a refusal is reported and the queue goes on', async () => {
  const errors = [];
  const q = new InputQueue(async (op) => (op === 'wake' ? { ok: false, error: 'Update Q2 Pod' } : { ok: true }), (e) => errors.push(e));
  q.wake();
  q.key('next');
  await q.idle;
  assert.deepEqual(errors, ['Update Q2 Pod']);
});

test('held keys: down once, up once, all released when the hold is lost', async () => {
  const { sent, send } = fake(1);
  const q = new InputQueue(send);
  const k = new HeldKeys(q);
  assert.equal(k.down('return'), true);
  assert.equal(k.down('return'), false); // a key's auto-repeat
  k.down('play');
  assert.equal(k.up('return'), true);
  assert.equal(k.up('return'), false);
  k.releaseAll();
  k.releaseAll();
  await q.idle;
  assert.deepEqual(sent.map((s) => `${s.name} ${s.action}`), ['return down', 'play down', 'return up', 'play up']);
});
