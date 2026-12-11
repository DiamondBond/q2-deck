// Deck on a Home Screen, against the simulator: a page opened at a Wi-Fi IP moves to the .local name
// (signed in, its place kept), stays put when the name can't be reached or after Back, its manifest
// signs an icon in, and Settings' Home Screen group, its Add to Home Screen button (as an iPhone, an
// Android phone and a computer), Start with Wi-Fi and Open Deck Through Tailscale work. The browser goes
// through small proxies here, so the sandbox needs neither that IP, mDNS nor a tailnet: one sends every
// host to the simulator (a tailnet IP, as Tailscale for Q2 Pod shares Deck without HTTPS, too), the
// others refuse the .local name or the tailnet's address.
//
//   node web-test/home.mjs        (DECK_URL, DECK_KEY as for shots.mjs; the simulator's -host as
//                                  DECK_HOST, q2deck-sim by default)
import http from 'node:http';
import { readFileSync, writeFileSync, mkdirSync, rmSync } from 'node:fs';
import assert from 'node:assert/strict';
import { chromium, executablePath } from './pw.mjs';

const BASE = new URL(process.env.DECK_URL || 'http://localhost:8030');
const DIR = '/tmp/deckdev/.deck';
const KEY = process.env.DECK_KEY || JSON.parse(readFileSync(`${DIR}/config.json`, 'utf8')).web_key;
const LOCAL = `${process.env.DECK_HOST || 'q2deck-sim'}.local:${BASE.port || 80}`;
const WIFI = `192.168.77.1:${BASE.port || 80}`; // an address the QR code could hold
const TAILNET = `100.101.102.103:${BASE.port || 80}`; // the Q2's on a tailnet, as Q2 Apps on Tailscale shares Deck
const STATE = '/tmp/deckdev/q2-deck.state';
const CARD = process.env.DECK_CARD || '/tmp/deckcard'; // the simulator's -card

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

// From Wi-Fi, as a Q2 starts: Use Tailscale off.
await fetch(new URL('/api/home', BASE), { method: 'POST', headers: { Cookie: `q2deck=${KEY}`, 'X-Q2': '1', 'Content-Type': 'application/json' },
  body: JSON.stringify({ prefer: 'wifi', hotspotButton: false }) });
const setHome = (body) => fetch(new URL('/api/home', BASE), { method: 'POST', headers: { Cookie: `q2deck=${KEY}`, 'X-Q2': '1', 'Content-Type': 'application/json' },
  body: JSON.stringify(body) }).then((r) => r.json());

