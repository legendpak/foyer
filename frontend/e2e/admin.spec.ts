import { expect, test } from '@playwright/test';

test('boots the app', async ({ page }) => {
	await page.goto('/');
	await expect(page).toHaveTitle('Foyer Admin');
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Foyer Admin');
});

test('answers a client route with the app', async ({ page }) => {
	const response = await page.goto('/no/such/page');
	expect(response?.status()).toBe(200);
	// The client router shows its own error page, so the app did start.
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('404');
});
