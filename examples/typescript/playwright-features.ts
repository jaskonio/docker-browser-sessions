import { chromium, Browser, BrowserContext, Page } from 'playwright';

const HUB_URL = 'ws://localhost:4444/?version=1.60.0';

// ─── helpers ────────────────────────────────────────────────────────────────

function label(tag: string) {
  return (msg: string) => console.log(`[${tag}] ${msg}`);
}

async function newSession(tag: string): Promise<{ browser: Browser; ctx: BrowserContext; page: Page }> {
  const log = label(tag);
  log(`connecting…`);
  const browser = await chromium.connect(HUB_URL, {
    headers: {
      'X-Session-Name': tag,
      'X-Session-Group': 'features-demo',
    },
  });
  const ctx = await browser.newContext({
    viewport: { width: 1280, height: 720 },
    permissions: ['camera', 'microphone', 'geolocation'],
    geolocation: { latitude: 40.4168, longitude: -3.7038 }, // Madrid
  });
  const page = await ctx.newPage();
  log('session ready');
  return { browser, ctx, page };
}

// ─── feature demos ──────────────────────────────────────────────────────────

async function demoConsoleLogs(tag: string): Promise<void> {
  const log = label(tag);
  const { browser, page } = await newSession(tag);
  const captured: string[] = [];

  page.on('console', (msg) => {
    captured.push(`[${msg.type()}] ${msg.text()}`);
  });
  page.on('pageerror', (err) => {
    captured.push(`[pageerror] ${err.message}`);
  });

  await page.goto('https://marca.com');
  await page.evaluate(() => {
    console.log('hello from page');
    console.warn('this is a warning');
    console.error('this is an error');
    console.info('info message', { key: 'value' });
  });

  // Give the event loop a tick to flush console events
  await page.waitForTimeout(200);

  log(`captured ${captured.length} console messages:`);
  captured.forEach((m) => log(`  ${m}`));

  await browser.close();
  log('done ✓');
}

async function demoNetworkRequests(tag: string): Promise<void> {
  const log = label(tag);
  const { browser, page } = await newSession(tag);
  const requests: string[] = [];
  const responses: string[] = [];

  // Listen to every request / response
  page.on('request', (req) => {
    requests.push(`${req.method()} ${req.url()}`);
  });
  page.on('response', (res) => {
    responses.push(`${res.status()} ${res.url()}`);
  });

  // Intercept and mock an API call
  await page.route('**/api/**', async (route) => {
    log(`intercepted: ${route.request().url()} → mocked 200`);
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ mocked: true, ts: Date.now() }),
    });
  });

  await page.goto('https://httpbin.org/html');
  await page.waitForTimeout(500);

  log(`requests fired: ${requests.length}`);
  requests.slice(0, 5).forEach((r) => log(`  → ${r}`));
  log(`responses received: ${responses.length}`);
  responses.slice(0, 3).forEach((r) => log(`  ← ${r}`));

  await browser.close();
  log('done ✓');
}

async function demoCameraAccess(tag: string): Promise<void> {
  const log = label(tag);
  const { browser, ctx, page } = await newSession(tag);

  // Provide a fake camera / mic stream so enumerateDevices actually returns entries
  await ctx.addInitScript(() => {
    // Stub getUserMedia to resolve immediately
    Object.defineProperty(navigator.mediaDevices, 'getUserMedia', {
      value: () =>
        Promise.resolve({
          getTracks: () => [],
          getVideoTracks: () => [{ kind: 'video', label: 'fake camera', stop: () => {} }],
          getAudioTracks: () => [],
        } as unknown as MediaStream),
      writable: false,
    });
  });

  await page.goto('about:blank');

  const devices = await page.evaluate(async () => {
    const stream = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
    const videoTrack = stream.getVideoTracks()[0];
    const allDevices = await navigator.mediaDevices.enumerateDevices();
    return {
      userMediaGranted: !!videoTrack,
      trackLabel: videoTrack?.label ?? 'n/a',
      deviceCount: allDevices.length,
      kinds: [...new Set(allDevices.map((d) => d.kind))],
    };
  });

  log(`getUserMedia granted: ${devices.userMediaGranted}`);
  log(`track label: ${devices.trackLabel}`);
  log(`enumerateDevices count: ${devices.deviceCount} kinds: ${devices.kinds.join(', ')}`);

  // Also verify geolocation
  const geo = await page.evaluate(
    () =>
      new Promise<{ lat: number; lng: number }>((resolve, reject) =>
        navigator.geolocation.getCurrentPosition(
          (pos) => resolve({ lat: pos.coords.latitude, lng: pos.coords.longitude }),
          reject,
          { timeout: 3000 },
        ),
      ),
  );
  log(`geolocation: lat=${geo.lat.toFixed(4)}, lng=${geo.lng.toFixed(4)}`);

  await browser.close();
  log('done ✓');
}