const through = await proxy();
const refusing = await proxy([LOCAL]);
const SHORT = ['q2-pod', 'q2-pod-1', 'q2-pod-2'].map((n) => `${n}:${BASE.port || 80}`); // its MagicDNS short names
const noTailnet = await proxy([TAILNET, ...SHORT, `q2-pod.tail1234.ts.net:${BASE.port || 80}`]);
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
  // Chromium asks about a shortcuts: link, which holds the page's next click: the page's own handlers run, the link doesn't.
  await ctx.addInitScript(() => addEventListener('click', (e) => { if (e.target.closest?.('a[href^="shortcuts:"]')) e.preventDefault(); }));
  const page = await ctx.newPage();
  page.on('pageerror', (e) => errors.push(`page: ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error' && !/404|401|ERR_EMPTY_RESPONSE|ERR_CONNECTION_CLOSED|ERR_CONNECTION_RESET|ERR_SOCKET_NOT_CONNECTED|ERR_INCOMPLETE_CHUNKED_ENCODING|ERR_FAILED|ERR_INTERNET_DISCONNECTED|Failed to launch 'shortcuts:/.test(m.text())) errors.push(`console: ${m.text()}`); });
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

  await step('Keep Wi-Fi On: shown with Start with Wi-Fi on, saves, and goes with it', async () => {
    const cfg = () => JSON.parse(readFileSync(`${DIR}/config.json`, 'utf8'));
    const settled = (id, want) => page.waitForFunction(([i, w]) => document.getElementById(i)?.checked === w && !document.getElementById(i).disabled, [id, want]);
    const start0 = cfg().start_with_wifi === true;
    if (!start0) { await page.click('label[for=wifiStart]'); await settled('wifiStart', true); }
    await page.locator('#wifiKeep').waitFor({ timeout: 4000 });
    assert.equal(await page.locator('#wifiKeep').isChecked(), false);
    await page.click('label[for=wifiKeep]');
    await settled('wifiKeep', true);
    await page.waitForTimeout(200);
    assert.equal(cfg().keep_wifi, true);
    assert.match(readFileSync(STATE, 'utf8'), /^wifi_hold=1$/m);
    await page.click('label[for=wifiKeep]');
    await settled('wifiKeep', false);
    await page.waitForTimeout(200);
    assert.equal(cfg().keep_wifi, undefined);
    assert.match(readFileSync(STATE, 'utf8'), /^wifi_hold=0$/m);
    await page.click('label[for=wifiStart]');
    await settled('wifiStart', false);
    assert.equal(await page.locator('#wifiKeep').count(), 0);
    if (start0) { await page.click('label[for=wifiStart]'); await settled('wifiStart', true); }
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

const home = async (page) => page.evaluate(() => fetch('/api/home').then((r) => r.json()));
const config = () => JSON.parse(readFileSync(`${DIR}/config.json`, 'utf8'));
const note = (page) => page.textContent('#useTailscaleNote');
const tsSettings = `${CARD}/.tailscale/settings`;

// The card has the Tailscale app, signed in and connected (its search domain in the simulator's
// resolv.conf), not sharing apps' pages: Use Tailscale asks, then turns that on itself.
writeFileSync('/tmp/deckdev/resolv.conf', 'nameserver 127.0.0.1 # q2-tailscale\nsearch tail1234.ts.net # q2-tailscale\n');
mkdirSync(`${CARD}/.tailscale`, { recursive: true });
writeFileSync(`${CARD}/.tailscale/q2app`, 'name=Tailscale\nwifi=1\nrow=network\n');
writeFileSync(tsSettings, 'hostname=q2-pod\nports=\napps=off\n');

// A proxy that can lose the Q2 and find it again: down, every connection through it is cut.
async function flaky() {
  const p = await proxy();
  const sockets = new Set();
  p.server.on('connection', (s) => { sockets.add(s); s.on('close', () => sockets.delete(s)); });
  p.down = false;
  p.server.prependListener('request', (req) => { if (p.down) req.socket.destroy(); });
  p.lose = () => { p.down = true; for (const s of sockets) s.destroy(); };
  p.find = () => { p.down = false; };
  return p;
}

{
  writeFileSync('/tmp/deckdev/config.ini', '[SYSSET]\nWIFI=1\n[Q2POD]\nSMARTWIFI=1\n'); // the simulator's Q2 Pod settings
  const via = await flaky();
  const { ctx, page } = await context(via, { userAgent: UA.iphone });
  const RUN = 'shortcuts://run-shortcut?name=Deck%20Hotspot';
  // Shortcuts isn't here: a press on a link to it goes nowhere, and the page stays.
  await page.route('shortcuts:**', (r) => r.abort()).catch(() => {});
  await step('Away From Wi-Fi: the hotspot button’s guide, its Test, and Smart Wi-Fi said', async () => {
    await page.goto(`http://${LOCAL}/?k=${KEY}#/settings`);
    await page.evaluate(() => localStorage.removeItem('deck-hotspot'));
    await page.reload();
    await page.waitForSelector('.hotspot-btn', { timeout: 6000 });
    assert.match(await page.textContent('.hotspot-btn'), /Hotspot Button\s*Set Up/);
    await page.waitForFunction(() => /Smart Wi-Fi on the Q2\s*On/.test(document.body.innerText), null, { timeout: 4000 });
    await page.click('.hotspot-btn');
    await page.waitForSelector('.hotspot-dlg[open]');
    const text = await page.textContent('.hotspot-dlg');
    assert.match(text, /Set Personal Hotspot/);
    assert.match(text, /Deck Hotspot/);
    assert.match(text, /Turn off Smart Wi-Fi/);
    assert.equal(await page.getAttribute('.hotspot-dlg a.btn:not(.primary)', 'href'), 'shortcuts://create-shortcut');
    assert.equal(await page.getAttribute('.hotspot-dlg a.btn.primary', 'href'), RUN);
    await page.click('.hotspot-dlg .btn.primary'); // Test
    await page.waitForTimeout(500);
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange'))); // back from Shortcuts
    await page.waitForFunction(() => /Did your hotspot turn on/.test(document.querySelector('.hotspot-dlg')?.textContent));
    await page.click('.hotspot-dlg .btn.primary'); // Yes
    await page.waitForFunction(() => !document.querySelector('.hotspot-dlg'));
    assert.match(await page.textContent('.hotspot-btn'), /Ready/);
  });

  await step('the Q2 lost: the card, Turn On Hotspot, then back within seconds', async () => {
    await page.goto(`http://${LOCAL}/#/albums`);
    await page.waitForSelector('.vgrid .tile', { timeout: 6000 });
    via.lose();
    await page.waitForSelector('.lost:not([hidden])', { timeout: 15000 });
    assert.match(await page.textContent('.lost'), /Can’t find your Q2.*If the Q2’s with you, turn on your hotspot/); // no Tailscale here: no tunnel to look for
    assert.equal(await page.getAttribute('.lost a.btn.primary', 'href'), RUN);
    await page.click('.lost .btn.primary');
    await page.waitForFunction(() => /Waiting for the Q2 to join your hotspot/.test(document.querySelector('.lost').textContent));
    assert.equal(new URL(page.url()).host, LOCAL); // still here, looking
    const t0 = Date.now();
    via.find();
    await page.waitForFunction(() => document.querySelector('.lost').hidden, null, { timeout: 8000 });
    const back = Date.now() - t0;
    assert.ok(back < 4000, `took ${back} ms`);
  });
  await ctx.close();
  via.server.close();
  rmSync('/tmp/deckdev/config.ini', { force: true });
}

