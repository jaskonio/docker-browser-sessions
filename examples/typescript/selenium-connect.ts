import { Builder, Browser, By, until } from 'selenium-webdriver';

// El hub escucha en :4444/wd/hub y usa el capabilities body
// para elegir qué imagen Docker lanzar (mapeado en browsers.json).
const HUB_URL = 'http://localhost:4444/wd/hub';

async function main() {
  const driver = await new Builder()
    .forBrowser(Browser.CHROME)
    .usingServer(HUB_URL)
    .build();

  try {
    await driver.get('https://example.com');

    const title = await driver.getTitle();
    console.log('Title:', title);

    const heading = await driver.findElement(By.css('h1'));
    await driver.wait(until.elementIsVisible(heading), 5000);
    console.log('Heading:', await heading.getText());
  } finally {
    // DELETE /wd/hub/session/:id → el hub para y elimina el container
    await driver.quit();
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
