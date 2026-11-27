// Screenshots of Deck's screens at phone, tablet and desktop sizes, light and dark, against a running
// server (DEV.md's simulator), with the page's console errors listed at the end.
//
//   node web-test/shots.mjs [--out docs/screens] [--only phone,desktop] [--themes dark] [--screens albums,np]
//
// DECK_URL (default http://localhost:8030) and DECK_KEY (default: from /tmp/deckdev/.deck/config.json).
import { readFileSync, mkdirSync } from 'node:fs';
import { chromium, executablePath } from './pw.mjs';

const args = Object.fromEntries(process.argv.slice(2).reduce((acc, a, i, all) => {
  if (a.startsWith('--')) acc.push([a.slice(2), all[i + 1]]);
  return acc;
}, []));
const BASE = process.env.DECK_URL || 'http://localhost:8030';
const KEY = process.env.DECK_KEY || JSON.parse(readFileSync('/tmp/deckdev/.deck/config.json', 'utf8')).web_key;
const OUT = args.out || '/tmp/opencode/shots';
mkdirSync(OUT, { recursive: true });

const SIZES = {
  phone: { width: 390, height: 844, deviceScaleFactor: 2, isMobile: true, hasTouch: true },
  phoneSE: { width: 375, height: 812, deviceScaleFactor: 2, isMobile: true, hasTouch: true },
  tablet: { width: 820, height: 1180, deviceScaleFactor: 1, isMobile: true, hasTouch: true },
  tabletL: { width: 1180, height: 820, deviceScaleFactor: 1, isMobile: true, hasTouch: true },
  desktop: { width: 1440, height: 900, deviceScaleFactor: 1 },
  wide: { width: 1920, height: 1080, deviceScaleFactor: 1 },
};
const only = args.only ? args.only.split(',') : ['phone', 'tablet', 'desktop'];
const themes = args.themes ? args.themes.split(',') : ['light', 'dark'];
const screens = args.screens ? args.screens.split(',') : null;
const want = (name) => !screens || screens.includes(name);

const errors = [];
const browser = await chromium.launch({ executablePath });

async function settle(page, ms = 450) {
  await page.waitForTimeout(ms);
  // Pictures in view loaded.
  await page.evaluate(() => Promise.all([...document.images].filter((i) => !i.complete).map((i) => new Promise((r) => { i.onload = i.onerror = r; setTimeout(r, 2500); }))));
  await page.waitForTimeout(150);
}

async function shoot(page, name) {
  await settle(page);
  await page.screenshot({ path: `${OUT}/${name}.png` });
  console.log('shot', name);
}