async function demoStorageAndCookies(tag: string): Promise<void> {
  const log = label(tag);
  const { browser, ctx, page } = await newSession(tag);

  await page.goto('https://marca.com');

  // localStorage
  await page.evaluate(() => {
    localStorage.setItem('hub_test', JSON.stringify({ ok: true, ts: Date.now() }));
  });
  const stored = await page.evaluate(() => localStorage.getItem('hub_test'));
  log(`localStorage: ${stored}`);

  // sessionStorage
  await page.evaluate(() => sessionStorage.setItem('session_key', 'session_value'));
  const sess = await page.evaluate(() => sessionStorage.getItem('session_key'));
  log(`sessionStorage: ${sess}`);

  // Cookies
  await ctx.addCookies([
    { name: 'hub_cookie', value: 'playwright_test', domain: 'marca.com', path: '/' },
  ]);
  const cookies = await ctx.cookies('https://marca.com');
  const c = cookies.find((x) => x.name === 'hub_cookie');
  log(`cookie set: ${c?.name}=${c?.value}`);

  await browser.close();
  log('done ✓');
}

async function demoPagePerformance(tag: string): Promise<void> {
  const log = label(tag);
  const { browser, page } = await newSession(tag);

  await page.goto('https://marca.com', { waitUntil: 'networkidle' });

  const metrics = await page.evaluate(() => {
    const [nav] = performance.getEntriesByType('navigation') as PerformanceNavigationTiming[];
    const paint = performance.getEntriesByType('paint');
    return {
      domContentLoaded: Math.round(nav.domContentLoadedEventEnd - nav.startTime),
      load: Math.round(nav.loadEventEnd - nav.startTime),
      firstPaint: Math.round(paint.find((p) => p.name === 'first-paint')?.startTime ?? 0),
      firstContentfulPaint: Math.round(
        paint.find((p) => p.name === 'first-contentful-paint')?.startTime ?? 0,
      ),
      transferSize: nav.transferSize,
    };
  });

  log(`DOMContentLoaded: ${metrics.domContentLoaded}ms`);
  log(`Load:             ${metrics.load}ms`);
  log(`First Paint:      ${metrics.firstPaint}ms`);
  log(`FCP:              ${metrics.firstContentfulPaint}ms`);
  log(`Transfer size:    ${metrics.transferSize} bytes`);

  await browser.close();
  log('done ✓');
}

// ─── main: run all 5 sessions concurrently ──────────────────────────────────

async function main() {
  console.log('=== Launching 5 concurrent Playwright sessions ===\n');
  const start = Date.now();

  const results = await Promise.allSettled([
    demoConsoleLogs('session-1:console'),
    demoNetworkRequests('session-2:network'),
    demoCameraAccess('session-3:camera'),
    demoStorageAndCookies('session-4:storage'),
    demoPagePerformance('session-5:perf'),
  ]);

  console.log(`\n=== Results (${Date.now() - start}ms total) ===`);
  results.forEach((r, i) => {
    if (r.status === 'fulfilled') {
      console.log(`  session-${i + 1}: ✓ OK`);
    } else {
      console.error(`  session-${i + 1}: ✗ FAILED — ${r.reason?.message ?? r.reason}`);
    }
  });
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
