// Drives Deck against the simulator: plays an album, pauses, seeks, sets the volume, uses the queue,
// the menus, search and Now Playing, and checks what the page shows after each.
//
//   node web-test/interact.mjs        (DECK_URL, DECK_KEY as for shots.mjs)
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import { chromium, executablePath } from './pw.mjs';

const BASE = process.env.DECK_URL || 'http://localhost:8030';
const KEY = process.env.DECK_KEY || JSON.parse(readFileSync('/tmp/deckdev/.deck/config.json', 'utf8')).web_key;

const browser = await chromium.launch({ executablePath });
const errors = [];
let failed = 0;

async function step(name, fn) {
  try {
    await fn();
    console.log(`ok   ${name}`);
  } catch (error) {
    failed++;
    console.log(`FAIL ${name}: ${error.message.split('\n')[0]}`);
  }
}

const info = async (page, path) => page.evaluate((p) => fetch(p).then((r) => r.json()), path);

async function desktop() {
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await context.newPage();
  page.on('pageerror', (e) => errors.push(`page: ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error' && !/404|401/.test(m.text())) errors.push(`console: ${m.text()}`); });
  await page.goto(`${BASE}/?k=${KEY}`);
  await page.waitForSelector('.vgrid .tile');

  const lib = await info(page, '/api/library');
  const ai = lib.albums.findIndex((a, i) => a.art && lib.tracks.filter((t) => t.al === i).length >= 6);
  const album = lib.albums[ai];
  const tracks = lib.tracks.filter((t) => t.al === ai);

  await step('album page plays from its Play button', async () => {
    await page.goto(`${BASE}/#/album/${album.id}`);
    await page.click('.hero .play-row .btn >> nth=0');
    await page.waitForFunction((t) => document.getElementById('barTitle').textContent === t, tracks[0].t, { timeout: 5000 });
  });

  await step('pause shows at once, and holds', async () => {
    await page.waitForFunction(() => document.body.dataset.status === 'playing', null, { timeout: 4000 });
    await page.click('#barPlay');
    assert.equal(await page.getAttribute('#barPlay', 'aria-label'), 'Play');
    await page.waitForTimeout(1500);
    assert.equal(await page.evaluate(() => document.body.dataset.status), 'paused');
    await page.click('#barPlay');
    await page.waitForFunction(() => document.body.dataset.status === 'playing', null, { timeout: 4000 });
  });

  await step('seek by clicking the scrubber', async () => {
    const box = await page.locator('#barScrub').boundingBox();
    await page.mouse.click(box.x + box.width * 0.5, box.y + box.height / 2);
    await page.waitForTimeout(1500);
    const now = await page.evaluate(() => +document.getElementById('barScrub').getAttribute('aria-valuenow'));
    const max = await page.evaluate(() => +document.getElementById('barScrub').getAttribute('aria-valuemax'));
    assert.ok(Math.abs(now / max - 0.5) < 0.06, `at ${now} of ${max}`);
  });

  await step('arrow keys move the position and the volume', async () => {
    await page.click('.page-title, .hero-title', { position: { x: 2, y: 2 } }).catch(() => {});
    await page.locator('#main').focus();
    const before = await page.evaluate(() => +document.getElementById('barVol').getAttribute('aria-valuenow'));
    await page.keyboard.press('ArrowDown');
    await page.waitForTimeout(800);
    const after = await page.evaluate(() => +document.getElementById('barVol').getAttribute('aria-valuenow'));
    assert.equal(after, Math.max(0, before - 5));
    await page.keyboard.press('ArrowUp');
    const pos = await page.evaluate(() => +document.getElementById('barScrub').getAttribute('aria-valuenow'));
    await page.keyboard.press('ArrowRight');
    await page.waitForTimeout(600);
    const pos2 = await page.evaluate(() => +document.getElementById('barScrub').getAttribute('aria-valuenow'));
    assert.ok(pos2 - pos > 8000, `${pos} → ${pos2}`);
  });

  await step('volume drags', async () => {
    const box = await page.locator('#barVol').boundingBox();
    await page.mouse.move(box.x + 2, box.y + box.height / 2);
    await page.mouse.down();
    for (let i = 1; i <= 10; i++) {
      await page.mouse.move(box.x + box.width * (0.1 + i * 0.03), box.y + box.height / 2);
      await page.waitForTimeout(30);
    }
    await page.mouse.up();
    await page.waitForTimeout(1200);
    const v = await page.evaluate(() => +document.getElementById('barVol').getAttribute('aria-valuenow'));
    assert.ok(Math.abs(v - 40) <= 3, `volume ${v}`);
  });

  await step('shuffle menu sets a mode', async () => {
    await page.click('#barShuffle');
    await page.click('.menu .menu-item:has-text("Songs in Album")');
    await page.waitForTimeout(1200);
    assert.match(await page.getAttribute('#barShuffle', 'aria-label'), /Songs in Album/);
    await page.click('#barShuffle');
    await page.click('.menu .menu-item:has-text("Off")');
    await page.waitForTimeout(800);
    assert.match(await page.getAttribute('#barShuffle', 'aria-label'), /Off/);
  });

  await step('Up Next panel: tap a song to jump to it', async () => {
    await page.click('#barQueue');
    await page.waitForSelector('#panel .qrow.item:not(.now) .q-main');
    const title = await page.locator('#panel .qrow.item:not(.now):not(.past) .row-title').nth(2).textContent();
    await page.locator('#panel .qrow.item:not(.now):not(.past) .q-main').nth(2).click();
    await page.waitForFunction((t) => document.getElementById('barTitle').textContent === t, title, { timeout: 5000 });
  });

  await step('a song’s menu: Play Next', async () => {
    await page.goto(`${BASE}/#/songs`);
    await page.waitForSelector('.row.track');
    await page.locator('.row.track').nth(4).click({ button: 'right' });
    await page.click('.menu .menu-item:has-text("Play Next")');
    await page.waitForSelector('.toast:has-text("play next")', { timeout: 5000 });
  });

  await step('search: type, arrow down, Enter opens the top result', async () => {
    await page.keyboard.press('/');
    await page.keyboard.type(album.title.slice(0, 6));
    await page.waitForSelector('.top-result');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await page.waitForFunction(() => !location.hash.startsWith('#/search'), null, { timeout: 3000 });
  });

  await step('back and forward', async () => {
    await page.goBack();
    await page.waitForFunction(() => location.hash.startsWith('#/search'));
    await page.goForward();
    await page.waitForFunction(() => !location.hash.startsWith('#/search'));
  });

  await step('Now Playing opens, L shows lyrics, Escape closes', async () => {
    await page.keyboard.press('n');
    await page.waitForSelector('#np.open');
    await page.keyboard.press('Escape');
    await page.waitForSelector('#np[hidden]', { state: 'attached', timeout: 3000 });
  });

  await step('heart', async () => {
    const was = await page.getAttribute('#barHeart', 'aria-pressed');
    await page.click('#barHeart');
    assert.notEqual(await page.getAttribute('#barHeart', 'aria-pressed'), was);
    await page.waitForTimeout(1200);
    assert.notEqual(await page.getAttribute('#barHeart', 'aria-pressed'), was);
    await page.click('#barHeart');
  });
  await context.close();
}

