import { render, screen, within } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { expect, test } from 'vitest';
import { AppShell } from './shell';

const snippet = (html: string) => createRawSnippet(() => ({ render: () => html }));

test('frames the page with a header that names the app', () => {
	render(AppShell, {
		name: 'Foyer Admin',
		actions: snippet('<button>Account</button>'),
		children: snippet('<h1>Members</h1>'),
	});
	const header = screen.getByRole('banner');
	expect(within(header).getByRole('link', { name: 'Foyer Admin' }).getAttribute('href')).toBe('/');
	expect(within(header).getByRole('button', { name: 'Account' })).toBeTruthy();
	expect(within(screen.getByRole('main')).getByRole('heading', { name: 'Members' })).toBeTruthy();
});

test('opens the sidebar from the header', async () => {
	render(AppShell, {
		name: 'Foyer',
		sidebar: snippet('<a href="https://media.example.com">Media</a>'),
		children: snippet('<h1>Home</h1>'),
	});
	expect(screen.queryByRole('dialog')).toBeNull();

	screen.getByRole('button', { name: 'Open menu' }).click();
	const sidebar = await screen.findByRole('dialog', { name: 'Foyer' });
	expect(within(sidebar).getByRole('link', { name: 'Media' })).toBeTruthy();
	expect(within(sidebar).getByRole('button', { name: 'Close menu' })).toBeTruthy();
});