// Made once, the Q2 keeps it: a page at another of its addresses (a new icon's) has the button too.
{
  const { ctx, page } = await context(refusing, { userAgent: UA.iphone });
  await step('the hotspot button, set up once, is ready at every address', async () => {
    assert.equal(config().hotspot_button, true);
    await page.goto(`http://${WIFI}/?k=${KEY}#/settings`);
    await page.waitForSelector('.hotspot-btn', { timeout: 6000 });
    await page.waitForFunction(() => /Ready/.test(document.querySelector('.hotspot-btn')?.textContent), null, { timeout: 4000 });
    assert.equal(await page.evaluate(() => localStorage.getItem('deck-hotspot')), '1'); // and kept here
  });
  await ctx.close();
}

{
  const { ctx, page } = await context(noTailnet, { userAgent: UA.iphone });
  await step('Use Tailscale: one switch; it asks, turns the Tailscale app’s sharing on and says what’s left', async () => {
    await page.goto(`http://${LOCAL}/?k=${KEY}#/settings`);
    await page.waitForSelector('#useTailscale', { timeout: 6000 });
    if (await page.isChecked('#useTailscale')) {
      await page.click('label[for=useTailscale]');
      await page.waitForFunction(() => !document.getElementById('useTailscale').checked && !document.getElementById('useTailscale').disabled);
    }
    assert.match(await note(page), /from anywhere your phone has Tailscale on/);
    await page.click('label[for=useTailscale]');
    assert.match(await page.textContent('.share-dlg'), /every card app’s page/);
    await page.click('.share-dlg .btn:not(.primary)'); // Cancel: nothing changes
    await page.waitForFunction(() => !document.querySelector('.share-dlg') && document.getElementById('useTailscale')?.checked === false && !document.getElementById('useTailscale').disabled);
    assert.equal(config().prefer, undefined);
    assert.equal(readFileSync(tsSettings, 'utf8'), 'hostname=q2-pod\nports=\napps=off\n');
    await page.click('label[for=useTailscale]');
    await page.click('.share-dlg .btn.primary');
    await page.waitForFunction(() => document.getElementById('useTailscale')?.checked && !document.getElementById('useTailscale').disabled, null, { timeout: 8000 });
    assert.equal(config().prefer, 'tailnet');
    assert.equal(readFileSync(tsSettings, 'utf8'), 'hostname=q2-pod\nports=\napps=on\nhttps=on\n');
    assert.match(await note(page), /Almost: Tailscale on the Q2 takes it when it next starts/);
  });
  await ctx.close();
}

