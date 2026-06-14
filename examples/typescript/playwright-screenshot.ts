import { chromium } from 'playwright';
import * as path from 'path';

const HUB_URL = 'ws://localhost:4444/?version=1.60.0';

// Navega a cada URL y guarda un screenshot en ./screenshots/
const TARGETS = [
  { url: 'https://marca.com', name: 'example' },
  { url: 'https://playwright.dev', name: 'playwright' },
];

async function main() {
  const browser = await chromium.connect(HUB_URL, {
    headers: {
      'X-Session-Name': 'screenshot-batch',
      'X-Session-Group': 'examples',
    },
  });
  const context = await browser.newContext({ viewport: { width: 1280, height: 720 } });

  for (const target of TARGETS) {
    const page = await context.newPage();
    await page.goto(target.url, { waitUntil: 'networkidle' });

    const file = path.resolve(__dirname, `${target.name}.png`);
    await page.screenshot({ path: file, fullPage: true });
    console.log(`Screenshot saved: ${file}`);

    await page.close();
  }

  await browser.close();
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
