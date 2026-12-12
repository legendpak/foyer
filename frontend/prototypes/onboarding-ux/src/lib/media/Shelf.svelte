<script>
	// A titled horizontal shelf on UI SDK Carousel (native scrolling, swipe works).
	import { ArrowRightIcon } from '@lucide/svelte';
	import { Carousel, CarouselContent, CarouselViewport } from '@ui-sdk/svelte/carousel';
	let { title = '', label = '', hint = '', href = '', children } = $props();
</script>

<section class="flex flex-col gap-3">
	{#if title}
		<div class="flex items-end justify-between gap-3 px-4">
			<h2 class="text-xl font-semibold">{title}</h2>
			{#if href}<a {href} class="flex shrink-0 items-center gap-1 text-sm text-primary">View all <ArrowRightIcon aria-hidden="true" class="size-4" /></a>{/if}
		</div>
	{/if}
	{#if hint}<p class="-mt-2 px-4 text-sm text-muted-fg">{hint}</p>{/if}
	<Carousel aria-label={title || label} class="shelf">
		<CarouselViewport class="px-4 scroll-px-4">
			<CarouselContent class="gap-3">{@render children()}</CarouselContent>
		</CarouselViewport>
	</Carousel>
</section>
