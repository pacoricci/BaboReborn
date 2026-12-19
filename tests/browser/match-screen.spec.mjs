import { test, expect } from '@playwright/test';
import { build } from 'vite';
import solid from 'vite-plugin-solid';
import { fileURLToPath } from 'node:url';

async function mountScreen(page) {
  const bundle = await build({
    configFile: false,
    plugins: [solid()],
    logLevel: 'silent',
    build: {
      write: false,
      lib: {
        entry: fileURLToPath(new URL('./fixtures/match-screen.ts', import.meta.url)),
        formats: ['es'],
      },
    },
  });
  const script = bundle[0].output.find((entry) => entry.type === 'chunk').code;
  const css = bundle[0].output.find((entry) => entry.fileName.endsWith('.css')).source;
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  await page.route('**/screen-regression', (route) =>
    route.fulfill({
      contentType: 'text/html',
      body: `<!doctype html><style>${css}</style>
        <aside style="position:fixed;top:0;right:0;z-index:10">
          <button id="eliminate">Eliminate</button>
          <button id="finish">Finish round</button>
          <button id="advance">Advance round</button>
        </aside>
        <div id="screen"></div><script type="module" src="/screen-regression.js"></script>`,
    }),
  );
  await page.route('**/screen-regression.js', (route) =>
    route.fulfill({ contentType: 'text/javascript', body: script }),
  );
  await page.goto('/screen-regression');
  return errors;
}

test('winner presentation survives clearing results at the next map installation', async ({
  page,
}) => {
  const errors = await mountScreen(page);
  for (let round = 0; round < 2; round++) {
    await page.getByRole('button', { name: 'Finish round', exact: true }).click();
    await expect(page.locator('#standings')).toBeVisible();
    await expect(page.locator('#result-summary')).toHaveText('Player 1 wins · 50 points');
    await page.getByRole('button', { name: 'Next spawn equipment' }).click();
    await expect(page.getByRole('radio', { name: 'SMG', exact: true })).toBeFocused();
    await expect(page.getByRole('button', { name: 'View results' })).toBeVisible();
    await expect(page.locator('#join')).toBeHidden();
    await page.getByRole('button', { name: 'Advance round', exact: true }).click();
    await expect(page.locator('#standings')).toBeHidden();
    await expect(page.locator('#title')).toHaveText('Match menu');
    expect(errors).toEqual([]);
  }
});

test('respawn instructions and actions stay in view when changing loadout and settings', async ({
  page,
}) => {
  const errors = await mountScreen(page);
  await page.getByRole('button', { name: 'Eliminate' }).click();
  const resume = page.getByRole('button', { name: 'Back to arena' });
  await expect(resume).toBeVisible();
  await expect(page.locator('#notice')).toContainText('press Left mouse');
  await expect(page.locator('.loadout-images img')).toHaveCount(2);
  await page.getByRole('button', { name: 'Loadout' }).click();
  const back = page.getByRole('button', { name: 'Back', exact: true });
  await expect(page.getByRole('radio', { name: 'Mini Bot' })).toBeInViewport({ ratio: 1 });
  await page.setViewportSize({ width: 390, height: 640 });
  await page.getByRole('radio', { name: 'Mini Bot' }).check();
  await expect(page.locator('.spawn-summary')).toContainText('Next spawn · SMG / Mini Bot');
  await expect(back).toBeInViewport({ ratio: 1 });
  await expect(resume).toBeInViewport({ ratio: 1 });
  await back.click();
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByRole('tab', { name: 'Controls' }).click();
  await page.getByRole('button', { name: 'Reset controls' }).scrollIntoViewIfNeeded();
  await expect(back).toBeInViewport({ ratio: 1 });
  await expect(resume).toBeInViewport({ ratio: 1 });
  await page.getByRole('tab', { name: 'HUD' }).click();
  await expect(page.getByRole('slider', { name: 'Crosshair size' })).toBeInViewport({ ratio: 1 });
  expect(errors).toEqual([]);
});
