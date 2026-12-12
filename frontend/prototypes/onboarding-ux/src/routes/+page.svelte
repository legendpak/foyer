<script>
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { href } from '#lib/proto.svelte.js';
	onMount(() => goto(href('/invite'), { replaceState: true }));
</script>
