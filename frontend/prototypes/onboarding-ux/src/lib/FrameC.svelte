<script>
	// C · Checklist: every step stays on screen as a UI SDK Timeline; the current one is expanded,
	// finished ones collapse to a tick. The Member always sees how much is left.
	import { CheckIcon } from '@lucide/svelte';
	import { Timeline, TimelineConnector, TimelineItem, TimelineMarker, TimelineTitle } from '@ui-sdk/svelte/timeline';
	import { proto, steps } from '#lib/proto.svelte.js';
	import Action from './Action.svelte';
	let { step = null, title, lead = '', children, primary = null, secondary = null } = $props();
	const all = $derived(steps());
	const idx = $derived(all.findIndex((s) => s.key === step));
	const status = (i) => (i < idx ? 'complete' : i === idx ? 'current' : 'upcoming');
</script>

{#snippet card()}
	<h1 class="text-lg font-semibold">{title}</h1>
	{#if lead}<p class="mt-1 text-muted-fg">{lead}</p>{/if}
	{#if children}<div class="mt-4">{@render children()}</div>{/if}
	<div class="mt-4 flex flex-col gap-2"><Action action={primary} solid /><Action action={secondary} /></div>
{/snippet}

<main class="min-h-dvh bg-bg px-4 pt-safe pb-24">
	<header class="py-5">
		<p class="flex items-center gap-2 text-sm font-semibold text-muted-fg"><span class="grid size-6 place-items-center rounded-md bg-primary-soft text-xs font-black text-primary">F</span>Foyer</p>
		<p class="text-2xl font-semibold">Hi {proto.memberName}</p>
	</header>
	{#if idx < 0}
		<section class="mb-4 rounded-ui border border-line p-4">{@render card()}</section>
	{/if}
	<Timeline aria-label="Onboarding steps" class="checklist">
		{#each all as s, i (s.key)}
			<TimelineItem status={status(i)}>
				<TimelineMarker>{#if i < idx}<CheckIcon aria-hidden="true" class="size-4" />{:else}{i + 1}{/if}</TimelineMarker>
				<TimelineConnector />
				<TimelineTitle>{s.label}</TimelineTitle>
				{#if i === idx}
					<div class="step-body mt-2 rounded-ui bg-muted p-4">{@render card()}</div>
				{/if}
			</TimelineItem>
		{/each}
	</Timeline>
</main>

<style>
	/* Override UI SDK parts through data-slot and state attributes only. */
	:global(.checklist [data-slot='timeline-marker']) {
		display: grid; place-items: center; width: 1.75rem; height: 1.75rem; border-radius: 999px;
		margin-top: 0; font-size: 0.875rem; font-weight: 600; border: 1px solid var(--ui-border); color: var(--ui-muted-foreground);
	}
	:global(.checklist [data-slot='timeline-marker'][data-current]) { background: var(--ui-primary); color: var(--ui-primary-foreground); border-color: transparent; }
	:global(.checklist [data-slot='timeline-marker'][data-complete]) { background: var(--color-up); color: black; border-color: transparent; }
	:global(.checklist [data-slot='timeline-title'][data-complete]) { color: var(--ui-muted-foreground); text-decoration: line-through; }
	:global(.checklist [data-slot='timeline-title'][data-upcoming]) { color: var(--ui-muted-foreground); }
</style>
