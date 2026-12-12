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

	interface Props {
		name: string;
		children?: Snippet;
	}
	let { name, children }: Props = $props();
</script>

<Drawer side="start">
	<DrawerTrigger aria-label="Open menu" data-variant="icon">
		<PanelLeftIcon aria-hidden="true" />
	</DrawerTrigger>
	<DrawerBackdrop />
	<DrawerContent
		class="overflow-y-auto border-y-0 border-l-0 p-4 pt-[max(0.5rem,env(safe-area-inset-top))] pb-[max(1rem,env(safe-area-inset-bottom))] pl-[max(1rem,env(safe-area-inset-left))]"
	>
		<div class="flex items-center justify-between">
			<DrawerTitle><Brand {name} /></DrawerTitle>
			<DrawerClose aria-label="Close menu" data-variant="icon">
				<XIcon aria-hidden="true" />
			</DrawerClose>
		</div>
		{#if children}
			<nav aria-label="Main">{@render children()}</nav>
		{/if}
	</DrawerContent>
</Drawer>
