<script>
	import { STATUS_LABEL } from '#lib/proto.svelte.js';
	let { status, label = false } = $props();
	const color = { up: 'bg-up', down: 'bg-down', maintenance: 'bg-maint', unknown: 'bg-muted-fg' };
</script>

<span class="inline-flex items-center gap-1.5 text-xs text-muted-fg">
	<span class="size-2 rounded-full {color[status]}" aria-hidden="true"></span>
	{#if label}{STATUS_LABEL[status]}{:else}<span data-slot="visually-hidden">{STATUS_LABEL[status]}</span>{/if}
</span>
