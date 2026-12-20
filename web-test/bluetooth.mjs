// node web-test/bluetooth.mjs against the simulator on localhost. Only the radio is a stand-in.
// Reload offline before choosing a Q2, then try both Web Bluetooth write methods.
import assert from 'node:assert/strict';
import { chromium, executablePath } from './pw.mjs';

const url = new URL('/bluetooth/', process.env.DECK_URL || 'http://localhost:8030').href;
const browser = await chromium.launch({ executablePath });
try {
  for (const legacy of [false, true]) {
    const page = await browser.newPage({ viewport: { width: legacy ? 320 : 390, height: 760 },
      colorScheme: legacy ? 'dark' : 'light', isMobile: true, hasTouch: true });
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    await page.addInitScript((legacy) => {
      const service = '036b6fd3-0010-489c-bbd8-59fd63bd101a';
      const control = '036b6fd3-0011-489c-bbd8-59fd63bd101a';
      const state = { ready: true, title: 'Last Train', artist: 'Paper Moons', album: 'Night Trains',
        volume: 18, max: 60, status: 'playing', posMs: 12000, lenMs: 186000, repeat: 2, output: 'jack' };
      window.writes = [];
      const device = window.q2 = new EventTarget();
      device.name = 'Deck AB12';
      const characteristic = {
        async [legacy ? 'writeValue' : 'writeValueWithResponse'](bytes) {
          const line = new TextDecoder().decode(bytes);
          writes.push(line);
          if (line.startsWith('code ') && line !== 'code 001234') throw Error('wrong code');
          if (line === 'toggle') state.status = 'paused';
          if (line === 'next') state.title = '<img onerror=alert(1)>';
          if (line === 'heart 1') state.heart = true;
        },
        async readValue() {
          return new DataView(new TextEncoder().encode(JSON.stringify(state)).buffer);
        },
      };
      device.gatt = {
        async connect() { this.connected = true; return this; },
        disconnect() { this.connected = false; device.dispatchEvent(new Event('gattserverdisconnected')); },
        async getPrimaryService(id) { if (id === service) return this; },
        async getCharacteristic(id) { if (id === control) return characteristic; },
      };
      Object.defineProperty(navigator, 'bluetooth', { value: {
        async requestDevice({ filters }) {
          if (navigator.userActivation.isActive && filters[0].services[0] === service) return device;
          throw Error('chooser');
        },
      } });
    }, legacy);
    await page.goto(url);
    await page.waitForFunction(() => document.querySelector('#offline').textContent.includes('Ready offline'));
    await page.context().setOffline(true);
    await page.reload();
    await page.click('#choose');
    const submit = async (code) => {
      await page.fill('#code', code);
      await page.click('#pair button');
    };
    await submit('111111');
    await page.waitForSelector('#notice:visible');
    await submit('001234');
    await page.waitForSelector('#player:visible');
    assert.equal(await page.textContent('#title'), 'Last Train');
    assert.equal(await page.getAttribute('#volume', 'max'), '60');
    assert.equal(await page.getAttribute('#toggle', 'aria-label'), 'Pause');
    assert.ok(await page.evaluate(() => document.body.scrollWidth <= innerWidth));
    await page.click('#toggle');
    await page.click('#prev');
    await page.click('#next');
    assert.equal(await page.getAttribute('#toggle', 'aria-label'), 'Play');
    assert.equal(await page.locator('#title img').count(), 0);
    await page.fill('#volume', '27');
    await page.fill('#seek', '65000');
    await page.selectOption('#shuffle', { index: 1 });
    await page.selectOption('#repeat', { index: 3 });
    await page.click('#heart');
    await page.waitForSelector('#heart[aria-pressed=true]');
    await page.click('#disconnect');
    await page.waitForSelector('#choose:visible');
    assert.deepEqual(await page.evaluate(() => writes), ['code 111111', 'code 001234',
      'toggle', 'prev', 'next', 'volume 27', 'seek 65000', 'shuffle 1', 'repeat 3', 'heart 1', 'bye']);
    await page.click('#choose');
    await submit('001234');
    await page.waitForSelector('#player:visible');
    await page.evaluate(() => q2.gatt.disconnect());
    await page.waitForSelector('#choose:visible');
    assert.equal(await page.inputValue('#code'), '');
    assert.deepEqual(errors, []);
    await page.context().close();
    console.log('ok   Bluetooth offline, pairing, playback and disconnect' + (legacy ? ' (legacy write)' : ''));
  }
  const page = await browser.newPage();
  await page.addInitScript(() => Object.defineProperty(navigator, 'bluetooth', { value: undefined }));
  await page.goto(url);
  assert.ok(await page.isHidden('#choose'));
  assert.match(await page.textContent('#instructions'), /Bluefy/);
} finally {
  await browser.close();
}
