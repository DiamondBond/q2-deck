// Deck on a Home Screen, against the simulator: a page opened at a Wi-Fi IP moves to the .local name
// (signed in, its place kept), stays put when the name can't be reached or after Back, its manifest
// signs an icon in, and Settings' Home Screen group, its Add to Home Screen button (as an iPhone, an
// Android phone and a computer) and Start with Wi-Fi work. The browser goes
// through two small proxies here, so the sandbox needs neither that IP nor mDNS: one sends every host
// to the simulator, the other refuses the .local name.
//
//   node web-test/home.mjs        (DECK_URL, DECK_KEY as for shots.mjs; the simulator's -host as
//                                  DECK_HOST, q2deck-sim by default)
import http from 'node:http';
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';
import { chromium, executablePath } from './pw.mjs';

const BASE = new URL(process.env.DECK_URL || 'http://localhost:8030');
const DIR = '/tmp/deckdev/.deck';
const KEY = process.env.DECK_KEY || JSON.parse(readFileSync(`${DIR}/config.json`, 'utf8')).web_key;
const LOCAL = `${process.env.DECK_HOST || 'q2deck-sim'}.local:${BASE.port || 80}`;
const WIFI = `192.168.77.1:${BASE.port || 80}`; // an address the QR code could hold

// A forward proxy: every host to the simulator, those in refuse closed.
function proxy(refuse = []) {
  const server = http.createServer((req, res) => {
    const u = new URL(req.url);
    if (refuse.includes(u.host)) { req.socket.destroy(); return; }
    const up = http.request({ host: BASE.hostname, port: BASE.port || 80, method: req.method, path: u.pathname + u.search, headers: req.headers }, (r) => {
      res.writeHead(r.statusCode, r.headers);
      r.pipe(res);
    });
    up.on('error', () => res.destroy());
    req.pipe(up);
  });
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve({ server, url: `http://127.0.0.1:${server.address().port}` })));
}

const through = await proxy();
const refusing = await proxy([LOCAL]);
const browser = await chromium.launch({ executablePath, proxy: { server: 'per-context' } });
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

const UA = {
  iphone: 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1',
  pixel: 'Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Mobile Safari/537.36',
};

async function context(via, { userAgent, desktop = false } = {}) {
  const ctx = await browser.newContext({ proxy: { server: via.url }, userAgent,
    ...(desktop ? { viewport: { width: 1280, height: 860 } } : { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }) });
  const page = await ctx.newPage();
  page.on('pageerror', (e) => errors.push(`page: ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error' && !/404|401|ERR_EMPTY_RESPONSE|ERR_CONNECTION_CLOSED/.test(m.text())) errors.push(`console: ${m.text()}`); });
  return { ctx, page };
}

const groupText = (page) => page.evaluate(() => [...document.querySelectorAll('.group')]
  .find((g) => g.querySelector('.group-title')?.textContent === 'Home Screen')?.innerText ?? '');

{
  const { ctx, page } = await context(through, { userAgent: UA.iphone });

  await step('from the Wi-Fi address, the page moves to the .local name, signed in, its place kept', async () => {
    await page.goto(`http://${WIFI}/?k=${KEY}#/settings`);
    await page.waitForURL((u) => u.host === LOCAL, { timeout: 8000 });
    assert.equal(new URL(page.url()).hash, '#/settings');
    await page.waitForFunction(() => document.getElementById('pin').hidden && document.querySelector('.group-title'));
    const cookies = await ctx.cookies(`http://${LOCAL}/`);
    assert.ok(cookies.some((c) => c.name === 'q2deck' && c.value === KEY), 'no cookie at the name');
  });

  await step('Settings: works on any Wi-Fi, and how to add it', async () => {
    await page.waitForFunction(() => /Any Wi-Fi the Q2 is on/.test(document.body.innerText), null, { timeout: 4000 });
    const text = await groupText(page);
    assert.match(text, /Add to Home Screen/);
    assert.doesNotMatch(text, /Open at/);
  });

  await step("the manifest Chromium read signs the icon in (crossorigin=use-credentials)", async () => {
    const cdp = await ctx.newCDPSession(page);
    const { url, data } = await cdp.send('Page.getAppManifest');
    assert.equal(new URL(url).pathname, '/manifest.webmanifest');
    const m = JSON.parse(data);
    assert.equal(m.start_url, `/?k=${KEY}`);
    assert.equal(m.id, '/');
  });

  await step('Start with Wi-Fi: the switch saves, and turns off again', async () => {
    const sw = page.locator('#wifiStart');
    await sw.waitFor({ timeout: 4000 });
    const before = JSON.parse(readFileSync(`${DIR}/config.json`, 'utf8')).start_with_wifi === true;
    assert.equal(await sw.isChecked(), before);
    await page.click('label[for=wifiStart]');
    await page.waitForFunction((want) => document.getElementById('wifiStart').checked === want && !document.getElementById('wifiStart').disabled, !before);
    await page.waitForTimeout(200);
    assert.equal(JSON.parse(readFileSync(`${DIR}/config.json`, 'utf8')).start_with_wifi === true, !before);
    await page.click('label[for=wifiStart]');
    await page.waitForFunction((want) => document.getElementById('wifiStart').checked === want && !document.getElementById('wifiStart').disabled, before);
    await page.waitForTimeout(200);
    assert.equal(JSON.parse(readFileSync(`${DIR}/config.json`, 'utf8')).start_with_wifi === true, before);
  });

  await step('Back to the Wi-Fi address stays there', async () => {
    await page.goto(`http://${WIFI}/#/albums`);
    await page.waitForTimeout(3500);
    // A new visit in the same tab: sessionStorage says the move was made once already.
    assert.equal(new URL(page.url()).host, WIFI);
  });

  await step('there, Add to Home Screen goes to the .local name first and shows the steps', async () => {
    await page.goto(`http://${WIFI}/#/settings`);
    await page.click('.add-btn');
    await page.waitForURL((u) => u.host === LOCAL, { timeout: 8000 });
    await page.waitForSelector('.add-dlg[open] .add-steps li', { timeout: 4000 });
    assert.equal(new URL(page.url()).hash, '#/settings?add=1');
  });
  await ctx.close();
}