for (const sizeName of only) {
  for (const theme of themes) {
    const { width, height, ...rest } = SIZES[sizeName];
    const context = await browser.newContext({ viewport: { width, height }, ...rest, colorScheme: theme });
    const page = await context.newPage();
    page.on('console', (m) => { if (m.type() === 'error') errors.push(`[${sizeName}/${theme}] console: ${m.text()}`); });
    page.on('pageerror', (e) => errors.push(`[${sizeName}/${theme}] page: ${e.message}`));
    page.on('response', (r) => { if (r.status() >= 400 && r.status() !== 401) errors.push(`[${sizeName}/${theme}] ${r.status()} ${r.url().replace(BASE, '')}`); });
    const tag = `${sizeName}-${theme}`;
    const phone = SIZES[sizeName].width < 700;

    if (want('pin') && theme === themes[0]) {
      await page.goto(`${BASE}/`);
      await page.waitForSelector('#pin:not([hidden])', { timeout: 8000 }).catch(() => {});
      await shoot(page, `${tag}-pin`);
    }
    await page.goto(`${BASE}/?k=${KEY}`);
    await page.waitForSelector('.page', { timeout: 10000 });
    await page.waitForFunction(() => !document.querySelector('.skeleton'), null, { timeout: 15000 }).catch(() => {});

    if (phone && want('library')) {
      await page.goto(`${BASE}/#/`);
      await shoot(page, `${tag}-library`);
    }
    if (want('albums')) {
      await page.goto(`${BASE}/#/albums`);
      await page.waitForSelector('.vgrid .tile');
      await shoot(page, `${tag}-albums`);
    }
    if (want('album')) {
      // An album with art and several songs.
      const id = await page.evaluate(async () => {
        const r = await fetch('/api/library');
        const lib = await r.json();
        const counts = new Map();
        lib.tracks.forEach((t) => counts.set(t.al, (counts.get(t.al) || 0) + 1));
        const al = lib.albums.find((a, i) => a.art && counts.get(i) >= 9 && a.year) || lib.albums.find((a) => a.art);
        return al.id;
      });
      await page.goto(`${BASE}/#/album/${id}`);
      await page.waitForSelector('.hero');
      await shoot(page, `${tag}-album`);
      if (want('menu')) {
        const more = page.locator('.tracklist .row-more').nth(2);
        if (phone) {
          await page.locator('.tracklist .row-main').nth(2).click({ delay: 600 }).catch(() => {});
          await page.waitForTimeout(100);
          if (!(await page.locator('.sheet').count())) await more.click({ force: true });
        } else {
          await page.locator('.tracklist .row.track').nth(2).hover();
          await more.click();
        }
        await page.waitForSelector('.menu, .sheet');
        await shoot(page, `${tag}-menu`);
        await page.keyboard.press('Escape');
        await page.waitForTimeout(300);
      }
    }
    if (want('artists')) {
      await page.goto(`${BASE}/#/artists`);
      await page.waitForSelector('.artist-row');
      await shoot(page, `${tag}-artists`);
    }
    if (want('artist')) {
      const href = await page.locator('.artist-row').nth(5).getAttribute('href');
      await page.goto(`${BASE}/${href}`);
      await page.waitForSelector('.hero');
      await shoot(page, `${tag}-artist`);
    }
    if (want('songs')) {
      await page.goto(`${BASE}/#/songs`);
      await page.waitForSelector('.row.track');
      await shoot(page, `${tag}-songs`);
    }
    if (want('genres')) {
      await page.goto(`${BASE}/#/genres`);
      await shoot(page, `${tag}-genres`);
    }
    if (want('folders')) {
      await page.goto(`${BASE}/#/folders`);
      await page.waitForSelector('.folder-row, .empty');
      await shoot(page, `${tag}-folders`);
    }
    if (want('search')) {
      await page.goto(`${BASE}/#/search`);
      await page.waitForTimeout(200);
      const input = phone ? page.locator('.search-in') : page.locator('#sideSearch');
      await input.fill('');
      await input.type('pink', { delay: 40 });
      await page.waitForSelector('.top-result');
      await shoot(page, `${tag}-search`);
    }
    if (want('queue')) {
      await page.goto(`${BASE}/#/queue`);
      await page.waitForSelector('.qrow');
      await shoot(page, `${tag}-queue`);
    }
    if (want('settings')) {
      await page.goto(`${BASE}/#/settings`);
      await shoot(page, `${tag}-settings`);
    }
    if (want('panel') && SIZES[sizeName].width >= 1100) {
      await page.goto(`${BASE}/#/albums`);
      await page.click('#barLyrics');
      await page.waitForTimeout(600);
      await shoot(page, `${tag}-panel-lyrics`);
      await page.click('#barQueue');
      await shoot(page, `${tag}-panel-queue`);
      await page.click('#panelClose');
    }
    if (want('q2')) {
      await page.goto(`${BASE}/#/q2`);
      await page.waitForSelector('.device');
      await page.waitForFunction(() => ['live', 'off', 'unsupported'].includes(document.querySelector('.screen')?.dataset.state), null, { timeout: 8000 }).catch(() => {});
      await page.waitForTimeout(600);
      await shoot(page, `${tag}-q2`);
    }
    if (want('np')) {
      await page.goto(`${BASE}/#/albums`);
      await page.waitForTimeout(300);
      await page.click(phone ? '#miniOpen' : '#barArt');
      await page.waitForSelector('#np.open');
      await page.waitForTimeout(900);
      await shoot(page, `${tag}-np`);
      await page.click('#npLyrics');
      await page.waitForTimeout(900);
      await shoot(page, `${tag}-np-lyrics`);
      await page.click('#npQueue');
      await page.waitForTimeout(600);
      await shoot(page, `${tag}-np-queue`);
      await page.click('#npQueue');
      await page.keyboard.press('Escape');
      await page.waitForTimeout(500);
    }
    await context.close();
  }
}
await browser.close();
console.log(errors.length ? `\n${errors.length} errors:\n${[...new Set(errors)].join('\n')}` : '\nNo console errors.');
