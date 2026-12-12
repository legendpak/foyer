<script>
	import { onMount } from 'svelte';
	import Onboard from '#lib/Onboard.svelte';
	import { go, proto } from '#lib/proto.svelte.js';
	onMount(() => { if (proto.inApp && proto.inviteState === 'valid') go('/open-in-browser'); });
</script>

{#if proto.inviteState !== 'valid'}
	<Onboard
		title={proto.inviteState === 'expired' ? 'This invite has expired' : 'This invite has already been used'}
		lead={proto.inviteState === 'expired'
			? 'Ask the person who invited you for a new link.'
			: 'If you finished setting up, go to your dashboard. Otherwise ask for a new link.'}
		primary={proto.inviteState === 'used' ? { label: 'Go to dashboard', onclick: () => go('/dashboard') } : null}
	/>
{:else}
	<Onboard
		title="Welcome to Foyer, {proto.memberName}"
		lead="Let's get your account ready. It takes about two minutes."
		primary={{ label: 'Get started', onclick: () => go('/passkey') }}
	>
		<ul class="flex flex-col gap-2 text-sm">
			<li>Create a passkey, so you can sign in with your face, fingerprint or screen lock.</li>
			{#if proto.kind === 'new'}
				<li>Choose a password for Media and its TV and phone apps.</li>
			{:else}
				<li>Your Media password stays the same.</li>
			{/if}
		</ul>
	</Onboard>
{/if}
