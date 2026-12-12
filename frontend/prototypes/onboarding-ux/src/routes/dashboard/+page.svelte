<script>
	import DashA from '#lib/dash/DashA.svelte';
	import DashB from '#lib/dash/DashB.svelte';
	import DashC from '#lib/dash/DashC.svelte';
	import { variant } from '#lib/proto.svelte.js';
	const dashes = { A: DashA, B: DashB, C: DashC };
	const Dash = $derived(dashes[variant()]);
</script>

<Dash />
