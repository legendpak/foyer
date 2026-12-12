<script>
	// A · Tiles: top bar with account Popover, Notices as banners, a 2-column service grid; a tile opens a Dialog.
	import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogTitle, DialogTrigger } from '@ui-sdk/svelte/dialog';
	import { XIcon } from '@lucide/svelte';
	import { catalog, notices, proto } from '#lib/proto.svelte.js';
	import AccountMenu from './AccountMenu.svelte';
	import ServiceDetails from './ServiceDetails.svelte';
	import StatusDot from './StatusDot.svelte';
</script>

<main class="min-h-dvh bg-bg pb-24">
	<header class="sticky top-0 z-10 flex items-center justify-between border-b border-line bg-bg px-4 pt-safe pb-3">
		<span class="font-semibold">Foyer</span>
		<AccountMenu />
	</header>
	<div class="flex flex-col gap-4 p-4">
		<h1 class="text-xl font-semibold">Hi {proto.memberName}</h1>
		{#each notices as n (n.id)}
			<div role="status" class="rounded-ui border p-3 text-sm {n.kind === 'incident' ? 'border-down' : 'border-maint'}">
				<p class="font-semibold">{n.title}</p>
				<p class="text-muted-fg">{n.body} Until {n.ends}.</p>
			</div>
		{/each}
		<div class="grid grid-cols-2 gap-3">
			{#each catalog as s (s.id)}
				<Dialog>
					<DialogTrigger class="flex h-auto flex-col items-start gap-2 rounded-ui p-4 text-left">
						<span class="text-base font-semibold">{s.name}</span>
						<span class="text-xs text-muted-fg">{s.blurb}</span>
						<StatusDot status={s.status} label />
					</DialogTrigger>
					<DialogBackdrop />
					<DialogContent>
						<DialogTitle>{s.name}</DialogTitle>
						<ServiceDetails service={s} />
						<DialogClose aria-label="Close"><XIcon aria-hidden="true" /></DialogClose>
					</DialogContent>
				</Dialog>
			{/each}
		</div>
		
	</div>
</main>
