<script>
	import { Button } from '@ui-sdk/svelte/button';
	import { go } from '#lib/proto.svelte.js';
	let tab = $state('account');
</script>

<nav class="mt-2 flex gap-4 text-sm">
	<button class:font-bold={tab === 'account'} onclick={() => (tab = 'account')}>Account</button>
	<button class:font-bold={tab === 'apps'} onclick={() => (tab = 'apps')}>My apps</button>
</nav>
{#if tab === 'account'}
	<h1 class="mt-6 text-xl font-semibold">Account details</h1>
	<p class="mt-2 text-sm">Name, email, passkeys… (the stock page always lands here after adding a passkey)</p>
{:else}
	<h1 class="mt-6 text-xl font-semibold">My apps</h1>
	<div class="mt-4 flex items-center justify-between rounded bg-white p-3">
		<span>Foyer</span>
		<Button data-variant="solid" onclick={() => go('/welcome-back')}>Launch</Button>
	</div>
{/if}
