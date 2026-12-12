import { defineConfig, devices } from '@playwright/test';

// Not the apps' default ports, so the tests can run next to a running app.
const portal = '127.0.0.1:18080';
const admin = '127.0.0.1:18081';

// The tests run against the Go binaries in ../bin, with the SPAs embedded and
// the example configuration.
export default defineConfig({
	testDir: 'e2e',
	forbidOnly: !!process.env.CI,
	reporter: process.env.CI ? [['github'], ['list']] : 'list',
	use: { ...devices['Desktop Chrome'], trace: 'retain-on-failure' },
	projects: [
		{ name: 'portal', testMatch: 'portal.spec.ts', use: { baseURL: `http://${portal}` } },
		{ name: 'admin', testMatch: 'admin.spec.ts', use: { baseURL: `http://${admin}` } },
	],
	webServer: [
		{
			command: `../scripts/run-example portal FOYER_LISTEN=${portal}`,
			url: `http://${portal}/healthz`,
			reuseExistingServer: false,
		},
		{
			command: `../scripts/run-example admin FOYER_UI_LISTEN=${admin}`,
			url: `http://${admin}/healthz`,
			reuseExistingServer: false,
		},
	],
});
