<script lang="ts">
	import { getAuctions, type AuctionFilters, type AuctionSearch } from '#lib/market/api.js';
	import AuctionCard from '#lib/market/AuctionCard.svelte';
	import AuctionFiltersPanel from '#lib/market/AuctionFilters.svelte';
	import AuctionModal from '#lib/market/AuctionModal.svelte';
	import { PagedSearch } from '#lib/market/paged.svelte.js';
	import SaleGrid from '#lib/market/SaleGrid.svelte';
	import { marketSearch } from '#lib/market/search.svelte.js';
	import type { Auction } from '#lib/types.js';

	const auctions = new PagedSearch<Auction, AuctionSearch>(getAuctions);
	let filters = $state.raw<AuctionFilters>({ minPrice: null, maxPrice: null, sort: 'ending_soon' });
	let selected = $state.raw<Auction | null>(null);

	$effect(() => {
		auctions.start({ query: marketSearch.query, ...filters });
	});
</script>

<svelte:head>
	<title>Auctions · RWBYzon</title>
	<meta
		name="description"
		content="Live card auctions on RWBYzon, the player-run market of RWBY Adventures."
	/>
	<link rel="canonical" href="https://rwbyadventures.com/market/auctions/" />
	<meta property="og:title" content="Auctions · RWBYzon" />
	<meta
		property="og:description"
		content="Live card auctions on RWBYzon, the player-run market of RWBY Adventures."
	/>
	<meta property="og:url" content="https://rwbyadventures.com/market/auctions/" />
</svelte:head>

<div class="mx-auto px-4 lg:px-16">
	<h1 class="font-display text-ink-hi p-4 text-2xl font-bold tracking-tight">Auctions</h1>

	<AuctionFiltersPanel bind:filters />

	<SaleGrid id="auction-grid" sales={auctions} noun="auctions">
		{#snippet card(auction)}
			<AuctionCard {auction} onselect={(a) => (selected = a)} />
		{/snippet}
	</SaleGrid>
</div>

{#if selected}
	<AuctionModal auction={selected} onclose={() => (selected = null)} />
{/if}
