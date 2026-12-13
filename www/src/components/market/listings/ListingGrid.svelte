<script lang="ts">
	import { gsap } from 'gsap';
	import { ScrollTrigger } from 'gsap/ScrollTrigger';
	import type { Listing } from '#lib/types.js';
	import ListingCard from './ListingCard.svelte';

	// Register GSAP plugins
	gsap.registerPlugin(ScrollTrigger);

	export let listings: Listing[] = [];
	export let loading = false;
	export let hasNextPage = false;
	export let loadMore = () => {}; // Function to load more listings

	function createScrollTrigger() {
		ScrollTrigger.create({
			trigger: '#listing-grid',
			start: 'bottom bottom+=200px',
			end: 'bottom bottom',
			onEnter: () => {
				if (!loading && hasNextPage) {
					loadMore();
				}
			},
			once: true
		});
	}

	// when listings change, recreate the scroll trigger
	$: if (listings.length > 0) {
		setTimeout(() => {
			createScrollTrigger();
		}, 1000);
	}
</script>

<div id="listing-grid" class="grid grid-cols-1 gap-6 p-4 sm:grid-cols-2 xl:grid-cols-4">
	{#each listings as listing (listing.id)}
		<div class="h-full">
			<ListingCard {listing} />
		</div>
	{/each}

	{#if hasNextPage}
		<div class="col-span-full flex justify-center py-4">
			<div
				class="border-torch inline-block h-8 w-8 animate-spin rounded-full border-4 border-solid border-r-transparent align-[-0.125em] motion-reduce:animate-[spin_1.5s_linear_infinite]"
				role="status"
			>
				<span class="sr-only">Loading...</span>
			</div>
		</div>
	{/if}

	{#if !hasNextPage && !loading}
		<div class="text-ink-faint col-span-full py-8 text-center">No more listings</div>
	{/if}

	{#if listings.length === 0 && !loading}
		<div class="text-ink-faint col-span-full py-8 text-center">No listings found</div>
	{/if}
</div>
