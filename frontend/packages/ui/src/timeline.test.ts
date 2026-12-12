import { render, screen, within } from '@testing-library/svelte';
import { expect, test } from 'vitest';
import Fixture from './TimelineFixture.test.svelte';

test('lists each step with its title, status and body', () => {
	render(Fixture);

	const list = screen.getByRole('list', { name: 'Steps' });
	const [done, current, upcoming] = within(list).getAllByRole('listitem');
	expect(done.textContent).toMatch(/Sign in\s*\(done\)/);
	expect(current.getAttribute('aria-current')).toBe('step');
	expect(within(current).getByRole('button', { name: 'Continue' })).toBeTruthy();
	expect(upcoming.getAttribute('aria-current')).toBeNull();
	expect(upcoming.textContent).not.toContain('(done)');
});

test('shows when a dated event happened', () => {
	render(Fixture);
	const time = screen.getByText('Yesterday');
	expect(time.getAttribute('datetime')).toBe('2026-01-02');
});
