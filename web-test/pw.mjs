// Playwright for the scripts here: `npm i playwright` anywhere on NODE_PATH, or PLAYWRIGHT pointing
// at its folder (npx's cache works: PLAYWRIGHT=~/.npm/_npx/<hash>/node_modules/playwright).
// Chromium from CHROMIUM, else /usr/bin/chromium, else Playwright's own.
import { createRequire } from 'node:module';
import { existsSync, readdirSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';

const require = createRequire(import.meta.url);

function find() {
  if (process.env.PLAYWRIGHT) return require(process.env.PLAYWRIGHT);
  try { return require('playwright'); } catch { /* not installed here */ }
  const npx = join(homedir(), '.npm', '_npx');
  for (const dir of existsSync(npx) ? readdirSync(npx) : []) {
    const p = join(npx, dir, 'node_modules', 'playwright');
    if (existsSync(p)) return require(p);
  }
  throw new Error('Playwright not found: npm i playwright, or set PLAYWRIGHT');
}

export const { chromium } = find();
export const executablePath = process.env.CHROMIUM || (existsSync('/usr/bin/chromium') ? '/usr/bin/chromium' : undefined);