{
  const { ctx, page } = await context(through, { userAgent: UA.iphone });
  await step('opened through Tailscale, Deck keeps the address, and says it’s on', async () => {
    await page.goto(`http://${TAILNET}/?k=${KEY}#/settings`);
    await page.waitForFunction(() => /Anywhere, with Tailscale on/.test(document.body.innerText), null, { timeout: 6000 });
    await page.waitForFunction(() => fetch('/api/home').then((r) => r.json()).then((h) => h.tailnetConfirmed && h.tailscale === 'sharing'), null, { timeout: 4000 });
    assert.equal(config().tailnet, `http://${TAILNET}`);
    await page.goto(`http://${TAILNET}/#/albums`);
    await page.goto(`http://${TAILNET}/#/settings`);
    await page.waitForSelector('#useTailscaleNote');
    assert.match(await note(page), /^On: Deck opens wherever this phone has Tailscale on/);
    assert.match(await groupText(page), /plain address opens only while the Q2 can be reached.*HTTPS Certificates/s);
    const state = readFileSync(STATE, 'utf8');
    assert.match(state, new RegExp(`^addr=${TAILNET.replace(/\./g, '\\.')}$`, 'm'));
    assert.match(state, /^note=Use a phone with Tailscale on$/m);
  });
  await ctx.close();
}

{
  const { ctx, page } = await context(through, { userAgent: UA.iphone });
  await step('with it on, a page at the Wi-Fi address goes to the tailnet’s', async () => {
    await page.goto(`http://${WIFI}/?k=${KEY}#/albums`);
    await page.waitForURL((u) => u.host === TAILNET, { timeout: 8000 });
    assert.equal(new URL(page.url()).hash, '#/albums');
  });
  await ctx.close();
}

{
  const { ctx, page } = await context(noTailnet, { userAgent: UA.iphone });
  await step('…and with Tailscale off on the phone, to the .local name, which says to turn it on', async () => {
    await page.goto(`http://${WIFI}/?k=${KEY}#/settings`);
    await page.waitForURL((u) => u.host === LOCAL, { timeout: 10000 });
    await page.waitForFunction(() => /turn Tailscale on here/.test(document.getElementById('useTailscaleNote')?.textContent), null, { timeout: 8000 });
    await page.click('label[for=useTailscale]'); // off
    await page.waitForFunction(() => !document.getElementById('useTailscale').checked && !document.getElementById('useTailscale').disabled, null, { timeout: 6000 });
    assert.equal(config().prefer, undefined);
    assert.match(readFileSync(STATE, 'utf8'), /^note=Use a phone on the same Wi-Fi$/m);
    assert.match(readFileSync(tsSettings, 'utf8'), /apps=on/); // other apps may share through it
  });
  await ctx.close();
}

