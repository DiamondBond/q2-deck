// Lock Screen Controls against the simulator, in Chromium (whose Media Session is the same API a
// phone's lock screen uses): Settings' switch starts the silence that makes a phone show the page's
// media controls, the song is there with its art, and each button (the handlers Deck gives the
// browser, pressed here) moves the Q2. Off, or opened again, the silence is gone until a tap.
//
//   node web-test/lockscreen.mjs        (DECK_URL, DECK_KEY as for shots.mjs)
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import { chromium, executablePath } from './pw.mjs';

const BASE = process.env.DECK_URL || 'http://localhost:8030';
const KEY = process.env.DECK_KEY || JSON.parse(readFileSync('/tmp/deckdev/.deck/config.json', 'utf8')).web_key;
const IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1';

const browser = await chromium.launch({ executablePath });
const errors = [];
let failed = 0;
async function step(name, fn) {
  try {
    await fn();
    console.log(`ok   ${name}`);
  } catch (error) {
    failed++;
    console.log(`FAIL ${name}: ${process.env.FULL ? error.message : error.message.split("\n")[0]}`);
  }
}

const ctx = await browser.newContext({ userAgent: IPHONE, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
const page = await ctx.newPage();
page.on('pageerror', (e) => errors.push(`page: ${e.message}`));
page.on('console', (m) => { if (m.type() === 'error' && !/404|401/.test(m.text())) errors.push(`console: ${m.text()}`); });
// The lock screen's buttons: the handlers Deck sets, kept where the test can press them.
await page.addInitScript(() => {
  window.lockButtons = {};
  const set = navigator.mediaSession.setActionHandler.bind(navigator.mediaSession);
  navigator.mediaSession.setActionHandler = (action, fn) => {
    if (fn) window.lockButtons[action] = fn;
    else delete window.lockButtons[action];
    return set(action, fn);
  };
});

await page.goto(`${BASE}/?k=${KEY}#/settings`);
await page.waitForSelector('#lockScreen', { state: 'attached' });

const lib = await page.evaluate(() => fetch('/api/library').then((r) => r.json()));
const ai = lib.albums.findIndex((a, i) => a.art && lib.tracks.filter((t) => t.al === i).length >= 3);
const tracks = lib.tracks.filter((t) => t.al === ai);
const send = (body) => page.evaluate((b) => fetch('/api/cmd', { method: 'POST', headers: { 'X-Q2': '1', 'Content-Type': 'application/json' }, body: JSON.stringify(b) }).then((r) => r.json()), body);
const silent = () => page.evaluate(() => { const a = document.getElementById('lockSilence'); return a ? { paused: a.paused, loop: a.loop, muted: a.muted, src: a.src } : null; });
const meta = () => page.evaluate(() => {
  const m = navigator.mediaSession.metadata;
  return m && { title: m.title, artist: m.artist, album: m.album, art: m.artwork.map((a) => a.src) };
});
const q2 = () => page.evaluate(async () => {
  const { player } = await import('/js/player.js');
  return { status: player.state?.playback?.status, id: player.state?.track?.id, pos: player.position() };
});
const press = (action, details) => page.evaluate(([a, d]) => window.lockButtons[a]({ action: a, ...d }), [action, details || {}]);
const until = async (fn, what, ms = 6000) => {
  const end = Date.now() + ms;
  for (;;) {
    const v = await fn();
    if (v) return v;
    if (Date.now() > end) throw new Error(`timed out: ${what}`);
    await page.waitForTimeout(150);
  }
};

await step('off at first: no silence (so a phone shows nothing)', async () => {
  assert.equal(await page.isChecked('#lockScreen'), false);
  assert.equal(await page.evaluate(() => document.documentElement.dataset.lockscreen), 'off');
  assert.equal(await silent(), null);
  assert.match(await page.textContent('#lockScreenNote'), /lock screen and in Control Center/);
});

await step('the switch starts it: the Q2’s song, artist, album and art on the lock screen', async () => {
  assert.equal((await send({ op: 'play', tracks: tracks.map((t) => t.id), start: 0 })).ok, true);
  await page.click('label[for=lockScreen]');
  await until(() => page.evaluate(() => document.documentElement.dataset.lockscreen === 'on'), 'on');
  assert.match(await page.textContent('#lockScreenNote'), /^On: lock this phone/);
  const s = await until(async () => { const x = await silent(); return x && !x.paused && x; }, 'the silence playing');
  assert.equal(s.loop, true);
  assert.equal(s.muted, false); // a muted one would be suspended in the background
  assert.match(s.src, /^blob:/);
  const m = await until(async () => { const x = await meta(); return x?.title === tracks[0].t && x; }, 'the first song');
  assert.ok(m.art.length > 0);
  const art = await page.evaluate((u) => fetch(u).then((r) => [r.status, r.headers.get('content-type')]), m.art.at(-1));
  assert.equal(art[0], 200);
  assert.match(art[1], /^image\//);
  assert.equal(await page.evaluate(() => navigator.mediaSession.playbackState), 'playing');
  for (const b of ['play', 'pause', 'nexttrack', 'previoustrack', 'seekto']) assert.ok(await page.evaluate((x) => !!window.lockButtons[x], b), b);
});

await step('next on the lock screen: the Q2 skips, and the lock screen follows', async () => {
  await press('nexttrack');
  await until(async () => (await q2()).id === tracks[1].id, 'the Q2 on the second song');
  await until(async () => (await meta())?.title === tracks[1].t, 'the lock screen on the second song');
});

await step('pause and play (either one toggles the Q2)', async () => {
  await press('pause');
  await until(async () => (await q2()).status === 'paused', 'paused');
  await until(() => page.evaluate(() => navigator.mediaSession.playbackState === 'paused'), 'shown paused');
  await press('pause'); // the phone showing Pause while the Q2 is paused: still plays
  await until(async () => (await q2()).status === 'playing', 'playing again');
  await press('play');
  await until(async () => (await q2()).status === 'paused', 'paused by play');
  await press('play');
  await until(async () => (await q2()).status === 'playing', 'playing by play');
});

await step('scrubbing on the lock screen seeks the Q2', async () => {
  await press('seekto', { seekTime: 30 });
  await until(async () => { const s = await q2(); return s.pos >= 29000 && s.pos < 36000; }, 'at 0:30');
});

await step('previous', async () => {
  await press('previoustrack');
  await until(async () => { const s = await q2(); return s.id === tracks[0].id || s.pos < 3000; }, 'back');
});

await step('the silence plays on through the Q2 paused (a paused one loses the lock screen)', async () => {
  await press('pause');
  await until(async () => (await q2()).status === 'paused', 'paused');
  await page.waitForTimeout(5500); // past a check
  assert.equal((await silent()).paused, false);
  assert.equal(await page.evaluate(() => document.documentElement.dataset.lockscreen), 'on');
});

await step('off: the silence ends', async () => {
  await page.click('label[for=lockScreen]');
  await until(() => page.evaluate(() => document.documentElement.dataset.lockscreen === 'off'), 'off');
  const s = await silent();
  assert.equal(s.paused, true);
  assert.equal(s.src, '');
  assert.equal(await page.evaluate(() => localStorage.getItem('deck-lockscreen')), null);
});

await step('kept on: opened again, it waits for a tap, then starts', async () => {
  await page.click('label[for=lockScreen]');
  await until(() => page.evaluate(() => document.documentElement.dataset.lockscreen === 'on'), 'on again');
  await send({ op: 'play' });
  await page.goto(`${BASE}/#/albums`);
  await page.reload(); // opened again
  await page.waitForSelector('.vgrid .tile');
  await until(() => page.evaluate(() => document.documentElement.dataset.lockscreen === 'armed'), 'armed');
  assert.equal(await silent(), null);
  await page.tap('.page-title, h1');
  await until(() => page.evaluate(() => document.documentElement.dataset.lockscreen === 'on'), 'on after a tap');
  await until(async () => { const x = await silent(); return x && !x.paused; }, 'the silence playing');
  await page.goto(`${BASE}/#/settings`);
  await page.waitForSelector('#lockScreen', { state: 'attached' });
  assert.equal(await page.isChecked('#lockScreen'), true);
  await page.click('label[for=lockScreen]'); // off again for the next run
  await until(() => page.evaluate(() => document.documentElement.dataset.lockscreen === 'off'), 'off at the end');
  await send({ op: 'pause' });
});

await browser.close();
const real = errors.filter((e) => !/ERR_ABORTED|net::ERR_/.test(e));
if (real.length) {
  console.log(real.join('\n'));
  failed++;
}
console.log(failed ? `${failed} failed` : 'all passed');
process.exit(failed ? 1 : 0);
