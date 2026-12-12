import { render, screen } from '@testing-library/svelte';
import { beforeEach, expect, test } from 'vitest';
import { createRawSnippet, tick } from 'svelte';
import { colorScheme, ColorSchemeToggle } from './color-scheme';
import { AppShell } from './shell';

beforeEach(() => {
	colorScheme.set('dark');
	localStorage.clear();
});

test('is dark until the Member chooses light, and remembers the choice', async () => {
	const children = createRawSnippet(() => ({ render: () => '<h1>Home</h1>' }));
	render(AppShell, { name: 'Foyer', children });
	render(ColorSchemeToggle);
	expect(document.documentElement.dataset.colorScheme).toBe('dark');

	screen.getByRole('button', { name: 'Use light mode' }).click();
	await tick();
	expect(document.documentElement.dataset.colorScheme).toBe('light');
	expect(localStorage.getItem('foyer-color-scheme')).toBe('light');

	screen.getByRole('button', { name: 'Use dark mode' }).click();
	await tick();
	expect(document.documentElement.dataset.colorScheme).toBe('dark');
});
