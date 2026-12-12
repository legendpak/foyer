<script>
	// The Portal asks Admin whether the Member has a passkey, then gates with an OIDC prompt=login sign-in.
	import Onboard from '#lib/Onboard.svelte';
	import { go, proto } from '#lib/proto.svelte.js';
	import { toast } from '#lib/toast.js';
	function signIn() {
		proto.signedIn = true;
		toast('Signed in with your passkey');
		go(proto.kind === 'new' ? '/media-password' : '/done');
	}
</script>

{#if proto.passkey !== 'created'}
	<Onboard
		step="passkey"
		title="You still need a passkey"
		lead="It looks like you skipped it. Foyer needs a passkey before you can continue."
		primary={{ label: 'Set up passkey', onclick: () => go('/idp/add-passkey') }}
	/>
{:else}
	<Onboard
		step="passkey"
		title="Passkey created"
		lead="Now sign in with it once, to check it works."
		primary={{ label: 'Sign in with passkey', onclick: signIn }}
	/>
{/if}