{
  const { ctx, page } = await context(through, { userAgent: UA.iphone });
  await step('turned on where the phone reaches it, the page goes there to be added', async () => {
    await page.goto(`http://${LOCAL}/?k=${KEY}#/settings`);
    await page.waitForSelector('#useTailscale', { timeout: 6000 });
    await page.click('label[for=useTailscale]');
    await page.waitForURL((u) => u.host === TAILNET, { timeout: 8000 });
    assert.equal(new URL(page.url()).hash, '#/settings');
    await page.waitForSelector('.add-btn');
    await page.click('label[for=useTailscale]'); // off again, as it started
    await page.waitForFunction(() => !document.getElementById('useTailscale').checked && !document.getElementById('useTailscale').disabled, null, { timeout: 6000 });
  });
  await ctx.close();
}
// Away: a page at the .local name (Back made it stay) loses the Q2 there, and with Use Tailscale on,
// finds it through Tailscale and goes there by itself, as the card looks.
{
  const via = await proxy();
  const cut = new Set();
  const hostOf = new Map();
  via.server.prependListener('request', (req) => {
    const host = new URL(req.url).host;
    hostOf.set(req.socket, host);
    if (cut.has(host)) req.socket.destroy();
  });
  const { ctx, page } = await context(via, { userAgent: UA.iphone });
  await page.addInitScript((local) => { if (location.host === local) sessionStorage.setItem('deck-moved', '1'); }, LOCAL);
  await step('away, Use Tailscale on: the Q2 lost at q2deck.local, the page finds it through Tailscale', async () => {
    await page.goto(`http://${LOCAL}/?k=${KEY}#/settings`);
    await page.waitForSelector('#useTailscale', { timeout: 6000 });
    if (!(await page.isChecked('#useTailscale'))) {
      await page.click('label[for=useTailscale]'); // goes to the tailnet's address, where the phone reaches it
      await page.waitForURL((u) => u.host === TAILNET, { timeout: 10000 });
    }
    await page.goto(`http://${LOCAL}/#/albums`); // stays: once a tab
    await page.waitForSelector('.vgrid .tile', { timeout: 6000 });
    assert.equal(new URL(page.url()).host, LOCAL);
    cut.add(LOCAL);
    for (const [sock, host] of hostOf) if (host === LOCAL) sock.destroy();
    await page.waitForURL((u) => u.host !== LOCAL, { timeout: 20000 });
    assert.equal(new URL(page.url()).host, TAILNET); // the address Deck kept, first
    assert.equal(new URL(page.url()).hash, '#/albums');
    await page.waitForSelector('.vgrid .tile', { timeout: 6000 });
  });
  await ctx.close();
  via.server.close();
}

