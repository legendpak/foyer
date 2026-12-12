<script>
	// UI SDK Progress for "Step n of m". Used by frames A and B.
	import { Progress, ProgressIndicator, ProgressLabel, ProgressTrack } from '@ui-sdk/svelte/progress';
	let { index, total, showLabel = true, class: cls = '' } = $props();
</script>

<Progress value={((index + 1) / total) * 100} class={cls}>
	{#if showLabel}<ProgressLabel class="text-xs text-muted-fg">Step {index + 1} of {total}</ProgressLabel>{/if}
	<ProgressTrack>
		<ProgressIndicator />
	</ProgressTrack>
</Progress>
