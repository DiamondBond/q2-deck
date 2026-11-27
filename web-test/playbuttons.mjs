// Every round Play button, shot at 3× and measured: is the disc round, and where does the triangle
// sit in it? The triangle's box should sit right of the disc's centre by about a tenth of its width
// (optical centring), its area's centroid a little left of it.
//
//   node web-test/playbuttons.mjs     (DECK_URL, DECK_KEY as for shots.mjs; shots in /tmp/opencode/play)
import { readFileSync, mkdirSync } from 'node:fs';
import { chromium, executablePath } from './pw.mjs';

const BASE = process.env.DECK_URL || 'http://localhost:8030';
const KEY = process.env.DECK_KEY || JSON.parse(readFileSync('/tmp/deckdev/.deck/config.json', 'utf8')).web_key;
const OUT = '/tmp/opencode/play';
mkdirSync(OUT, { recursive: true });
const browser = await chromium.launch({ executablePath });

async function measure(page, selector, name) {
  const el = page.locator(selector).first();
  await el.scrollIntoViewIfNeeded();
  const png = await el.screenshot({ path: `${OUT}/${name}.png`, animations: 'disabled' });
  const r = await page.evaluate(async ([b64, sel]) => {
    const img = new Image();
    img.src = `data:image/png;base64,${b64}`;
    await img.decode();
    const c = document.createElement('canvas');
    c.width = img.width;
    c.height = img.height;
    const x = c.getContext('2d');
    x.drawImage(img, 0, 0);
    const d = x.getImageData(0, 0, c.width, c.height).data;
    const box = document.querySelector(sel).getBoundingClientRect();
    // The glyph: pixels near the icon's colour.
    const ink = getComputedStyle(document.querySelector(sel)).color.match(/\d+/g).map(Number);
    let minX = 1e9;
    let maxX = -1;
    let sum = 0;
    let n = 0;
    for (let y = 0; y < c.height; y++) {
      for (let i = 0; i < c.width; i++) {
        const p = (y * c.width + i) * 4;
        const dist = Math.abs(d[p] - ink[0]) + Math.abs(d[p + 1] - ink[1]) + Math.abs(d[p + 2] - ink[2]);
        const cx = i - c.width / 2;
        const cy = y - c.height / 2;
        // Only inside the disc, away from its rim.
        if (dist < 60 && Math.hypot(cx, cy) < c.width * 0.42) {
          minX = Math.min(minX, i);
          maxX = Math.max(maxX, i);
          sum += i;
          n++;
        }
      }
    }
    const w = maxX - minX + 1;
    return {
      css: `${box.width}×${box.height}`,
      round: Math.abs(box.width - box.height) < 0.01 && Number.isInteger(box.width),
      glyphW: w,
      gapL: minX,
      gapR: c.width - 1 - maxX,
      boxShift: +((((minX + maxX) / 2 - (c.width - 1) / 2) / w)).toFixed(3),
      centroidShift: +(((sum / n - (c.width - 1) / 2) / w)).toFixed(3),
    };
  }, [png.toString('base64'), selector]);
  console.log(name.padEnd(14), JSON.stringify(r));
  return r;
}

const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 3, colorScheme: 'dark' });
const page = await ctx.newPage();
await page.goto(`${BASE}/?k=${KEY}`);
await page.waitForSelector('.vgrid .tile');
await page.evaluate(() => fetch('/api/cmd', { method: 'POST', headers: { 'X-Q2': '1', 'Content-Type': 'application/json' }, body: '{"op":"pause"}' }));
await page.waitForFunction(() => document.body.dataset.status !== 'playing');
await measure(page, '#barPlay', 'bar');
await page.locator('.vgrid .tile').first().hover();
await measure(page, '.vgrid .tile-play', 'tile');
await page.goto(`${BASE}/#/search`);
await page.locator('#sideSearch').fill('pink');
await page.waitForSelector('.top-play');
await page.mouse.move(0, 0);
await measure(page, '.top-play', 'top-result');
await page.click('#barArt');
await page.waitForSelector('#np.open');
await page.waitForTimeout(600);
await measure(page, '#npPlay', 'now-playing');
await ctx.close();

const phone = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true, colorScheme: 'light' });
const p2 = await phone.newPage();
await p2.goto(`${BASE}/?k=${KEY}`);
await p2.waitForSelector('.section-link');
await measure(p2, '#miniPlay', 'mini');
await phone.close();
await browser.close();
