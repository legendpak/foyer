<script>
	// CSP check: open a Dialog, Popover, Select and a toast under the split policy, and list violations.
	import { Button } from '@ui-sdk/svelte/button';
	import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from '@ui-sdk/svelte/dialog';
	import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from '@ui-sdk/svelte/popover';
	import { Select, SelectContent, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@ui-sdk/svelte/select';
	import { onMount } from 'svelte';
	import { toast } from '#lib/toast.js';
	let violations = $state([]);
	let sheets = $state(0);
	onMount(() => {
		violations = [...(window.__csp ?? [])];
		const on = (e) => (violations = [...violations, e.detail]);
		window.addEventListener('csp-violation', on);
		const t = setInterval(() => (sheets = document.adoptedStyleSheets.length), 500);
		return () => { window.removeEventListener('csp-violation', on); clearInterval(t); };
	});
</script>

<main class="flex min-h-dvh flex-col gap-4 p-4 pb-32">
	<h1 class="text-xl font-semibold">CSP check</h1>
	<p class="text-sm text-muted-fg">Open each one. Violations appear below and in the Go server log.</p>
	<div class="flex flex-wrap gap-2">
		<Dialog>
			<DialogTrigger data-testid="dialog">Dialog</DialogTrigger>
			<DialogBackdrop />
			<DialogContent>
				<DialogTitle>Dialog</DialogTitle>
				<DialogDescription>Opened under the split CSP.</DialogDescription>
				<DialogClose data-variant="solid">Close</DialogClose>
			</DialogContent>
		</Dialog>
		<Popover>
			<PopoverTrigger data-testid="popover">Popover</PopoverTrigger>
			<PopoverContent><PopoverTitle>Popover</PopoverTitle><p>Positioned by UI SDK.</p></PopoverContent>
		</Popover>
		<Button data-testid="toast" onclick={() => toast('Toast', { description: 'Shown under the split CSP.' })}>Toast</Button>
	</div>
	<Select placeholder="Pick one">
		<SelectLabel>Select</SelectLabel>
		<SelectTrigger data-testid="select"><SelectValue /></SelectTrigger>
		<SelectContent>
			<SelectItem value="a">Alpha</SelectItem>
			<SelectItem value="b">Beta</SelectItem>
		</SelectContent>
	</Select>
	<p class="text-sm">Adopted style sheets: <b data-testid="sheets">{sheets}</b></p>
	<h2 class="font-semibold">Violations: <span data-testid="count">{violations.length}</span></h2>
	<pre class="overflow-auto rounded-ui bg-muted p-2 text-xs">{JSON.stringify(violations, null, 1)}</pre>
</main>