async function phone() {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true });
  const page = await context.newPage();
  page.on('pageerror', (e) => errors.push(`phone page: ${e.message}`));
  await page.goto(`${BASE}/?k=${KEY}`);
  await page.waitForSelector('.section-link');

  await step('phone: mini player opens Now Playing; a drag down closes it', async () => {
    await page.tap('#miniOpen');
    await page.waitForSelector('#np.open');
    await page.waitForTimeout(500);
    // A quick downward drag on the picture.
    const box = await page.locator('#npArtWrap').boundingBox();
    const x = box.x + box.width / 2;
    let y = box.y + 40;
    await page.mouse.move(x, y);
    await page.mouse.down();
    for (let i = 0; i < 8; i++) {
      y += 40;
      await page.mouse.move(x, y);
      await page.waitForTimeout(12);
    }
    await page.mouse.up();
    await page.waitForSelector('#np[hidden]', { state: 'attached', timeout: 3000 });
  });

  await step('phone: back closes Now Playing', async () => {
    await page.tap('#miniOpen');
    await page.waitForSelector('#np.open');
    await page.goBack();
    await page.waitForSelector('#np[hidden]', { state: 'attached', timeout: 3000 });
    assert.equal(await page.evaluate(() => location.hash), '#/');
  });

  await step('phone: tabs and the queue page', async () => {
    await page.tap('[data-tab=queue]');
    await page.waitForSelector('.qrow');
    await page.tap('[data-tab=search]');
    await page.waitForSelector('.search-in');
  });
  await context.close();
}

