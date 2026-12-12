import { render, screen, waitFor } from '@testing-library/svelte';
import { expect, test } from 'vitest';
import { toast, Toaster } from './toast';

test('shows a toast with its title, description and action', async () => {
	render(Toaster);
	let undone = false;
	toast('Request sent', {
		description: 'You can follow it under My requests.',
		action: { label: 'Undo', onAction: () => (undone = true) },
	});

	expect(await screen.findByText('Request sent')).toBeTruthy();
	expect(screen.getByText('You can follow it under My requests.')).toBeTruthy();
	screen.getByRole('button', { name: 'Undo' }).click();
	expect(undone).toBe(true);
});

test('shows no button for a toast without an action', async () => {
	render(Toaster);
	toast('Saved', { id: 'saved' });
	const title = await screen.findByText('Saved');
	expect(title.closest('[data-slot=toast]')?.querySelector('[data-slot=toast-action]')).toBeNull();
});

test('shows the cancel button of a toast that has one, and it closes the toast', async () => {
	render(Toaster);
	toast('Cancel the request?', { cancel: { label: 'Keep it' } });

	(await screen.findByRole('button', { name: 'Keep it' })).click();
	await waitFor(() => expect(screen.queryByText('Cancel the request?')).toBeNull());
});
