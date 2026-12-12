<script>
	// B · Native screens: full-bleed, progress bar on top, big left-aligned title,
	// primary action pinned to the bottom in the thumb zone.
	import { steps } from '#lib/proto.svelte.js';
	import Action from './Action.svelte';
	import StepProgress from './StepProgress.svelte';
	let { step = null, title, lead = '', children, primary = null, secondary = null } = $props();
	const all = $derived(steps());
	const idx = $derived(all.findIndex((s) => s.key === step));
</script>

<main class="flex min-h-dvh flex-col bg-bg">
	<header class="sticky top-0 bg-bg pt-safe">
		{#if idx >= 0}<StepProgress index={idx} total={all.length} showLabel={false} />{/if}
		<div class="flex items-center justify-between px-5 py-3 text-sm text-muted-fg">
			<span class="font-semibold">Foyer</span>
			{#if idx >= 0}<span>{idx + 1}/{all.length}</span>{/if}
		</div>
	</header>
	<div class="flex-1 px-5 pt-6">
		<h1 class="text-3xl leading-tight font-bold">{title}</h1>
		{#if lead}<p class="mt-3 text-lg text-muted-fg">{lead}</p>{/if}
		{#if children}<div class="mt-6">{@render children()}</div>{/if}
	</div>
	<footer class="sticky bottom-0 flex flex-col gap-2 border-t border-line bg-bg px-5 pt-3 pb-safe mb-12">
		<Action action={primary} solid />
		<Action action={secondary} class="border-0 bg-transparent" />
	</footer>
</main>
