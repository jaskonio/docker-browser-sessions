import { chromium } from 'playwright';

// El hub corre en :4444 y la versión viaja como query param.
// Debe estar en browsers.json: "playwright": { "1.60.0": { ... } }
const HUB_URL = 'ws://localhost:4444/?version=1.60.0-vnc';

async function main() {
  console.log(`Connecting to ${HUB_URL} ...`);
  const browser = await chromium.connect(HUB_URL, {
    headers: {
      'X-Session-Name': 'demo-playwright-vnc',
      'X-Session-Group': 'examples',
      // playwright run-server reads this header to set browser launch options.
      // headless:false is required for the browser to render on the Xvfb display
      // that x11vnc is capturing. Without it Chromium runs headless and is invisible in VNC.
      'x-playwright-launch-options': JSON.stringify({
        headless: false,
        args: ['--disable-dev-shm-usage'],
      }),
    },
  });

  const page = await browser.newPage();
  await page.goto('https://marca.com');

  const title = await page.title();
  console.log('Title:', title);

  const heading = await page.locator('h1').textContent();
  console.log('Heading:', heading);

  await new Promise((resolve) => setTimeout(resolve, 20_000)); // wait 5 seconds to see the page in VNC
  
  await browser.close();
  console.log('Done.');
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
