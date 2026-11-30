// Renders the brand PNGs from lockup.html with Playwright (run from video/,
// where playwright is installed): node ../brand/render.mjs
import { chromium } from 'playwright';
import { fileURLToPath, pathToFileURL } from 'node:url';
import path from 'node:path';

const dir = path.dirname(fileURLToPath(import.meta.url));
const page_url = (v) => pathToFileURL(path.join(dir, 'lockup.html')).href + '?v=' + v;
const jobs = [
  { v: 'mark', w: 512, h: 512, out: 'mark-512.png', transparent: true },
  { v: 'lockup', w: 1600, h: 600, out: 'lockup.png' },
  { v: 'card', w: 1200, h: 630, out: 'card.png' },
];
const browser = await chromium.launch();
for (const j of jobs) {
  const page = await browser.newPage({ viewport: { width: j.w, height: j.h }, deviceScaleFactor: 1 });
  await page.goto(page_url(j.v));
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(300);
  await page.screenshot({ path: path.join(dir, j.out), omitBackground: !!j.transparent });
  console.log('wrote', j.out);
  await page.close();
}
await browser.close();
