import { expect, test, type Page } from '@playwright/test';

/** Everything the browser blocked or logged as an error, from before the page's first byte. */
async function watch(page: Page) {
	const problems: string[] = [];
	page.on('console', (message) => {
		if (message.type() === 'error') problems.push(`console: ${message.text()}`);
	});
	page.on('pageerror', (error) => problems.push(`page: ${error.message}`));
	await page.exposeFunction('reportViolation', (violation: string) => {
		problems.push(`csp: ${violation}`);
	});
	await page.addInitScript(() => {
		document.addEventListener('securitypolicyviolation', (event) => {
			const { reportViolation } = window as unknown as { reportViolation(text: string): void };
			reportViolation(`${event.effectiveDirective} blocked ${event.blockedURI} ${event.sample}`);
		});
	});
	return problems;
}

test('the shell and every kind of popup break no CSP rule', async ({ page }) => {
	const problems = await watch(page);
	await page.goto('/csp-check');

	await page.getByRole('button', { name: 'Open menu' }).click();
	await expect(page.getByRole('dialog', { name: 'Foyer' })).toBeVisible();
	await page.getByRole('button', { name: 'Close menu' }).click();
	await expect(page.getByRole('dialog')).toBeHidden();

	await page.getByRole('button', { name: 'Open dialog' }).click();
	await expect(page.getByRole('dialog', { name: 'Dialog' })).toBeVisible();
	await page.getByRole('button', { name: 'Close' }).click();
	await expect(page.getByRole('dialog')).toBeHidden();

	await page.getByRole('button', { name: 'Open popover' }).click();
	await expect(page.getByRole('dialog', { name: 'Popover' })).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toBeHidden();

	await page.getByRole('combobox', { name: 'Select' }).click();
	await page.getByRole('option', { name: 'Second' }).click();
	await expect(page.getByRole('combobox', { name: 'Select' })).toHaveText('Second');

	await page.getByRole('button', { name: 'Show toast' }).click();
	const toast = page.getByText("Shown under the app's policy.");
	await expect(toast).toBeVisible();
	const box = await toast.boundingBox();
	expect(box!.y).toBeLessThan(page.viewportSize()!.height / 4);

	await expect(page.getByRole('heading', { name: 'Violations: 0' })).toBeVisible();
	expect(problems).toEqual([]);
});

test('the page rules scripts and nothing else', async ({ page }) => {
	await page.goto('/');
	const meta = page.locator('meta[http-equiv=content-security-policy]');
	await expect(meta).toHaveAttribute('content', /^script-src 'self' 'sha256-[^' ]+'$/);
});

// Without this, a check that never hears violations would pass.
test('the check hears a violation', async ({ page }) => {
	const problems = await watch(page);
	await page.goto('/csp-check');
	await page.getByRole('heading', { level: 1 }).waitFor();
	await page.evaluate(() => {
		const script = document.createElement('script');
		script.textContent = 'window.ran = true';
		const image = document.createElement('img');
		image.src = 'https://example.test/pixel.png';
		document.body.append(script, image);
	});
	await expect(page.getByRole('heading', { name: 'Violations: 2' })).toBeVisible();
	expect(await page.evaluate(() => 'ran' in window)).toBe(false);
	expect(problems).toContainEqual(expect.stringContaining('csp: script-src-elem'));
	expect(problems).toContainEqual(expect.stringContaining('csp: img-src'));
});
