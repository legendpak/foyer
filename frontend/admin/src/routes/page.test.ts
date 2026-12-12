import { render, screen } from '@testing-library/svelte';
import { expect, test } from 'vitest';
import Page from './+page.svelte';

test('shows the app name', () => {
	render(Page);
	expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Foyer Admin');
});
