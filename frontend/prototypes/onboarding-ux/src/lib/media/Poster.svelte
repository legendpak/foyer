<script>
	// Placeholder poster: a gradient chosen from the title, the title set in the artwork, optional badge and progress.
	// Real posters would come through Admin (same origin), so img-src 'self' still holds.
	import { Progress, ProgressIndicator, ProgressTrack } from '@ui-sdk/svelte/progress';
	let { title, badge = '', progress = null, wide = false, class: cls = '' } = $props();
	const looks = [
		'from-rose-700 via-orange-600 to-amber-400',
		'from-sky-900 via-cyan-700 to-teal-400',
		'from-indigo-950 via-violet-800 to-fuchsia-500',
		'from-emerald-950 via-emerald-700 to-lime-400',
		'from-stone-900 via-stone-600 to-amber-200',
		'from-slate-950 via-blue-900 to-sky-500'
	];
	const look = $derived(looks[[...title].reduce((a, c) => a + c.charCodeAt(0), 0) % looks.length]);
</script>

<div class="relative overflow-hidden rounded-ui bg-gradient-to-br {look} {wide ? 'aspect-video' : 'aspect-[2/3]'} {cls}">
	<span class="absolute inset-x-3 bottom-4 text-lg leading-tight font-black tracking-tight text-white uppercase drop-shadow">{title}</span>
	{#if badge}<span class="absolute top-2 left-2 rounded-full bg-black/60 px-2.5 py-0.5 text-xs font-semibold text-white">{badge}</span>{/if}
	{#if progress !== null}
		<Progress value={progress} aria-label="Watched" class="absolute inset-x-0 bottom-0 watch-bar">
			<ProgressTrack><ProgressIndicator /></ProgressTrack>
		</Progress>
	{/if}
</div>

<style>
	:global(.watch-bar [data-slot='progress-track']) { height: 0.25rem; border-radius: 0; background: rgb(255 255 255 / 0.2); }
	:global(.watch-bar [data-slot='progress-indicator']) { background: var(--ui-primary); border-radius: 0; }
</style>
