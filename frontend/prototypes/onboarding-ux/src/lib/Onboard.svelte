<script>
	// Onboarding always uses the checklist frame (chosen over the card stepper and native screens).
	import FrameC from './FrameC.svelte';
	let props = $props();
</script>

<FrameC {...props} />
