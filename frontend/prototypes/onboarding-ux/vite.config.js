// PROTOTYPE (throwaway, never merged): Onboarding and dashboard UX on mobile.
import { sveltekit } from '@sveltejs/kit/vite';
import adapter from '@sveltejs/adapter-static';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			adapter: adapter({ fallback: '200.html' }),
			// Split CSP: Kit writes script rules (with the boot-script hash) into a <meta> tag.
			// Everything else comes from the Go header. See server/main.go.
			csp: { mode: 'hash', directives: { 'script-src': ['self'] } }
		})
	]
});
