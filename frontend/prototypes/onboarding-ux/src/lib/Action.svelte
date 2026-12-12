<script>
	import { Button } from '@ui-sdk/svelte/button';
	let { action, solid = false, class: cls = '' } = $props();
</script>

{#if action}
	<Button
		data-variant={solid ? 'solid' : undefined}
		disabled={action.disabled}
		onclick={action.onclick}
		class="min-h-12 w-full justify-center text-base {cls}">{action.label}</Button
	>
{/if}
