import { expect, test } from '@playwright/test';

test('demo flow: generate, map, trip, quality, export', async ({ page }) => {
  await page.goto('/#/');

  const acceptCookies = page.getByRole('button', { name: 'Принять' });
  if (await acceptCookies.isVisible().catch(() => false)) {
    await acceptCookies.click();
  }

  await page.getByRole('button', { name: 'Сгенерировать демо' }).click();

  // The scenario id appears only after create + start + first state fetch.
  await expect(page.locator('aside').getByText(/scn_[a-f0-9]+/)).toBeVisible({
    timeout: 90_000,
  });
  await expect(page.locator('g[data-vehicle-id]')).toHaveCount(100, { timeout: 30_000 });

  // Jump to the end of the generated window so every incident is visible.
  const timeline = page.locator('input[type="range"]');
  await timeline.evaluate((element) => {
    const input = element as HTMLInputElement;
    input.value = input.max;
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });

  const deviationCard = page
    .locator('aside button')
    .filter({ hasText: 'Сход с маршрута' })
    .first();
  await expect(deviationCard).toBeVisible();
  await deviationCard.click();

  await page.getByRole('button', { name: 'Открыть рейс' }).click();
  await expect(page).toHaveURL(/#\/trip\//);
  await expect(page.getByText('Незачёт').first()).toBeVisible();

  await page.goto('/#/quality');
  await expect(page.getByText('Precision', { exact: true })).toBeVisible();
  await expect(page.getByText('Совпало / 4')).toBeVisible();
  await expect(page.getByText('1.00').first()).toBeVisible();

  await page.goto('/#/reports');
  await expect(page.locator('table tbody tr').first()).toBeVisible();
  await expect(page.locator('a[href*="/api/reports/trips.csv"]').first()).toBeVisible();
});
