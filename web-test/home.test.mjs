// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeOf, shouldMove, moveTo } from '../web/js/home-core.js';

test('placeOf: Wi-Fi addresses, .local, tailnets', () => {
  for (const h of ['192.168.1.50', '10.0.0.7', '172.16.4.2', '172.31.255.1', '169.254.3.3']) assert.equal(placeOf(h), 'lan', h);
  for (const h of ['q2deck.local', 'Q2DECK.LOCAL', 'q2deck-2.local.']) assert.equal(placeOf(h), 'local', h);
  for (const h of ['100.101.102.103', '100.64.0.1', 'q2-pod.tail1234.ts.net']) assert.equal(placeOf(h), 'tailnet', h);
  for (const h of ['localhost', '127.0.0.1']) assert.equal(placeOf(h), 'localhost', h);
  for (const h of ['172.32.0.1', '100.128.0.1', '8.8.8.8', '192.168.1.256', 'example.com', '', null]) assert.equal(placeOf(h), 'other', String(h));
});

test('shouldMove: from a Wi-Fi address in a tab, once', () => {
  const base = { host: '192.168.1.50', standalone: false, local: 'q2deck.local:8030', tried: false };
  assert.equal(shouldMove(base), true);
  assert.equal(shouldMove({ ...base, standalone: true }), false); // an icon stays where it was added
  assert.equal(shouldMove({ ...base, local: null }), false); // no name answered
  assert.equal(shouldMove({ ...base, tried: true }), false); // Back from the move
  assert.equal(shouldMove({ ...base, host: 'q2deck.local' }), false);
  assert.equal(shouldMove({ ...base, host: '100.101.102.103' }), false); // a tailnet's reaches it anywhere
  assert.equal(shouldMove({ ...base, host: 'localhost' }), false);
});

test('moveTo: the page kept', () => {
  assert.equal(moveTo('http://q2deck.local:8030/?k=K', '#/album/77aa'), 'http://q2deck.local:8030/?k=K#/album/77aa');
  assert.equal(moveTo('http://q2deck.local:8030/?k=K', ''), 'http://q2deck.local:8030/?k=K');
  assert.equal(moveTo('http://q2deck.local:8030/?k=K', '#'), 'http://q2deck.local:8030/?k=K');
  assert.equal(moveTo(null, '#/x'), null);
});
