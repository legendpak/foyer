<script>
	// B · App with bottom tabs: Services / Status / Help. Services are list rows; a row opens a bottom-sheet Drawer.
	import { Accordion, AccordionPanel, AccordionItem, AccordionTrigger } from '@ui-sdk/svelte/accordion';
	import { Drawer, DrawerBackdrop, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/svelte/drawer';
	import { Tabs, TabsList, TabsPanel, TabsTab } from '@ui-sdk/svelte/tabs';
	import { ChevronRightIcon, CircleHelpIcon, LayoutGridIcon, ActivityIcon } from '@lucide/svelte';
	import { catalog, notices, STATUS_LABEL } from '#lib/proto.svelte.js';
	import AccountMenu from './AccountMenu.svelte';
	import ServiceDetails from './ServiceDetails.svelte';
	import StatusDot from './StatusDot.svelte';
	let tab = $state('services');
	const titles = { services: 'Services', status: 'Status', help: 'Help' };
</script>

<Tabs bind:value={tab} class="flex min-h-dvh flex-col bg-bg">
	<header class="sticky top-0 z-10 flex items-center justify-between bg-bg px-5 pt-safe pb-2">
		<h1 class="text-3xl font-bold">{titles[tab]}</h1>
		<AccountMenu />
	</header>
	<div class="flex-1 px-3 pb-40">
		<TabsPanel value="services">
			<ul class="divide-y divide-line">
				{#each catalog as s (s.id)}
					<li>
						<Drawer>
							<DrawerTrigger class="flex h-auto w-full items-center justify-between border-0 bg-transparent px-2 py-3 text-left">
								<span class="flex flex-col"><span class="font-medium">{s.name}</span><span class="text-xs text-muted-fg">{s.blurb}</span></span>
								<span class="flex items-center gap-2"><StatusDot status={s.status} /><ChevronRightIcon aria-hidden="true" class="size-4" /></span>
							</DrawerTrigger>
							<DrawerBackdrop />
							<DrawerContent>
								<div data-slot="grip" aria-hidden="true"></div>
								<DrawerTitle>{s.name}</DrawerTitle>
								<ServiceDetails service={s} />
							</DrawerContent>
						</Drawer>
					</li>
				{/each}
			</ul>
		</TabsPanel>
		<TabsPanel value="status">
			{#each notices as n (n.id)}
				<section class="mb-3 rounded-ui bg-muted p-3 text-sm">
					<p class="text-xs uppercase text-muted-fg">{n.kind} · until {n.ends}</p>
					<p class="font-semibold">{n.title}</p>
					<p>{n.body}</p>
				</section>
			{/each}
			<ul class="divide-y divide-line">
				{#each catalog as s (s.id)}
					<li class="flex justify-between px-2 py-3"><span>{s.name}</span><StatusDot status={s.status} label /></li>
				{/each}
			</ul>
		</TabsPanel>
		<TabsPanel value="help">
			<Accordion>
				<AccordionItem value="tv"><AccordionTrigger>Watch on my TV</AccordionTrigger><AccordionPanel>Install the Media app, add media.example.test, sign in with your media password.</AccordionPanel></AccordionItem>
				<AccordionItem value="pw"><AccordionTrigger>I forgot my media password</AccordionTrigger><AccordionPanel>Ask an admin for a new invite.</AccordionPanel></AccordionItem>
				<AccordionItem value="phone"><AccordionTrigger>I got a new phone</AccordionTrigger><AccordionPanel>Your passkey moves with your password manager or phone backup.</AccordionPanel></AccordionItem>
			</Accordion>
		</TabsPanel>
	</div>
	<TabsList aria-label="Sections" class="fixed inset-x-0 bottom-0 grid grid-cols-3 border-t border-line bg-bg pb-14">
		<TabsTab value="services" class="flex flex-col items-center gap-0.5 py-2 text-xs"><LayoutGridIcon aria-hidden="true" class="size-5" />Services</TabsTab>
		<TabsTab value="status" class="flex flex-col items-center gap-0.5 py-2 text-xs"><ActivityIcon aria-hidden="true" class="size-5" />Status</TabsTab>
		<TabsTab value="help" class="flex flex-col items-center gap-0.5 py-2 text-xs"><CircleHelpIcon aria-hidden="true" class="size-5" />Help</TabsTab>
	</TabsList>
</Tabs>
