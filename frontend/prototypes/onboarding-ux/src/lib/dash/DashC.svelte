<script>
	// C · Status first: one headline sentence about whether things work, Notices as a Timeline,
	// then services split into "Needs attention" and "Working" with Collapsible details.
	import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/svelte/collapsible';
	import { Timeline, TimelineDescription, TimelineItem, TimelineMarker, TimelineTime, TimelineTitle } from '@ui-sdk/svelte/timeline';
	import { catalog, notices, proto } from '#lib/proto.svelte.js';
	import AccountMenu from './AccountMenu.svelte';
	import ServiceDetails from './ServiceDetails.svelte';
	import StatusDot from './StatusDot.svelte';
	const attention = catalog.filter((s) => s.status !== 'up');
	const working = catalog.filter((s) => s.status === 'up');
</script>

{#snippet row(s)}
	<Collapsible class="border-b border-line">
		<CollapsibleTrigger class="flex h-auto w-full items-center justify-between border-0 bg-transparent px-1 py-3 text-left">
			<span class="font-medium">{s.name}</span><StatusDot status={s.status} label />
		</CollapsibleTrigger>
		<CollapsiblePanel class="px-1 pb-3"><ServiceDetails service={s} /></CollapsiblePanel>
	</Collapsible>
{/snippet}

<main class="min-h-dvh bg-bg px-4 pt-safe pb-24">
	<header class="flex items-center justify-between py-3">
		<span class="text-sm text-muted-fg">Hi {proto.memberName}</span>
		<AccountMenu />
	</header>
	<h1 class="mt-4 text-3xl leading-tight font-semibold">
		{#if attention.length}<span class="text-down">{attention.length} services</span> need attention.{:else}Everything is working.{/if}
	</h1>
	<Timeline aria-label="Notices" class="mt-6">
		{#each notices as n (n.id)}
			<TimelineItem>
				<TimelineMarker />
				<TimelineTitle>{n.title}</TimelineTitle>
				<TimelineTime>Until {n.ends}</TimelineTime>
				<TimelineDescription>{n.body}</TimelineDescription>
			</TimelineItem>
		{/each}
	</Timeline>
	<h2 class="mt-8 text-xs font-semibold uppercase text-muted-fg">Needs attention</h2>
	{#each attention as s (s.id)}{@render row(s)}{/each}
	<h2 class="mt-6 text-xs font-semibold uppercase text-muted-fg">Working</h2>
	{#each working as s (s.id)}{@render row(s)}{/each}
</main>
