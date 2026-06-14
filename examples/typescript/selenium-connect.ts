import { WebDriver, Session, Capabilities } from 'selenium-webdriver';
import { Executor, HttpClient } from 'selenium-webdriver/http';

const HUB = 'http://localhost:4444/wd/hub';

// Crea una sesión pasando nombre y grupo como headers HTTP.
// El Builder de selenium-webdriver no soporta headers custom en la creación,
// por eso se usa fetch directamente y se adjunta al driver.
async function createSession(name: string, group = 'default'): Promise<WebDriver> {
  const res = await fetch(`${HUB}/session`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Session-Name': name,
      'X-Session-Group': group,
    },
    body: JSON.stringify({
      capabilities: {
        alwaysMatch: { browserName: 'chrome', browserVersion: '120.0' },
      },
    }),
  });

  if (!res.ok) throw new Error(`Session creation failed: ${res.status} ${await res.text()}`);

  const json = await res.json();
  const sessionId: string = json.value?.sessionId ?? json.sessionId;
  const caps = new Capabilities(json.value?.capabilities ?? {});

  const executor = new Executor(new HttpClient(HUB));
  return new WebDriver(Promise.resolve(new Session(sessionId, caps)), executor);
}

async function main() {
  const driver = await createSession('demo-selenium', 'examples');

  try {
    await driver.get('https://example.com');

    const title = await driver.getTitle();
    console.log('Title:', title);
  } finally {
    // DELETE /wd/hub/session/:id → el hub para y elimina el container
    await driver.quit();
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
