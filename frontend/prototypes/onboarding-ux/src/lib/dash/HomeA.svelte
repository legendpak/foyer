<script>
	// A · Shelves: Notice banner, then swipeable media shelves: continue watching, recently added, your requests.
	import { PlusIcon } from '@lucide/svelte';
	import { CarouselItem } from '@ui-sdk/svelte/carousel';
	import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/svelte/segmented-control';
	import NoticeBanner from '#lib/media/NoticeBanner.svelte';
	import Poster from '#lib/media/Poster.svelte';
	import Shelf from '#lib/media/Shelf.svelte';
	import { continueWatching, myRequests, proto, recentlyAdded } from '#lib/proto.svelte.js';
	import RequestRow from './RequestRow.svelte';
	let kind = $state('movies');
</script>

<main class="flex flex-col gap-8 pt-4">
	<div class="flex flex-col gap-3 px-4">
		<NoticeBanner />
		<h1 class="mt-2 text-3xl font-bold">Hi {proto.memberName}</h1>
	</div>

	<Shelf title="Continue watching">
		{#each continueWatching as c (c.id)}
			<CarouselItem class="basis-[78%] shrink-0">
				<Poster title={c.title} wide progress={c.progress} />
				<p class="mt-2 truncate font-medium">{c.title}</p>
				<p class="text-sm text-muted-fg">{c.sub} · {c.left}</p>
			</CarouselItem>
		{/each}
	</Shelf>

	<section class="flex flex-col gap-3">
		<div class="flex items-center justify-between px-4">
			<h2 class="text-xl font-semibold">Recently added</h2>
			<SegmentedControl bind:value={kind} aria-label="Kind">
				<SegmentedControlIndicator />
				<SegmentedControlItem value="movies">Movies</SegmentedControlItem>
				<SegmentedControlItem value="shows">Shows</SegmentedControlItem>
			</SegmentedControl>
		</div>
		<Shelf label="Recently added {kind}">
			{#each recentlyAdded[kind] as m (m.id)}
				<CarouselItem class="basis-[42%] shrink-0">
					<Poster title={m.title} badge={m.badge} />
					<p class="mt-2 truncate font-medium">{m.title}</p>
					<p class="text-sm text-muted-fg">added {m.added}</p>
				</CarouselItem>
			{/each}
		</Shelf>
	</section>

	<section class="flex flex-col gap-2 px-4">
		<div class="flex items-center justify-between">
			<h2 class="text-xl font-semibold">Your requests</h2>
			<a href="https://requests.example.test" target="_blank" rel="noreferrer" data-slot="button" class="gap-1 text-sm no-underline"><PlusIcon aria-hidden="true" class="size-4" />Request</a>
		</div>
		<ul class="divide-y divide-line rounded-ui border border-line bg-muted px-4">
			{#each myRequests as r (r.id)}<RequestRow {r} />{/each}
		</ul>
	</section>
</main>
