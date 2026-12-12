<script lang="ts">
	import { PanelLeftIcon, XIcon } from '@lucide/svelte';
	import {
		Drawer,
		DrawerBackdrop,
		DrawerClose,
		DrawerContent,
		DrawerTitle,
		DrawerTrigger,
	} from '@ui-sdk/svelte/drawer';
	import type { Snippet } from 'svelte';
	import Brand from './Brand.svelte';

	let { name, children }: { name: string; children?: Snippet } = $props();
</script>

<Drawer side="start">
	<DrawerTrigger aria-label="Open menu" class="size-10 border-0 bg-transparent">
		<PanelLeftIcon aria-hidden="true" class="size-5" />
	</DrawerTrigger>
	<DrawerBackdrop />
	<DrawerContent
		class="overflow-y-auto border-y-0 border-l-0 p-4 pt-[max(0.5rem,env(safe-area-inset-top))]"
	>
		<div class="flex items-center justify-between">
			<DrawerTitle><Brand {name} /></DrawerTitle>
			<DrawerClose aria-label="Close menu" class="size-10 border-0 bg-transparent">
				<XIcon aria-hidden="true" class="size-5" />
			</DrawerClose>
		</div>
		{#if children}
			<nav aria-label="Main">{@render children()}</nav>
		{/if}
	</DrawerContent>
</Drawer>
