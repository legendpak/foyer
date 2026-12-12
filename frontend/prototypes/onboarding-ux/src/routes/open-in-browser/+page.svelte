<script>
	import { Tabs, TabsList, TabsPanel, TabsTab } from '@ui-sdk/svelte/tabs';
	import Onboard from '#lib/Onboard.svelte';
	import { toast } from '#lib/toast.js';
	const ios = typeof navigator !== 'undefined' && /iPhone|iPad/i.test(navigator.userAgent);
	async function copy() {
		try { await navigator.clipboard.writeText(location.origin + '/invite'); } catch {}
		toast('Link copied', { description: 'Paste it into Safari or Chrome.' });
	}
</script>

<Onboard
	title="Open this in your browser"
	lead="You're in an app's built-in browser. Passkeys need your phone's own browser, like Safari or Chrome."
	primary={{ label: 'Copy link', onclick: copy }}
>
	<Tabs defaultValue={ios ? 'iphone' : 'android'}>
		<TabsList aria-label="Your phone">
			<TabsTab value="iphone">iPhone</TabsTab>
			<TabsTab value="android">Android</TabsTab>
		</TabsList>
		<TabsPanel value="iphone" class="pt-3 text-sm">
			<ol class="list-decimal pl-5"><li>Tap <b>•••</b> or the share icon.</li><li>Tap <b>Open in Safari</b> (or Open in browser).</li><li>If you can't find it, copy the link and paste it into Safari.</li></ol>
		</TabsPanel>
		<TabsPanel value="android" class="pt-3 text-sm">
			<ol class="list-decimal pl-5"><li>Tap <b>⋮</b> in the corner.</li><li>Tap <b>Open in Chrome</b> (or Open in browser).</li><li>If you can't find it, copy the link and paste it into Chrome.</li></ol>
		</TabsPanel>
	</Tabs>
</Onboard>
