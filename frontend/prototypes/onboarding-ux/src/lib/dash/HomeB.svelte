<script>
	// B · Stats first: your numbers for a period, a "continue watching" card, then a poster grid and requests.
	import { ClapperboardIcon, ClockIcon, InboxIcon, PlayIcon, SparklesIcon } from '@lucide/svelte';
	import { Button } from '@ui-sdk/svelte/button';
	import { Progress, ProgressIndicator, ProgressTrack } from '@ui-sdk/svelte/progress';
	import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/svelte/segmented-control';
	import NoticeBanner from '#lib/media/NoticeBanner.svelte';
	import Poster from '#lib/media/Poster.svelte';
	import { continueWatching, myRequests, myStats, recentlyAdded } from '#lib/proto.svelte.js';
	import RequestRow from './RequestRow.svelte';
	let period = $state('30d');
	const s = $derived(myStats[period]);
	const now = continueWatching[0];
	const grid = [...recentlyAdded.shows.slice(0, 2), ...recentlyAdded.movies.slice(0, 4)];
	const cards = $derived([
		{ icon: PlayIcon, value: s.plays, label: 'Plays' },
		{ icon: ClockIcon, value: s.watch, label: 'Watch time' },
		{ icon: InboxIcon, value: s.requests, label: 'Requests' },
		{ icon: SparklesIcon, value: `+${s.added}`, label: 'Added to Media' }
	]);
</script>

<main class="flex flex-col gap-6 px-4 pt-4">
	<NoticeBanner />

	<div class="flex items-center justify-between">
		<h1 class="text-2xl font-bold">Your viewing</h1>
		<SegmentedControl bind:value={period} aria-label="Period">
			<SegmentedControlIndicator />
			<SegmentedControlItem value="7d">7d</SegmentedControlItem>
			<SegmentedControlItem value="30d">30d</SegmentedControlItem>
			<SegmentedControlItem value="all">All</SegmentedControlItem>
		</SegmentedControl>
	</div>

	<div class="grid grid-cols-2 gap-3">
		{#each cards as c (c.label)}
			<div class="flex items-center gap-3 rounded-ui border border-line bg-muted p-3">
				<span class="grid size-10 shrink-0 place-items-center rounded-lg bg-primary-soft text-primary"><c.icon aria-hidden="true" class="size-5" /></span>
				<span><span class="block text-xl leading-tight font-bold">{c.value}</span><span class="text-sm text-muted-fg">{c.label}</span></span>
			</div>
		{/each}
	</div>

	<section class="flex flex-col gap-3">
		<h2 class="flex items-center gap-2 text-xl font-semibold"><ClapperboardIcon aria-hidden="true" class="size-5 text-primary" />Continue watching</h2>
		<div class="flex gap-4 rounded-ui border border-line bg-muted p-3">
			<Poster title={now.title} class="w-24 shrink-0" />
			<div class="flex min-w-0 flex-1 flex-col justify-center gap-2">
				<p class="truncate text-lg font-semibold">{now.title}</p>
				<p class="text-sm text-muted-fg">{now.sub}</p>
				<Progress value={now.progress} aria-label="Watched"><ProgressTrack><ProgressIndicator /></ProgressTrack></Progress>
				<p class="text-xs text-muted-fg">{now.left}</p>
				<a href="https://media.example.test" target="_blank" rel="noreferrer" data-slot="button" data-variant="solid" class="self-start no-underline">Resume</a>
			</div>
		</div>
	</section>

	<section class="flex flex-col gap-3">
		<h2 class="text-xl font-semibold">New for you</h2>
		<div class="grid grid-cols-2 gap-x-3 gap-y-4">
			{#each grid as m (m.id)}
				<div><Poster title={m.title} badge={m.badge} /><p class="mt-2 truncate font-medium">{m.title}</p><p class="text-sm text-muted-fg">added {m.added}</p></div>
			{/each}
		</div>
	</section>

	<section class="flex flex-col gap-2">
		<h2 class="text-xl font-semibold">Your requests</h2>
		<ul class="divide-y divide-line rounded-ui border border-line bg-muted px-4">
			{#each myRequests as r (r.id)}<RequestRow {r} />{/each}
		</ul>
	</section>
</main>
