<script>
	// PROTOTYPE switcher: variant arrows plus a stub-state panel. Always shown: this branch is never merged.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { proto, VARIANTS, variant } from '#lib/proto.svelte.js';

	const keys = Object.keys(VARIANTS);
	let open = $state(false);

	function cycle(d) {
		const i = (keys.indexOf(variant()) + d + keys.length) % keys.length;
		const u = new URL(page.url);
		u.searchParams.set('variant', keys[i]);
		goto(u, { replaceState: true, keepFocus: true, noScroll: true });
	}

	function onkey(e) {
		const t = /** @type {HTMLElement} */ (e.target);
		if (t.closest('input, textarea, [contenteditable]')) return;
		if (e.key === 'ArrowLeft') cycle(-1);
		if (e.key === 'ArrowRight') cycle(1);
	}

	const jumps = [
		['/invite', 'Invite'],
		['/open-in-browser', 'In-app'],
		['/passkey', 'Passkey'],
		['/idp/add-passkey', 'IdP'],
		['/welcome-back', 'Return'],
		['/media-password', 'Password'],
		['/done', 'Done'],
		['/dashboard', 'Dashboard'],
		['/csp', 'CSP test']
	];
</script>

<svelte:window onkeydown={onkey} />

<div class="proto-bar">
	{#if open}
		<div class="proto-panel">
			<div class="proto-row">
				<label>Member <select bind:value={proto.kind}><option value="new">new</option><option value="existing">existing</option></select></label>
				<label>Invite <select bind:value={proto.inviteState}><option>valid</option><option>expired</option><option>used</option></select></label>
			</div>
			<div class="proto-row">
				<label><input type="checkbox" bind:checked={proto.inApp} /> in-app browser</label>
				<label>Passkey <select bind:value={proto.passkey}><option>none</option><option>skipped</option><option>created</option></select></label>
			</div>
			<div class="proto-row proto-jumps">
				{#each jumps as [p, l]}
					<a href={`${p}?variant=${variant()}`} onclick={() => (open = false)}>{l}</a>
				{/each}
			</div>
			<pre>{JSON.stringify({ path: page.url.pathname, ...proto }, null, 0)}</pre>
		</div>
	{/if}
	<div class="proto-pill">
		<button onclick={() => cycle(-1)} aria-label="Previous variant">←</button>
		<span>{variant()} · {VARIANTS[variant()]}</span>
		<button onclick={() => cycle(1)} aria-label="Next variant">→</button>
		<button onclick={() => (open = !open)} aria-label="Prototype state">⚙</button>
	</div>
</div>

<style>
	.proto-bar {
		position: fixed; left: 50%; bottom: calc(env(safe-area-inset-bottom) + 0.5rem); transform: translateX(-50%);
		z-index: 9999; display: flex; flex-direction: column; align-items: center; gap: 0.4rem;
		font: 12px/1.3 ui-monospace, monospace; width: max-content; max-width: 96vw;
	}
	.proto-pill { display: flex; gap: 0.25rem; align-items: center; background: #ff0; color: #000; border-radius: 999px; padding: 0.2rem 0.4rem; box-shadow: 0 2px 10px #0008; opacity: 0.92; }
	.proto-pill button { background: none; border: 0; color: inherit; font: inherit; padding: 0.3rem 0.5rem; }
	.proto-panel { background: #111; color: #ff0; border: 1px solid #ff0; border-radius: 0.5rem; padding: 0.5rem; width: 94vw; max-width: 28rem; }
	.proto-row { display: flex; flex-wrap: wrap; gap: 0.6rem; margin-bottom: 0.4rem; }
	.proto-row select { background: #222; color: #ff0; border: 1px solid #555; font: inherit; }
	.proto-jumps a { color: #ff0; }
	pre { white-space: pre-wrap; word-break: break-all; color: #aaa; margin: 0; }
</style>
