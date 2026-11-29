// Record the film in real time (the whole film is f(t), so playback is deterministic).
// Writes raw-v3/film.webm and raw/offset.json (seconds between the video's first frame and film t=0).
const fs = require('fs'), path = require('path');
const { chromium } = require('/home/lakshaya/pwtest/node_modules/playwright');
const cache = path.join(process.env.HOME, '.cache/ms-playwright');
const dirs = fs.readdirSync(cache).filter(d => /^chromium-\d+$/.test(d)).sort((a, b) => +b.split('-')[1] - +a.split('-')[1]);
let exe = null;
for (const d of dirs) { const p = path.join(cache, d, 'chrome-linux64/chrome'); if (fs.existsSync(p)) { exe = p; break; } }
const TOTAL = parseFloat(process.argv[2] || '180');
(async () => {
  const raw = path.join(__dirname, 'raw-v3'); fs.rmSync(raw, { recursive: true, force: true }); fs.mkdirSync(raw);
  const browser = await chromium.launch({ executablePath: exe, args: ['--no-sandbox', '--disable-dev-shm-usage', '--allow-file-access-from-files'] });
  const context = await browser.newContext({ viewport: { width: 1920, height: 1080 }, recordVideo: { dir: raw, size: { width: 1920, height: 1080 } } });
  const page = await context.newPage();
  const tPage = Date.now();
  await page.goto('file://' + path.join(__dirname, 'film-v3.html'));
  await page.waitForFunction(() => window.__filmReady === true);
  await page.waitForTimeout(600);
  const tFilm = Date.now();
  await page.evaluate(() => window.__startFilm());
  await page.waitForTimeout((TOTAL + 0.6) * 1000);
  const video = page.video();
  await context.close();
  const src = await video.path();
  fs.renameSync(src, path.join(raw, 'film.webm'));
  fs.writeFileSync(path.join(raw, 'offset.json'), JSON.stringify({ offset: (tFilm - tPage) / 1000 }));
  await browser.close();
  console.log('recorded, film t=0 is', (tFilm - tPage) / 1000, 's into the video');
})().catch(e => { console.error(e); process.exit(1); });
