// Captures the live Onyx pages the film uses, at 2x for sharp zooms, and
// records the box of each element the camera moves to (assets/capture/boxes.json).
// Read-only public pages; nothing is signed or submitted.
import { chromium } from 'playwright';
import fs from 'node:fs';

const BASE = 'https://onyx.testnets.gno.land';
const LIN = '/r/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/lineage/v2';
const CHILD = 'gno.land/r/g1pq6pxhgxk2uw5shg5le6glfydpxcu74k0zh069/sinopia/core';
const PARENT = 'gno.land/r/g19dzk54hhsdc3gllpksuj6gu4a3e6fl8cr6rn4w/sinopia/core';

const pages = [
  { name: 'child', url: BASE + CHILD.slice(8), find: { notice: 'Read the code before' } },
  { name: 'parent', url: BASE + PARENT.slice(8), find: { notice: 'Read the code before' } },
  { name: 'record', url: BASE + LIN + ':' + CHILD, find: {
      notice: 'Read the code before', derived: 'Derived from', fork: 'fork:', fp: 'agreed by 1 reader',
      admin: 'admin.gno:26', fees: 'admin.gno:28', recompute: 'Recompute:' } },
  { name: 'home', url: BASE + LIN, find: { notice: 'Read the code before', declare: 'Declare your parent', importline: 'import lineage', declarecall: 'lineage.Declare', recent: 'Recent' } },
];

fs.mkdirSync('assets/capture', { recursive: true });
const boxes = {};
const browser = await chromium.launch();
for (const p of pages) {
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 }, deviceScaleFactor: 2, colorScheme: 'dark' });
  await page.goto(p.url, { waitUntil: 'networkidle' });
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(600);
  const out = `assets/capture/${p.name}.png`;
  await page.screenshot({ path: out, fullPage: true });
  const size = await page.evaluate(() => ({ w: document.documentElement.scrollWidth, h: document.documentElement.scrollHeight }));
  boxes[p.name] = { url: p.url, file: out, size, scale: 2, at: new Date().toISOString(), el: {} };
  for (const [k, txt] of Object.entries(p.find)) {
    const loc = page.getByText(txt, { exact: false }).first();
    try {
      const b = await loc.boundingBox({ timeout: 3000 });
      // bounding boxes are viewport-relative; add scroll to get page coordinates
      const sy = await page.evaluate(() => window.scrollY);
      if (b) boxes[p.name].el[k] = { x: b.x, y: b.y + sy, w: b.width, h: b.height };
    } catch { boxes[p.name].el[k] = null; }
  }
  console.log(p.name, size, Object.keys(boxes[p.name].el).filter(k => boxes[p.name].el[k]).join(','));
  await page.close();
}
await browser.close();
fs.writeFileSync('assets/capture/boxes.json', JSON.stringify(boxes, null, 2));
