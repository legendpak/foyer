import { createColorScheme, createLocalStorage } from '@ui-sdk/core';

/** Whether the app is dark (the default), light, or follows the device. Kept in this browser. */
export const colorScheme = createColorScheme({
	defaultValue: 'dark',
	storage: createLocalStorage('foyer-color-scheme'),
	global: true,
});

export { default as ColorSchemeToggle } from './ColorSchemeToggle.svelte';
