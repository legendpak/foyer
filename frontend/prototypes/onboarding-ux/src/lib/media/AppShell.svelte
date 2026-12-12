<script>
	// Header + left Drawer sidebar. Services live only here, as links. No per-service status.
	import { BookOpenIcon, CircleHelpIcon, ExternalLinkIcon, HouseIcon, ImageIcon, InboxIcon, PanelLeftIcon, TvIcon } from '@lucide/svelte';
	import { Drawer, DrawerBackdrop, DrawerClose, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/svelte/drawer';
	import { Separator } from '@ui-sdk/svelte/separator';
	import AccountMenu from '#lib/dash/AccountMenu.svelte';
	import { catalog } from '#lib/proto.svelte.js';
	let { children } = $props();
	const icons = { tv: TvIcon, inbox: InboxIcon, image: ImageIcon, book: BookOpenIcon };
</script>

<div class="min-h-dvh bg-bg pb-24">
	<header class="sticky top-0 z-20 flex items-center gap-3 border-b border-line bg-bg/90 px-4 pt-safe pb-3 backdrop-blur">
		<Drawer side="start">
			<DrawerTrigger aria-label="Open menu" class="border-0 bg-transparent p-1.5"><PanelLeftIcon aria-hidden="true" class="size-6" /></DrawerTrigger>
			<DrawerBackdrop />
			<DrawerContent class="sidebar">
				<DrawerTitle class="flex items-center gap-2 text-lg"><span class="grid size-7 place-items-center rounded-lg bg-primary-soft font-black text-primary">F</span>Foyer</DrawerTitle>
				<nav class="flex flex-col gap-1" aria-label="Main">
					<DrawerClose class="nav-item" data-current><HouseIcon aria-hidden="true" />Home</DrawerClose>
					<p class="mt-4 mb-1 px-3 text-xs font-semibold tracking-wide text-muted-fg uppercase">Your services</p>
					{#each catalog as s (s.id)}
						{@const Icon = icons[s.icon]}
						<a class="nav-item" href={s.url} target="_blank" rel="noreferrer"><Icon aria-hidden="true" />{s.name}<ExternalLinkIcon aria-hidden="true" class="ml-auto !size-4 text-muted-fg" /></a>
					{/each}
					<Separator class="my-3" />
					<a class="nav-item" href="/help"><CircleHelpIcon aria-hidden="true" />Help</a>
				</nav>
			</DrawerContent>
		</Drawer>
		<span class="flex items-center gap-2 text-xl font-bold"><span class="grid size-7 place-items-center rounded-lg bg-primary-soft text-base font-black text-primary">F</span>Foyer</span>
		<span class="ml-auto"><AccountMenu /></span>
	</header>
	{@render children()}
</div>

<style>
	:global(.sidebar) { width: min(20rem, 85vw); height: 100dvh; display: flex; flex-direction: column; gap: 1rem; padding: 1.25rem 0.75rem; }
	:global(.sidebar .nav-item) {
		display: flex; align-items: center; gap: 0.75rem; width: 100%; height: auto; padding: 0.7rem 0.75rem; border: 0; border-radius: var(--ui-radius);
		background: transparent; color: inherit; font: inherit; text-align: start; justify-content: flex-start; text-decoration: none;
	}
	:global(.sidebar .nav-item > svg) { width: 1.25rem; height: 1.25rem; }
	:global(.sidebar .nav-item[data-current]) { background: var(--color-primary-soft); color: var(--ui-primary); }
</style>
