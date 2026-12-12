<script>
	// Picks the onboarding frame for the current ?variant=. Each frame owns its whole layout.
	import { variant } from '#lib/proto.svelte.js';
	import FrameA from './FrameA.svelte';
	import FrameB from './FrameB.svelte';
	import FrameC from './FrameC.svelte';
	let props = $props();
	const frames = { A: FrameA, B: FrameB, C: FrameC };
	const Frame = $derived(frames[variant()]);
</script>

<Frame {...props} />
