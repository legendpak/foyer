<script lang="ts">
	import { Timeline } from '@ui-sdk/svelte/timeline';
	import type { Snippet } from 'svelte';

	interface Props {
		/** Names the list for screen readers. */
		'aria-label': string;
		/** One TimelineItem for each step or event. */
		children: Snippet;
	}
	let { children, ...props }: Props = $props();
</script>

<Timeline {...props} class="flex flex-col">
	{@render children()}
</Timeline>
