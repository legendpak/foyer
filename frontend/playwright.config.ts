import { defineConfig, devices } from '@playwright/test';

// Not the apps' default ports, so the tests can run next to a running app.
const portal = '127.0.0.1:18080';
const admin = '127.0.0.1:18081';

// WebKit runs only in CI, because Playwright's build doesn't start on every Linux.
const browsers = {
	chromium: devices['Desktop Chrome'],
	firefox: devices['Desktop Firefox'],
	...(process.env.CI ? { webkit: devices['Desktop Safari'] } : {}),
};

// The tests run against the Go binaries in ../bin, with the SPAs embedded.
export default defineConfig({
	testDir: 'e2e',
	forbidOnly: !!process.env.CI,
	reporter: process.env.CI ? [['github'], ['list']] : 'list',
	use: { trace: 'retain-on-failure' },
	projects: Object.entries(browsers).flatMap(([browser, device]) => [
		{
			name: `portal ${browser}`,
			testIgnore: 'admin.spec.ts',
			use: { ...device, baseURL: `http://${portal}` },
		},
		{
			name: `admin ${browser}`,
			testIgnore: 'portal.spec.ts',
			use: { ...device, baseURL: `http://${admin}` },
		},
	]),
	webServer: [
		{
			command: '../bin/portal',
			env: { FOYER_LISTEN: portal },
			url: `http://${portal}/healthz`,
			reuseExistingServer: false,
		},
		{
			command: '../bin/admin',
			env: { FOYER_UI_LISTEN: admin },
			url: `http://${admin}/healthz`,
			reuseExistingServer: false,
		},
	],
});
