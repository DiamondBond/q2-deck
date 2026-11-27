// Draws web/apple-touch-icon.png (180, full square: iOS rounds it), web/icon-192.png and
// web/icon-512.png from web/icon.svg.   node web-test/icons.mjs
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { chromium, executablePath } from './pw.mjs';

const web = fileURLToPath(new URL('../web/', import.meta.url));
const svg = readFileSync(`${web}icon.svg`, 'utf8');
const square = svg.replace(/<rect width="64" height="64" rx="14"/, '<rect width="64" height="64"');

const browser = await chromium.launch({ executablePath });
const page = await browser.newPage();
for (const [name, size, art] of [['apple-touch-icon.png', 180, square], ['icon-192.png', 192, svg], ['icon-512.png', 512, svg]]) {
  await page.setViewportSize({ width: size, height: size });
  await page.setContent(`<style>html,body{margin:0;background:transparent}svg{display:block;width:${size}px;height:${size}px}</style>${art}`);
  await page.screenshot({ path: `${web}${name}`, omitBackground: true });
}
await browser.close();