const sheet = (page) => page.evaluate(() => {
  const d = document.querySelector('.add-dlg[open]');
  return d && { title: d.querySelector('h2').textContent, steps: [...d.querySelectorAll('.add-steps li')].map((li) => li.textContent),
    icons: [...d.querySelectorAll('.add-icon use')].map((u) => u.getAttribute('href')), note: d.querySelector('.add-note')?.textContent ?? '',
    qr: d.querySelector('.add-qr img')?.naturalWidth ?? null };
});

async function addFrom(via, url, opts) {
  const { ctx, page } = await context(via, opts);
  await page.goto(url);
  await page.waitForSelector('.add-btn', { timeout: 8000 });
  const label = (await page.textContent('.add-btn')).trim();
  await page.click('.add-btn');
  await page.waitForSelector('.add-dlg[open]', { timeout: 4000 });
  await page.waitForTimeout(400); // the code's picture
  const s = await sheet(page);
  await page.click('.add-dlg .btn.primary');
  await page.waitForFunction(() => !document.querySelector('.add-dlg'));
  await ctx.close();
  return { label, ...s };
}

await step("an iPhone's steps: ⋯, Share, Add to Home Screen, Add", async () => {
  const s = await addFrom(through, `http://${LOCAL}/?k=${KEY}#/settings`, { userAgent: UA.iphone });
  assert.equal(s.label, 'Add to Home Screen');
  assert.equal(s.title, 'Add Deck to Your Home Screen');
  assert.equal(s.steps.length, 3);
  assert.match(s.steps[0], /⋯.*Share/);
  assert.match(s.steps[1], /Add to Home Screen/);
  assert.deepEqual(s.icons, ['#i-more', '#i-add-square', '#i-check']);
  assert.equal(s.qr, null);
  assert.equal(s.note, '');
});

await step("an Android phone's steps: ⋮, Add to Home screen", async () => {
  const s = await addFrom(through, `http://${LOCAL}/?k=${KEY}#/settings`, { userAgent: UA.pixel });
  assert.match(s.steps[0], /⋮/);
  assert.match(s.steps[1], /Add to Home screen/);
});

await step("a computer's: a code to scan with the phone, then its own steps", async () => {
  const s = await addFrom(through, `http://${LOCAL}/?k=${KEY}#/settings`, { desktop: true });
  assert.equal(s.label, 'Add to Your Phone');
  assert.equal(s.title, 'Deck on Your Phone');
  assert.ok(s.qr > 0, 'no code');
  assert.match(s.steps[1], /Install page as app/);
});

{
  const { ctx, page } = await context(refusing);
  await step("where the phone can't reach the name, the page stays at the Wi-Fi address", async () => {
    await page.goto(`http://${WIFI}/?k=${KEY}#/settings`);
    await page.waitForFunction(() => /This Wi-Fi only/.test(document.body.innerText), null, { timeout: 6000 });
    await page.waitForTimeout(3000);
    assert.equal(new URL(page.url()).host, WIFI);
    const text = await groupText(page);
    assert.doesNotMatch(text, /Open at/);
    assert.match(text, /changes with the network/);
    assert.ok(await page.locator('.vgrid .tile, .group').count());
  });
  await step("there, Add to Home Screen shows the steps, and says the icon works on this Wi-Fi only", async () => {
    await page.click('.add-btn');
    await page.waitForSelector('.add-dlg[open]', { timeout: 4000 });
    assert.equal(new URL(page.url()).host, WIFI);
    assert.match((await sheet(page)).note, /this Wi-Fi only/);
  });
  await ctx.close();
}

await browser.close();
through.server.close();
refusing.server.close();
const csp = errors.filter((e) => /Content Security Policy|CSP/i.test(e));
if (errors.length) console.log(errors.join('\n'));
if (csp.length) failed++;
console.log(failed ? `${failed} failed` : 'all passed');
process.exit(failed ? 1 : 0);
