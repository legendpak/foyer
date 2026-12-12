<script>
	import { Button } from '@ui-sdk/svelte/button';
	import { go, proto } from '#lib/proto.svelte.js';
	function done(result) { proto.passkey = result; go('/idp/apps'); }
</script>

<h1 class="mt-8 text-xl font-semibold">Set up your passkey</h1>
<p class="mt-2 text-sm">Add a passkey to sign in to your account.</p>
<div class="mt-6 flex flex-col gap-2">
	<Button data-variant="solid" onclick={() => done('created')}>Add passkey</Button>
	<Button onclick={() => done(proto.passkey === 'created' ? 'created' : 'skipped')}>Skip for now</Button>
</div>
