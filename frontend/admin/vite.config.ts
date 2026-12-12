import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			// The Go binary serves this page for every route it has no file for.
			adapter: adapter({ fallback: '200.html' }),
			// Only script-src goes in the page's meta tag, with the hash of the inline boot
			// script. The Go server sends the other directives in a header.
			csp: { mode: 'hash', directives: { 'script-src': ['self'] } },
		}),
		svelteTesting(),
	],
	test: {
		environment: 'happy-dom',
		include: ['src/**/*.test.ts'],
	},
});
