<script lang="ts">
	// A page to run the app's CSP check on, by Playwright or by hand on a phone: open each
	// part and read the violations. It shows only those since the page opened.
	import { Button } from '@ui-sdk/svelte/button';
	import {
		Dialog,
		DialogClose,
		DialogBackdrop,
		DialogContent,
		DialogDescription,
		DialogTitle,
		DialogTrigger,
	} from '@ui-sdk/svelte/dialog';
	import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from '@ui-sdk/svelte/popover';
	import {
		Select,
		SelectContent,
		SelectItem,
		SelectLabel,
		SelectTrigger,
		SelectValue,
	} from '@ui-sdk/svelte/select';
	import { onDestroy } from 'svelte';
	import { Timeline, TimelineItem } from './timeline';
	import { toast } from './toast';

	let violations = $state<string[]>([]);

	function record(event: SecurityPolicyViolationEvent) {
		violations.push(`${event.effectiveDirective} blocked ${event.blockedURI}`);
	}
	document.addEventListener('securitypolicyviolation', record);
	onDestroy(() => document.removeEventListener('securitypolicyviolation', record));
</script>

<div class="mx-auto flex max-w-xl flex-col gap-6">
	<h1 class="text-2xl font-semibold">CSP check</h1>

	<div class="flex flex-wrap items-end gap-3">
		<Dialog>
			<DialogTrigger>Open dialog</DialogTrigger>
			<DialogBackdrop />
			<DialogContent>
				<DialogTitle>Dialog</DialogTitle>
				<DialogDescription>Opened under the app's policy.</DialogDescription>
				<DialogClose data-variant="solid">Close</DialogClose>
			</DialogContent>
		</Dialog>
		<Popover>
			<PopoverTrigger>Open popover</PopoverTrigger>
			<PopoverContent><PopoverTitle>Popover</PopoverTitle></PopoverContent>
		</Popover>
		<Button onclick={() => toast('Toast', { description: "Shown under the app's policy." })}>
			Show toast
		</Button>
		<div class="flex flex-col gap-1">
			<Select placeholder="Pick one">
				<SelectLabel>Select</SelectLabel>
				<SelectTrigger><SelectValue /></SelectTrigger>
				<SelectContent>
					<SelectItem value="first">First</SelectItem>
					<SelectItem value="second">Second</SelectItem>
				</SelectContent>
			</Select>
		</div>
	</div>

	<Timeline aria-label="Example steps">
		<TimelineItem title="A finished step" status="complete" />
		<TimelineItem title="The current step" status="current">
			<p class="rounded-ui border border-border bg-muted p-4">What to do now.</p>
		</TimelineItem>
		<TimelineItem title="A later step" status="upcoming" />
	</Timeline>

	<section aria-labelledby="violations">
		<h2 id="violations" class="font-semibold">Violations: {violations.length}</h2>
		<ul class="font-mono text-sm text-muted-foreground">
			{#each violations as violation, index (index)}
				<li>{violation}</li>
			{/each}
		</ul>
	</section>
</div>
