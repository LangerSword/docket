// Render chosen moments of the film as PNGs, to look at before recording anything.
// usage: node stills-v3.cjs 5 12 20 ...   (seconds). Output: stills/s<seconds>.png
const fs = require('fs'), path = require('path');
const { chromium } = require('/home/lakshaya/pwtest/node_modules/playwright');
const cache = path.join(process.env.HOME, '.cache/ms-playwright');
const dirs = fs.readdirSync(cache).filter(d => /^chromium-\d+$/.test(d)).sort((a, b) => +b.split('-')[1] - +a.split('-')[1]);
let exe = null;
for (const d of dirs) { const p = path.join(cache, d, 'chrome-linux64/chrome'); if (fs.existsSync(p)) { exe = p; break; } }
(async () => {
  const browser = await chromium.launch({ executablePath: exe, args: ['--no-sandbox', '--disable-dev-shm-usage', '--allow-file-access-from-files'] });
  const page = await browser.newPage({ viewport: { width: 1920, height: 1080 } });
  await page.goto('file://' + path.join(__dirname, 'film-v3.html'));
  await page.waitForFunction(() => window.__filmReady === true);
  fs.mkdirSync(path.join(__dirname, 'stills-v3'), { recursive: true });
  for (const s of process.argv.slice(2)) {
    await page.evaluate(t => { window.__render(t); }, parseFloat(s));
    await page.waitForTimeout(150);
    await page.screenshot({ path: path.join(__dirname, 'stills-v3', `s${s}.png`) });
  }
  await browser.close();
})().catch(e => { console.error(e); process.exit(1); });
