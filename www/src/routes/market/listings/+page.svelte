<script lang="ts">
	import { getListings, type ListingSearch } from '#lib/market/api.js';
	import ListingCard from '#lib/market/ListingCard.svelte';
	import ListingModal from '#lib/market/ListingModal.svelte';
	import { PagedSearch } from '#lib/market/paged.svelte.js';
	import SaleGrid from '#lib/market/SaleGrid.svelte';
	import { marketSearch } from '#lib/market/search.svelte.js';
	import type { Listing } from '#lib/types.js';

	const listings = new PagedSearch<Listing, ListingSearch>(getListings);
	let selected = $state.raw<Listing | null>(null);

	$effect(() => {
		listings.start({ query: marketSearch.query });
	});
</script>

<svelte:head>
	<title>Listings · RWBYzon</title>
	<meta
		name="description"
		content="Every card listing on RWBYzon, the player-run market of RWBY Adventures."
	/>
	<link rel="canonical" href="https://rwbyadventures.com/market/listings/" />
	<meta property="og:title" content="Listings · RWBYzon" />
	<meta
		property="og:description"
		content="Every card listing on RWBYzon, the player-run market of RWBY Adventures."
	/>
	<meta property="og:url" content="https://rwbyadventures.com/market/listings/" />
</svelte:head>

<div class="mx-auto px-4 lg:px-16">
	<h1 class="font-display text-ink-hi p-4 text-2xl font-bold tracking-tight">Listings</h1>

	<SaleGrid id="listing-grid" sales={listings} noun="listings">
		{#snippet card(listing)}
			<ListingCard {listing} onselect={(l) => (selected = l)} />
		{/snippet}
	</SaleGrid>
</div>

{#if selected}
	<ListingModal listing={selected} onclose={() => (selected = null)} />
{/if}
