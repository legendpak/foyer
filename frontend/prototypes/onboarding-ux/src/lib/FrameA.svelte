<script>
	// A · Card stepper: centred card, step dots above the title, buttons inside the card.
	import { steps } from '#lib/proto.svelte.js';
	import Action from './Action.svelte';
	import StepProgress from './StepProgress.svelte';
	let { step = null, title, lead = '', children, primary = null, secondary = null } = $props();
	const all = $derived(steps());
	const idx = $derived(all.findIndex((s) => s.key === step));
</script>

<main class="flex min-h-dvh flex-col items-center bg-muted px-4 pt-safe pb-24">
	<div class="my-6 text-sm font-semibold tracking-wide text-muted-fg">FOYER</div>
	<section class="w-full max-w-sm rounded-ui border border-line bg-bg p-5 shadow-sm">
		{#if idx >= 0}<StepProgress index={idx} total={all.length} class="mb-4" />{/if}
		<h1 class="text-xl font-semibold">{title}</h1>
		{#if lead}<p class="mt-2 text-muted-fg">{lead}</p>{/if}
		{#if children}<div class="mt-4">{@render children()}</div>{/if}
		<div class="mt-6 flex flex-col gap-2">
			<Action action={primary} solid />
			<Action action={secondary} />
		</div>
	</section>
</main>
