import { expect, test, type Page } from '@playwright/test';

const background = (page: Page) =>
	page.evaluate(() => {
		const context = document.createElement('canvas').getContext('2d')!;
		context.fillStyle = getComputedStyle(document.body).backgroundColor;
		context.fillRect(0, 0, 1, 1);
		return context.getImageData(0, 0, 1, 1).data[0];
	});

// The browser prefers light, so dark comes from the app and not from the device.
test.use({ colorScheme: 'light' });

test('is dark by default, and keeps a Member on light mode once chosen', async ({ page }) => {
	await page.goto('/');
	const toggle = page.getByRole('button', { name: 'Use light mode' });
	await expect(toggle).toBeVisible();
	expect(await background(page)).toBeLessThan(40);

	await toggle.click();
	expect(await background(page)).toBeGreaterThan(220);

	await page.reload();
	await expect(page.getByRole('button', { name: 'Use dark mode' })).toBeVisible();
	expect(await background(page)).toBeGreaterThan(220);
});

test('opens the sidebar by keyboard and returns focus when it closes', async ({ page }) => {
	await page.goto('/');
	const open = page.getByRole('button', { name: 'Open menu' });
	await open.focus();
	await page.keyboard.press('Enter');
	const sidebar = page.getByRole('dialog', { name: 'Foyer' });
	await expect(sidebar).toBeInViewport({ ratio: 1 });
	expect((await sidebar.boundingBox())!.x).toBe(0);

	await page.keyboard.press('Escape');
	await expect(sidebar).toBeHidden();
	await expect(open).toBeFocused();
});
