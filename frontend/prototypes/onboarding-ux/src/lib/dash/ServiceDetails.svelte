<script>
	// Body shared by the Dialog (A) and the Drawer (B): status, open link, address to copy, related notices.
	import { Button } from '@ui-sdk/svelte/button';
	import { notices } from '#lib/proto.svelte.js';
	import { toast } from '#lib/toast.js';
	import StatusDot from './StatusDot.svelte';
	let { service } = $props();
	const related = $derived(notices.filter((n) => n.services.includes(service.id)));
	async function copy() {
		try { await navigator.clipboard.writeText(service.url); } catch {}
		toast('Address copied', { description: service.url });
	}
</script>

<div data-slot="stack">
	<StatusDot status={service.status} label />
	{#each related as n (n.id)}
		<p class="text-sm"><b>{n.title}.</b> {n.body} Until {n.ends}.</p>
	{/each}
	<div data-slot="row">
		<a data-slot="button" data-variant="solid" href={service.url} target="_blank" rel="noreferrer">Open {service.name}</a>
		<Button onclick={copy}>Copy address</Button>
	</div>
</div>
