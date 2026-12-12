// PROTOTYPE: open Dialog, Popover, Select and a toast under the split CSP in Chromium, Firefox and WebKit,
// walk every screen and variant, record CSP violations and console errors, and save phone-sized screenshots.
// Needs the Go server running: `bun run serve` (or `bun run serve:strict`).
import { chromium, firefox, webkit } from 'playwright';
import { mkdirSync } from 'node:fs';

const base = process.env.BASE ?? 'http://127.0.0.1:8787';
const shots = process.env.SHOTS ?? 'screenshots';
mkdirSync(shots, { recursive: true });
const screens = ['/invite', '/open-in-browser', '/passkey', '/idp/add-passkey', '/welcome-back', '/media-password', '/done', '/dashboard'];
const results = {};

for (const [name, type] of Object.entries({ chromium, firefox, webkit })) {
	let browser;
	try { browser = await type.launch(); } catch (e) { results[name] = { error: e.message.split('\n')[0] }; continue; }
	const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: name !== 'firefox', hasTouch: true });
	const page = await ctx.newPage();
	const errors = [];
	page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
	page.on('pageerror', (e) => errors.push(String(e)));
	const r = (results[name] = { opened: {}, violations: [], errors });

	await page.goto(base + '/csp');
	await page.waitForSelector('[data-testid=dialog]');
	const open = async (id, sel) => {
		await page.click(`[data-testid=${id}]`);
		r.opened[id] = await page.locator(sel).first().isVisible({ timeout: 3000 }).catch(() => false);
		await page.screenshot({ path: `${shots}/${name}-csp-${id}.png` });
		await page.keyboard.press('Escape');
		await page.waitForTimeout(300);
	};
	await open('dialog', '[data-slot=dialog-content]');
	await open('popover', '[data-slot=popover-content]');
	await open('select', '[data-slot=select-content]');
	await open('toast', '[data-slot=toast]');
	r.adoptedSheets = await page.evaluate(() => document.adoptedStyleSheets.length);
	r.violations.push(...(await page.evaluate(() => window.__csp)));

	for (const v of name === 'chromium' ? ['A', 'B', 'C'] : ['A']) {
		for (const s of screens) {
			// Fresh document per screen: in-memory state resets, which is fine for screenshots.
			await page.goto(`${base}${s}?variant=${v}`);
			await page.waitForTimeout(400);
			await page.screenshot({ path: `${shots}/${name}-${v}${s.replaceAll('/', '-')}.png`, fullPage: true });
			r.violations.push(...(await page.evaluate(() => window.__csp)));
		}
	}
	await browser.close();
}
console.log(JSON.stringify(results, null, 1));
