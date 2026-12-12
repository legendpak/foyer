<script>
	// Status is a banner: active Notices only. A full status page comes later.
	import { TriangleAlertIcon, WrenchIcon } from '@lucide/svelte';
	import { notices } from '#lib/proto.svelte.js';
</script>

{#each notices as n (n.id)}
	<div role="status" class="flex gap-3 rounded-ui border p-3 text-sm {n.kind === 'incident' ? 'border-down/50 bg-down/10' : 'border-maint/50 bg-maint/10'}">
		{#if n.kind === 'incident'}<TriangleAlertIcon aria-hidden="true" class="size-5 shrink-0 text-down" />{:else}<WrenchIcon aria-hidden="true" class="size-5 shrink-0 text-maint" />{/if}
		<div>
			<p class="font-semibold">{n.title}</p>
			<p class="text-muted-fg">{n.body} Until {n.ends}.</p>
		</div>
	</div>
{/each}
