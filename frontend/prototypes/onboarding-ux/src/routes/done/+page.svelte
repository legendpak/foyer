<script>
	import { Button } from '@ui-sdk/svelte/button';
	import Onboard from '#lib/Onboard.svelte';
	import { go, proto } from '#lib/proto.svelte.js';
	import { toast } from '#lib/toast.js';
	async function copy() {
		try { await navigator.clipboard.writeText('https://media.example.test'); } catch {}
		toast('Server address copied');
	}
</script>

<Onboard
	step="done"
	title="You're all set"
	lead="Next time, sign in to Foyer with your passkey."
	primary={{ label: 'Go to your dashboard', onclick: () => go('/dashboard') }}
>
	<div data-slot="stack" class="text-sm">
		<p class="font-semibold">To watch on your TV or phone</p>
		<p>Install the Media app, add this server, then sign in as <b>{proto.memberName.toLowerCase()}</b> with your media password.</p>
		<div data-slot="row" class="justify-between rounded-ui bg-muted p-2">
			<code>media.example.test</code>
			<Button onclick={copy}>Copy</Button>
		</div>
	</div>
</Onboard>
