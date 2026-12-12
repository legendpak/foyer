<script>
	import AppShell from '#lib/media/AppShell.svelte';
	import HomeA from '#lib/dash/HomeA.svelte';
	import HomeB from '#lib/dash/HomeB.svelte';
	import { variant } from '#lib/proto.svelte.js';
	const homes = { A: HomeA, B: HomeB };
	const Home = $derived(homes[variant()]);
</script>

<AppShell><Home /></AppShell>
