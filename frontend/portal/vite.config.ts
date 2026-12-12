import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [
		sveltekit({
			// The Go binary serves this page for every route it has no file for.
			adapter: adapter({ fallback: '200.html' }),
		}),
		svelteTesting(),
	],
	test: {
		environment: 'happy-dom',
		include: ['src/**/*.test.ts'],
	},
});
