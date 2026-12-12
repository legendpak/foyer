<script>
	import { EyeIcon, EyeOffIcon } from '@lucide/svelte';
	import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/svelte/field';
	import { Meter, MeterIndicator, MeterLabel, MeterTrack } from '@ui-sdk/svelte/meter';
	import { PasswordInput, PasswordInputControl, PasswordInputToggle } from '@ui-sdk/svelte/password-input';
	import Onboard from '#lib/Onboard.svelte';
	import { go, proto } from '#lib/proto.svelte.js';
	import { toast } from '#lib/toast.js';

	let value = $state('');
	let serverError = $state('');
	// Stub of the server's check (NIST 800-63B-4): 15+ characters, no context words, zxcvbn >= 3, then breach check.
	const len = $derived([...value].length);
	const context = $derived(/sam|foyer|media/i.test(value));
	const score = $derived(Math.min(4, Math.floor(len / 5) + (new Set(value).size > 10 ? 1 : 0) - (context ? 2 : 0)));
	const ok = $derived(len >= 15 && !context);
	const words = ['Too weak', 'Too weak', 'Weak', 'Good', 'Strong'];

	function save() {
		if (/password|letmein|123456/i.test(value)) {
			serverError = 'This password has appeared in a data breach. Choose another one.';
			return;
		}
		proto.mediaPasswordSet = true;
		toast('Media password saved');
		go('/done');
	}
</script>

<Onboard
	step="media-password"
	title="Choose your media password"
	lead="You'll type this on your TV and in phone apps for Media. A short sentence is easiest."
	primary={{ label: 'Save password', onclick: save, disabled: !ok }}
>
	<Field name="media-password" invalid={!!serverError}>
		<FieldLabel>Media password</FieldLabel>
		<PasswordInput bind:value onValueChange={() => (serverError = "")}>
			<PasswordInputControl autocomplete="new-password" />
			<PasswordInputToggle aria-label="Show password">
				{#snippet children(state)}
					{#if state.visible}<EyeOffIcon aria-hidden="true" />{:else}<EyeIcon aria-hidden="true" />{/if}
				{/snippet}
			</PasswordInputToggle>
		</PasswordInput>
		{#if serverError}<FieldError>{serverError}</FieldError>{/if}
		<FieldDescription>
			{#if len < 15}At least 15 characters ({len}/15).{:else if context}Don't use your name or the service's name.{:else}Looks good.{/if}
		</FieldDescription>
	</Field>
	<Meter value={Math.max(0, score) * 25} class="mt-3">
		<MeterLabel class="text-xs">Strength: {words[Math.max(0, score)]}</MeterLabel>
		<MeterTrack><MeterIndicator /></MeterTrack>
	</Meter>
</Onboard>
