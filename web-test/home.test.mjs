// node --test web-test/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeOf, shouldMove, moveTarget, moveTo, signInAt, deviceOf, isPhone, addSteps, runs, HOTSPOT_SHORTCUT, runShortcut, NEW_SHORTCUT, hotspotSteps, q2HotspotSteps } from '../web/js/home-core.js';

test('placeOf: Wi-Fi addresses, .local, tailnets', () => {
  for (const h of ['192.168.1.50', '10.0.0.7', '172.16.4.2', '172.31.255.1', '169.254.3.3']) assert.equal(placeOf(h), 'lan', h);
  for (const h of ['q2deck.local', 'Q2DECK.LOCAL', 'q2deck-2.local.']) assert.equal(placeOf(h), 'local', h);
  for (const h of ['100.101.102.103', '100.64.0.1', 'q2-pod.tail1234.ts.net']) assert.equal(placeOf(h), 'tailnet', h);
  for (const h of ['localhost', '127.0.0.1']) assert.equal(placeOf(h), 'localhost', h);
  for (const h of ['q2-pod', 'Q2-POD-1', 'den']) assert.equal(placeOf(h), 'tailnet', h); // MagicDNS's short names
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

test('signInAt: the key from Deck’s address, at another origin', () => {
  assert.equal(signInAt('http://q2-pod:8030', 'http://100.101.102.103:8030/?k=ABC234'), 'http://q2-pod:8030/?k=ABC234');
  assert.equal(signInAt('http://q2-pod:8030', 'http://q2deck.local:8030/'), null);
  assert.equal(signInAt('http://q2-pod:8030', 'not a url'), null);
});

test('moveTo: the page kept', () => {
  assert.equal(moveTo('http://q2deck.local:8030/?k=K', '#/album/77aa'), 'http://q2deck.local:8030/?k=K#/album/77aa');
  assert.equal(moveTo('http://q2deck.local:8030/?k=K', ''), 'http://q2deck.local:8030/?k=K');
  assert.equal(moveTo('http://q2deck.local:8030/?k=K', '#'), 'http://q2deck.local:8030/?k=K');
  assert.equal(moveTo(null, '#/x'), null);
});

test('deviceOf: phones and browsers', () => {
  const ua = {
    iphone: 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1',
    ipadDesktop: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Safari/605.1.15',
    chromeIOS: 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/142.0.0.0 Mobile/15E148 Safari/604.1',
    pixel: 'Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Mobile Safari/537.36',
    samsung: 'Mozilla/5.0 (Linux; Android 15; SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130.0.0.0 Mobile Safari/537.36',
    firefoxAndroid: 'Mozilla/5.0 (Android 15; Mobile; rv:145.0) Gecko/145.0 Firefox/145.0',
    mac: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Safari/605.1.15',
    chromeWin: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36',
    edge: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36 Edg/142.0.0.0',
    firefoxMac: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 15.1; rv:145.0) Gecko/20100101 Firefox/145.0',
  };
  assert.equal(deviceOf(ua.iphone, 5), 'iphone');
  assert.equal(deviceOf(ua.ipadDesktop, 5), 'iphone'); // iPadOS says Mac, but has touch
  assert.equal(deviceOf(ua.chromeIOS, 5), 'ios-other');
  assert.equal(deviceOf(ua.pixel, 5), 'android-chrome');
  assert.equal(deviceOf(ua.samsung, 5), 'android-samsung');
  assert.equal(deviceOf(ua.firefoxAndroid, 5), 'android-firefox');
  assert.equal(deviceOf(ua.mac, 0), 'mac-safari');
  assert.equal(deviceOf(ua.chromeWin, 0), 'desktop-chromium');
  assert.equal(deviceOf(ua.edge, 0), 'desktop-chromium');
  assert.equal(deviceOf(ua.firefoxMac, 0), 'desktop-firefox');
  assert.equal(deviceOf('', 0), 'other');
  assert.ok(isPhone('iphone') && isPhone('ios-other') && isPhone('android-samsung'));
  assert.ok(!isPhone('mac-safari') && !isPhone('desktop-chromium') && !isPhone('other'));
});

test('addSteps: each phone its steps, the last one the Add', () => {
  for (const d of ['iphone', 'ios-other', 'android-chrome', 'android-samsung', 'android-firefox', 'android-other']) {
    const steps = addSteps(d);
    assert.equal(steps.length, 3, d);
    assert.match(steps.at(-1).text, /\*\*Add\*\*/, d);
    assert.ok(steps.every((s) => s.icon && s.text), d);
  }
  assert.match(addSteps('iphone')[0].text, /⋯/); // iOS 26's Compact tabs hide Share behind ⋯
  assert.match(addSteps('iphone')[1].text, /Add to Home Screen/);
  assert.match(addSteps('android-chrome')[0].text, /⋮/);
  assert.match(addSteps('mac-safari')[0].text, /Add to Dock/);
  assert.deepEqual(addSteps('other'), []);
});

test('runs: **bold** words', () => {
  assert.deepEqual(runs('Tap **⋮** at the top right'), [['Tap ', false], ['⋮', true], [' at the top right', false]]);
  assert.deepEqual(runs('**Add**'), [['Add', true]]);
  assert.deepEqual(runs('plain'), [['plain', false]]);
});

test('moveTarget: Tailscale when preferred and reached, else the .local name from a Wi-Fi address', () => {
  const base = { place: 'lan', standalone: false, tried: false, prefer: 'wifi', tailnetOk: false, localOk: true };
  assert.equal(moveTarget(base), 'local');
  assert.equal(moveTarget({ ...base, prefer: 'tailnet', tailnetOk: true }), 'tailnet');
  assert.equal(moveTarget({ ...base, prefer: 'tailnet', tailnetOk: false }), 'local'); // Tailscale off on this phone
  assert.equal(moveTarget({ ...base, place: 'local', prefer: 'tailnet', tailnetOk: true }), 'tailnet');
  assert.equal(moveTarget({ ...base, place: 'local' }), null);
  assert.equal(moveTarget({ ...base, place: 'tailnet', prefer: 'tailnet', tailnetOk: true }), null); // there already
  assert.equal(moveTarget({ ...base, prefer: 'wifi', tailnetOk: true, localOk: false }), null); // reached, not preferred
  assert.equal(moveTarget({ ...base, standalone: true, prefer: 'tailnet', tailnetOk: true }), null);
  assert.equal(moveTarget({ ...base, tried: true }), null);
});

test('the hotspot button: its shortcut, run by name; the steps to make it; what the Q2 needs', () => {
  assert.equal(HOTSPOT_SHORTCUT, 'Deck Hotspot');
  assert.equal(runShortcut(HOTSPOT_SHORTCUT), 'shortcuts://run-shortcut?name=Deck%20Hotspot');
  assert.equal(NEW_SHORTCUT, 'shortcuts://create-shortcut');
  const steps = hotspotSteps();
  assert.equal(steps.length, 4);
  assert.match(steps[1].text, /\*\*Set Personal Hotspot\*\*/);
  assert.match(steps[2].text, /\*\*Deck Hotspot\*\*/);
  assert.equal(q2HotspotSteps(false).length, 1); // Smart Wi-Fi off: only join it once
  assert.match(q2HotspotSteps(true)[1].text, /Turn off \*\*Smart Wi-Fi\*\*/);
  assert.equal(q2HotspotSteps(true)[1].icon, 'warn');
  assert.match(q2HotspotSteps(null)[1].text, /Keep \*\*Smart Wi-Fi\*\* off/);
});
