<script lang="ts">
	import { MoonIcon, SunIcon } from '@lucide/svelte';
	import { Button } from '@ui-sdk/svelte/button';
	import { usePreference } from '@ui-sdk/svelte/preferences';
	import { colorScheme } from './color-scheme';

	const scheme = usePreference(colorScheme);
	const next = $derived(scheme.current.resolved === 'light' ? 'dark' : 'light');
</script>

<Button
	aria-label="Use {next} mode"
	class="size-10 border-0 bg-transparent"
	onclick={() => colorScheme.set(next)}
>
	{#if next === 'light'}
		<SunIcon aria-hidden="true" class="size-5" />
	{:else}
		<MoonIcon aria-hidden="true" class="size-5" />
	{/if}
</Button>
