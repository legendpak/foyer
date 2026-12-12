<script>
	// Stand-in for the identity provider's STOCK pages. Deliberately not Foyer-styled and not variant-dependent.
	let { children } = $props();
</script>

<div class="min-h-dvh bg-zinc-200 text-zinc-900 pb-24">
	<div class="bg-amber-300 px-3 py-1 text-center text-xs">Identity provider stand-in (not Foyer)</div>
	<div class="mx-auto max-w-sm p-5">{@render children()}</div>
</div>
