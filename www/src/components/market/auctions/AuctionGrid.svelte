<script lang="ts">
	import { createEventDispatcher } from 'svelte';
	import { gsap } from 'gsap';
	import { ScrollTrigger } from 'gsap/ScrollTrigger';
	import type { Auction } from '#lib/types.js';
	import AuctionCard from './AuctionCard.svelte';

	// Register GSAP plugins
	gsap.registerPlugin(ScrollTrigger);

	// Create an event dispatcher
	const dispatch = createEventDispatcher<{
		bid: { auctionId: string };
	}>();

	export let auctions: Auction[] = [];
	export let loading = false;
	export let hasNextPage = false;
	export let loadMore = () => {}; // Function to load more auctions

	function createScrollTrigger() {
		ScrollTrigger.create({
			trigger: '#auction-grid',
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

	// When auctions change, recreate the scroll trigger
	$: if (auctions.length > 0) {
		setTimeout(() => {
			createScrollTrigger();
		}, 1000);
	}

	// Handle bid event from AuctionCard
	function handleBid(event: CustomEvent<{ auctionId: string }>) {
		dispatch('bid', event.detail);
	}
</script>

<div id="auction-grid" class="grid grid-cols-1 gap-6 p-4 sm:grid-cols-2 xl:grid-cols-4">
	{#each auctions as auction (auction.id)}
		<div class="h-full">
			<AuctionCard {auction} />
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
		<div class="text-ink-faint col-span-full py-8 text-center">No more auctions</div>
	{/if}

	{#if auctions.length === 0 && !loading}
		<div class="text-ink-faint col-span-full py-8 text-center">No auctions found</div>
	{/if}
</div>