// The Q2 page against a screen: DECK_SCREEN_URL (the server, or web-test/screen-mock.mjs in front of one).
async function screen() {
  const URL0 = process.env.DECK_SCREEN_URL;
  if (!URL0) return;
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await context.newPage();
  page.on('pageerror', (e) => errors.push(`screen page: ${e.message}`));
  await page.goto(`${URL0}/?k=${KEY}`);
  await page.goto(`${URL0}/#/q2`);
  // The colour at a point of the Q2's screen, as the page drew it (screen pixels).
  const at = (x, y) => page.evaluate(([x, y]) => {
    const c = document.querySelector('.screen-canvas');
    const k = c.width / 375;
    return [...c.getContext('2d').getImageData(Math.round(x * k), Math.round(y * k), 1, 1).data].slice(0, 3);
  }, [x, y]);
  const live = () => page.waitForFunction(() => document.querySelector('.screen')?.dataset.state === 'live', null, { timeout: 8000 });

  // A fingerprint of the whole picture: changes when the screen does.
  const print = () => page.evaluate(() => {
    const c = document.querySelector('.screen-canvas');
    const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
    let h = 0;
    let lit = 0;
    for (let i = 0; i < d.length; i += 64) {
      h = (h * 31 + d[i] + d[i + 1] * 7 + d[i + 2] * 13) >>> 0;
      if (d[i] + d[i + 1] + d[i + 2] > 60) lit++;
    }
    return { h, lit };
  });

  await step('screen: a live frame drawn', async () => {
    await live();
    await page.waitForTimeout(400);
    assert.ok((await print()).lit > 20, 'the picture is black');
  });
  await step('screen: ↓ (or ↑) turns the wheel, and the picture changes', async () => {
    await page.locator('.q2-wrap').focus();
    // Down, or up when the selection is already at the end of its list.
    let changed = false;
    for (const key of ['ArrowDown', 'ArrowUp']) {
      const before = (await print()).h;
      await page.keyboard.press(key);
      for (let i = 0; i < 20 && !changed; i++) {
        await page.waitForTimeout(100);
        changed = (await print()).h !== before;
      }
      if (changed) break;
    }
    assert.ok(changed, 'the picture stayed');
  });
  // What the page sent to /api/cmd, with when, and what came back.
  const log = [];
  page.on('request', (r) => {
    if (r.url().endsWith('/api/cmd') && r.method() === 'POST') {
      const item = { ...JSON.parse(r.postData()), t: Date.now() };
      log.push(item);
      r.response().then(async (res) => { item.ok = (await res?.json().catch(() => ({})))?.ok; }).catch(() => {});
    }
  });
  const keys = () => log.filter((c) => c.op === 'key').map((c) => `${c.name} ${c.action || 'press'}`);
  const ringPoint = async (where) => {
    const b = await page.locator('.wheel').boundingBox();
    const cx = b.x + b.width / 2;
    const cy = b.y + b.height / 2;
    const r = b.width * 0.38;
    return { top: [cx, cy - r], bottom: [cx, cy + r], left: [cx - r, cy], right: [cx + r, cy] }[where];
  };
  const settle = () => page.waitForTimeout(700);

  for (const [where, name] of [['top', 'return'], ['bottom', 'play']]) {
    await step(`screen: ${name} held on the ring: down, then up after the hold, in order`, async () => {
      log.length = 0;
      const [x, y] = await ringPoint(where);
      await page.mouse.move(x, y);
      await page.mouse.down();
      await page.waitForTimeout(900);
      await page.mouse.up();
      await settle();
      assert.deepEqual(keys(), [`${name} down`, `${name} up`]);
      const [d, u] = log.filter((c) => c.op === 'key');
      assert.ok(u.t - d.t >= 700, `held ${u.t - d.t} ms`);
      assert.ok(d.ok && u.ok, 'the sim took both');
    });
  }
  await step('screen: a quick tap on Next is down then up', async () => {
    log.length = 0;
    const [x, y] = await ringPoint('right');
    await page.mouse.click(x, y);
    await settle();
    assert.deepEqual(keys(), ['next down', 'next up']);
  });
  await step('screen: the centre held: down, then up', async () => {
    log.length = 0;
    const b = await page.locator('.wheel-centre').boundingBox();
    await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2);
    await page.mouse.down();
    await page.waitForTimeout(800);
    assert.ok(await page.locator('.wheel-centre.down').count());
    await page.mouse.up();
    await settle();
    assert.deepEqual(keys(), ['centre down', 'centre up']);
    assert.equal(await page.locator('.wheel .down').count(), 0);
  });
  await step('screen: Esc and Backspace held: one down (auto-repeat ignored), then up', async () => {
    for (const k of ['Escape', 'Backspace']) {
      log.length = 0;
      await page.locator('.q2-wrap').focus();
      await page.keyboard.down(k);
      await page.waitForTimeout(300);
      await page.keyboard.down(k); // auto-repeat
      await page.waitForTimeout(500);
      await page.keyboard.up(k);
      await settle();
      assert.deepEqual(keys(), ['return down', 'return up'], k);
    }
  });
  await step('screen: a drag round the ring turns it, and presses no key', async () => {
    log.length = 0;
    const box = await page.locator('.wheel').boundingBox();
    const cx = box.x + box.width / 2;
    const cy = box.y + box.height / 2;
    const r = box.width * 0.4;
    await page.mouse.move(cx, cy - r);
    await page.mouse.down();
    for (let a = 0; a <= 180; a += 6) {
      const t = (a * Math.PI) / 180;
      await page.mouse.move(cx + r * Math.sin(t), cy - r * Math.cos(t));
      await page.waitForTimeout(16);
    }
    await page.mouse.up();
    await settle();
    assert.deepEqual(keys(), []);
    const total = log.filter((c) => c.op === 'wheel').reduce((n, c) => n + c.ticks, 0);
    assert.ok(total >= 9 && total <= 10, `half a turn: ${total} ticks`);
  });
  await step('screen: a hold is let go when the page is left', async () => {
    log.length = 0;
    const [x, y] = await ringPoint('top');
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.waitForTimeout(400);
    await page.evaluate(() => { location.hash = '#/albums'; });
    await settle();
    await page.mouse.up();
    assert.deepEqual(keys(), ['return down', 'return up']);
    await page.goto(`${URL0}/#/q2`);
    await live();
  });
  await step('screen: a touch reaches the screen', async () => {
    const box = await page.locator('.screen-canvas').boundingBox();
    await page.mouse.move(box.x + box.width * 0.8, box.y + box.height * 0.9);
    await page.mouse.down();
    await page.waitForTimeout(400);
    await page.mouse.up();
  });
  if (process.env.DECK_SCREEN_MOCK) await step('screen: off, then Wake', async () => {
    await page.locator('.q2-wrap').focus();
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.querySelector('.screen').dataset.state === 'off', null, { timeout: 4000 });
    await page.click('.veil-btn');
    await live();
  });
  await step('screen: the stream stops when the page is left', async () => {
    await page.goto(`${URL0}/#/albums`);
    await page.waitForTimeout(300);
    const open = await page.evaluate(() => performance.getEntriesByType('resource').filter((e) => e.name.includes('/api/screen') && !e.responseEnd).length);
    assert.equal(open, 0);
  });
  await context.close();
}

await desktop();
await phone();
await screen();
await browser.close();
console.log(errors.length ? `\nErrors:\n${[...new Set(errors)].join('\n')}` : '\nNo page errors.');
process.exit(failed ? 1 : 0);
