<script lang="ts">
	import { CheckIcon } from '@lucide/svelte';
	import {
		TimelineConnector,
		TimelineItem,
		TimelineMarker,
		TimelineTime,
		TimelineTitle,
		type TimelineStatus,
	} from '@ui-sdk/svelte/timeline';
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		/** Where a step stands. Leave it out for an event that only has a time. */
		status?: TimelineStatus;
		/** When it happened, as people read it. */
		time?: string;
		/** The same moment as a machine-readable date. */
		datetime?: string;
		/** What shows under the title. */
		children?: Snippet;
	}
	let { title, status, time, datetime, children }: Props = $props();
</script>

<!-- UI SDK's default look leaves Timeline without a layout: a marker column and a content column. -->
<TimelineItem
	{status}
	class="group relative grid grid-cols-[1.5rem_1fr] gap-x-3 rounded-ui pb-6 data-last:pb-0"
>
	<TimelineMarker
		class="col-start-1 row-start-1 grid size-6 place-items-center rounded-full border border-input bg-muted data-complete:border-transparent data-complete:bg-primary/20 data-complete:text-primary data-current:border-primary data-current:bg-primary/20"
	>
		{#if status === 'complete'}
			<CheckIcon aria-hidden="true" class="size-3.5" />
		{:else if status === 'current'}
			<span class="size-2 rounded-full bg-primary"></span>
		{/if}
	</TimelineMarker>
	<TimelineConnector
		class="absolute top-7 bottom-1 left-3 w-px -translate-x-1/2 bg-border group-data-last:hidden"
	/>
	<div class="col-start-2 min-w-0">
		<TimelineTitle
			class="font-medium data-complete:text-muted-foreground data-upcoming:text-muted-foreground"
		>
			{title}
			{#if status === 'complete'}<span class="sr-only">(done)</span>{/if}
		</TimelineTitle>
		{#if time}
			<TimelineTime {datetime} class="text-sm text-muted-foreground">{time}</TimelineTime>
		{/if}
		{#if children}
			<div class="mt-2">{@render children()}</div>
		{/if}
	</div>
</TimelineItem>