// Its short name found with no address known to work: the kept one gone, the phone's MagicDNS has it.
{
  const via = await proxy([TAILNET]);
  const { ctx, page } = await context(via, { userAgent: UA.iphone });
  await step('a phone’s Tailscale finds the Q2 by its short name, and Deck keeps it', async () => {
    await page.goto(`http://${LOCAL}/?k=${KEY}#/settings`); // Use Tailscale on: goes where it answers
    await page.waitForURL((u) => u.host === SHORT[0], { timeout: 10000 });
    await page.waitForFunction(() => /^On: Deck opens wherever/.test(document.getElementById('useTailscaleNote')?.textContent), null, { timeout: 8000 });
    assert.equal(config().tailnet, `http://${SHORT[0]}`);
    assert.match(readFileSync(STATE, 'utf8'), new RegExp(`^addr=${SHORT[0]}$`, 'm'));
    await page.click('label[for=useTailscale]'); // off again
    await page.waitForFunction(() => !document.getElementById('useTailscale').checked && !document.getElementById('useTailscale').disabled, null, { timeout: 6000 });
  });
  await ctx.close();
  via.server.close();
}
// No tunnel: the Q2 lost at q2deck.local, and not through Tailscale either (off on the phone, or the
// Q2 with no Wi-Fi): the card says so, and its button is the hotspot.
{
  const via = await proxy([TAILNET, ...SHORT, `q2-pod.tail1234.ts.net:${BASE.port || 80}`]);
  const cut = new Set();
  const sockets = new Map();
  via.server.prependListener('request', (req) => {
    const host = new URL(req.url).host;
    sockets.set(req.socket, host);
    if (cut.has(host)) req.socket.destroy();
  });
  await setHome({ prefer: 'tailnet' });
  const { ctx, page } = await context(via, { userAgent: UA.iphone });
  await page.addInitScript((local) => { if (location.host === local) sessionStorage.setItem('deck-moved', '1'); }, LOCAL);
  await page.route('shortcuts:**', (r) => r.abort()).catch(() => {});
  await step('no tunnel: the card looks through Tailscale, says there’s none, and offers the hotspot', async () => {
    await page.goto(`http://${LOCAL}/?k=${KEY}#/albums`);
    await page.waitForSelector('.vgrid .tile', { timeout: 6000 });
    assert.equal(new URL(page.url()).host, LOCAL);
    cut.add(LOCAL);
    for (const [sock, host] of sockets) if (host === LOCAL) sock.destroy();
    await page.waitForSelector('.lost:not([hidden])', { timeout: 15000 });
    await page.waitForFunction(() => /No Tailscale tunnel to it right now\. If the Q2’s with you, turn on your hotspot/.test(document.querySelector('.lost').textContent), null, { timeout: 8000 });
    assert.equal(await page.getAttribute('.lost a.btn.primary', 'href'), 'shortcuts://run-shortcut?name=Deck%20Hotspot');
    await page.click('.lost .btn.primary');
    await page.waitForFunction(() => /Waiting for the Q2 to join your hotspot/.test(document.querySelector('.lost').textContent));
    cut.delete(LOCAL);
    await page.waitForFunction(() => document.querySelector('.lost').hidden, null, { timeout: 8000 });
  });
  await ctx.close();
  via.server.close();
  await setHome({ prefer: 'wifi' });
}

// An icon opened with no way to the Q2 at all: on a secure address (localhost here, a tailnet's HTTPS
// name on a phone) the kept page opens, and the card is up at once, with the hotspot.
{
  const { ctx, page } = await context(through, { userAgent: UA.iphone });
  await step('opened with no connection: the kept page, and the hotspot card at once', async () => {
    await page.goto(`${BASE.origin}/?k=${KEY}#/albums`);
    await page.waitForSelector('.vgrid .tile', { timeout: 6000 });
    await page.waitForFunction(() => navigator.serviceWorker?.controller, null, { timeout: 6000 }).catch(() => page.reload());
    await page.waitForFunction(() => navigator.serviceWorker?.controller, null, { timeout: 6000 });
    await page.reload(); // every file kept
    await page.waitForSelector('.vgrid .tile', { timeout: 6000 });
    await ctx.setOffline(true);
    const t0 = Date.now();
    await page.reload();
    await page.waitForSelector('.lost:not([hidden])', { timeout: 12000 });
    const up = Date.now() - t0;
    assert.ok(up < 9000, `card after ${up} ms`); // the kept page after 4 s, the card as it finds no Q2
    await page.waitForFunction(() => /No Tailscale tunnel to it right now/.test(document.querySelector('.lost').textContent), null, { timeout: 6000 });
    assert.equal(await page.getAttribute('.lost a.btn.primary', 'href'), 'shortcuts://run-shortcut?name=Deck%20Hotspot');
    await ctx.setOffline(false);
    await page.waitForFunction(() => document.querySelector('.lost').hidden, null, { timeout: 10000 });
  });
  await ctx.close();
}
rmSync(`${CARD}/.tailscale`, { recursive: true, force: true });
rmSync('/tmp/deckdev/resolv.conf', { force: true });

await browser.close();
through.server.close();
refusing.server.close();
noTailnet.server.close();
const csp = errors.filter((e) => /Content Security Policy|CSP/i.test(e));
if (errors.length) console.log(errors.join('\n'));
if (csp.length) failed++;
console.log(failed ? `${failed} failed` : 'all passed');
process.exit(failed ? 1 : 0);
