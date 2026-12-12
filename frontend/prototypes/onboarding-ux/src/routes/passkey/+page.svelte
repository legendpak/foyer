<script>
	import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from '@ui-sdk/svelte/dialog';
	import Onboard from '#lib/Onboard.svelte';
	import { go, proto } from '#lib/proto.svelte.js';
</script>

<Onboard
	step="passkey"
	title={proto.passkey === 'skipped' ? 'You still need a passkey' : 'Create a passkey'}
	lead={proto.passkey === 'skipped'
		? 'It looks like you skipped it. Foyer needs a passkey before you can continue.'
		: 'Sign in with your face, fingerprint or screen lock. No password to remember.'}
	primary={{ label: 'Set up passkey', onclick: () => go('/idp/add-passkey') }}
>
	<div data-slot="stack" class="text-sm">
		<p class="font-semibold">You'll leave Foyer for a moment</p>
		<ol class="list-decimal pl-5">
			<li>Tap <b>Add passkey</b> on the sign-in page. Don't tap Skip.</li>
			<li>Then come back: tap <b>My apps</b>, then <b>Foyer</b>, then <b>Launch</b>.</li>
		</ol>
		<Dialog>
			<DialogTrigger class="self-start">What's a passkey?</DialogTrigger>
			<DialogBackdrop />
			<DialogContent>
				<div data-slot="stack">
					<DialogTitle>What's a passkey?</DialogTitle>
					<DialogDescription>
						A passkey is stored on your phone or in your password manager. You unlock it the same way you unlock your
						phone. Nobody can guess it or trick you into typing it on a fake site.
					</DialogDescription>
				</div>
				<div data-slot="row"><DialogClose data-variant="solid">Got it</DialogClose></div>
			</DialogContent>
		</Dialog>
	</div>
</Onboard>
