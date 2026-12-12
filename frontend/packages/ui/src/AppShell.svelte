<script lang="ts">
	import type { Snippet } from 'svelte';
	import Brand from './Brand.svelte';
	import { Preferences } from '@ui-sdk/svelte/preferences';
	import { colorScheme } from './color-scheme';
	import Sidebar from './Sidebar.svelte';
	import Toaster from './Toaster.svelte';

	interface Props {
		/** The app's name, shown in the header and the sidebar. */
		name: string;
		/** The sidebar's links. */
		sidebar?: Snippet;
		/** What sits at the end of the header. */
		actions?: Snippet;
		/** The page. */
		children: Snippet;
	}
	let { name, sidebar, actions, children }: Props = $props();
</script>

<Preferences preferences={[colorScheme]} />
<header
	class="sticky top-0 z-20 flex h-(--foyer-header-height) items-center gap-2 border-b border-border bg-background/90 pt-[env(safe-area-inset-top)] pr-[max(0.5rem,env(safe-area-inset-right))] pl-[max(0.5rem,env(safe-area-inset-left))] backdrop-blur"
>
	<Sidebar {name} children={sidebar} />
	<a href="/" class="rounded-lg text-foreground no-underline"><Brand {name} /></a>
	<div class="ml-auto flex items-center gap-1">{@render actions?.()}</div>
</header>
<main
	class="pt-6 pr-[max(1rem,env(safe-area-inset-right))] pb-[max(1.5rem,env(safe-area-inset-bottom))] pl-[max(1rem,env(safe-area-inset-left))]"
>
	{@render children()}
</main>
<Toaster />
