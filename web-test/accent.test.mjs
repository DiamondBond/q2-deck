// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { scheme, accentVars, accentName, isNeutral, parseAccent, MONO, SURFACES } from '../web/js/accent-core.js';
import { contrast, hexToRgb } from '../web/js/color-core.js';

const Q2 = {
  Crimson: '#e8123f', Tidal: '#13838d', Champagne: '#8c732c', Cobalt: '#2a6ad8',
  Tangerine: '#c45400', Plum: '#903868', Green: '#647f34',
};
const c = (a, b) => contrast(hexToRgb(a), hexToRgb(b));

for (const [name, hex] of Object.entries(Q2)) {
  for (const theme of ['light', 'dark']) {
    test(`${name} in ${theme}: text 4.5:1, icons 3:1 on every surface; its fill's text 4.5:1`, () => {
      const s = scheme(hex, theme);
      for (const surface of SURFACES[theme]) {
        assert.ok(c(s.accent, surface) >= 4.5, `accent ${s.accent} on ${surface}: ${c(s.accent, surface).toFixed(2)}`);
        assert.ok(c(s.brand, surface) >= 3, `brand ${s.brand} on ${surface}: ${c(s.brand, surface).toFixed(2)}`);
      }
      assert.ok(c(s.fill, s.on) >= 4.5, `${s.on} on ${s.fill}`);
      assert.equal(s.on, '#ffffff'); // the Q2's accents are deep enough for white text
      assert.ok(c(s.accent, s.soft) >= 4.5, `accent on its selected row: ${c(s.accent, s.soft).toFixed(2)}`);
      assert.notEqual(s.soft, s.brand);
    });
  }
  test(`${name}: named`, () => assert.equal(accentName(hex), name));
}

test('the colour is kept where it already reads', () => {
  // Cobalt's text in light needs no change; its fill keeps white text as it is.
  assert.equal(scheme('#2a6ad8', 'light').fill, '#2a6ad8');
  assert.equal(scheme('#2a6ad8', 'light').on, '#ffffff');
});

test('no accent, a grey, or nonsense: black and white', () => {
  for (const value of [null, undefined, '', '#424242', '#d8d8d8', '#808585', 'blue', 42]) {
    assert.deepEqual(scheme(value, 'light'), MONO.light, String(value));
    assert.deepEqual(scheme(value, 'dark'), MONO.dark, String(value));
  }
  assert.equal(MONO.dark.accent, '#f2f2f2');
  assert.equal(MONO.dark.on, '#000000');
  assert.equal(MONO.light.accent, '#111111');
  assert.equal(MONO.light.on, '#ffffff');
  for (const theme of ['light', 'dark']) {
    for (const surface of SURFACES[theme]) assert.ok(c(MONO[theme].accent, surface) >= 4.5, `${theme} ${surface}`);
    assert.ok(c(MONO[theme].soft, MONO[theme].accent) >= 4.5, `selected row text on ${theme}`);
  }
});

test('greys and names', () => {
  assert.equal(isNeutral([66, 66, 66]), true);
  assert.equal(isNeutral([66, 80, 66]), false);
  assert.equal(accentName('#424242'), 'Graphite');
  assert.equal(accentName('#d8d8d8'), 'Graphite');
  assert.equal(accentName('#e8133f'), 'Crimson'); // near enough
  assert.equal(accentName('#447cdd'), 'Cobalt'); // the simulator's
  assert.equal(accentName('#11aa11'), null); // not one of the Q2's
  assert.equal(accentName(null), null);
  assert.deepEqual(parseAccent('2A6AD8'), [42, 106, 216]);
  assert.equal(parseAccent('#12345'), null);
});

test('variables for both themes', () => {
  const v = accentVars('#e8123f');
  assert.deepEqual(Object.keys(v), ['light', 'dark']);
  assert.deepEqual(Object.keys(v.dark), ['--brand', '--accent', '--accent-fill', '--on-accent', '--accent-soft']);
  assert.equal(accentVars(null).light['--accent'], '#111111');
});
