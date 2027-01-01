<script lang="ts">
	import { onMount } from 'svelte';
	import { Panel } from '@rwby/design-core';
	import { getLatestAuctions, getLatestListings } from '#lib/market/api.js';
	import AuctionCard from '#lib/market/AuctionCard.svelte';
	import AuctionModal from '#lib/market/AuctionModal.svelte';
	import FeaturedRow from '#lib/market/FeaturedRow.svelte';
	import ListingCard from '#lib/market/ListingCard.svelte';
	import ListingModal from '#lib/market/ListingModal.svelte';
	import { live } from '#lib/market/live.svelte.js';
	import type { Auction, Listing } from '#lib/types.js';

	let selectedListing = $state.raw<Listing | null>(null);
	let selectedAuction = $state.raw<Auction | null>(null);
	let listingsError = $state<string | null>(null);
	let auctionsError = $state<string | null>(null);

	// The live feed sends the latest sales when it opens. These requests show
	// them without it, and never replace what it already brought.
	onMount(() => {
		getLatestListings().then((res) => {
			if (res.meta.success) live.latestListings ??= res.data ?? [];
			else listingsError = res.error.message ?? 'Failed to fetch listings';
		});
		getLatestAuctions().then((res) => {
			if (res.meta.success) live.latestAuctions ??= res.data ?? [];
			else auctionsError = res.error.message ?? 'Failed to fetch auctions';
		});
	});
</script>

<svelte:head>
	<title>RWBYzon · RWBY Adventures</title>
	<meta
		name="description"
		content="The player-run market of RWBY Adventures: browse card listings, bid in live auctions and buy from other players."
	/>
	<link rel="canonical" href="https://rwbyadventures.com/market/" />
	<meta property="og:title" content="RWBYzon · RWBY Adventures" />
	<meta
		property="og:description"
		content="The player-run market of RWBY Adventures: browse card listings, bid in live auctions and buy from other players."
	/>
	<meta property="og:url" content="https://rwbyadventures.com/market/" />
</svelte:head>

{#snippet ctaButton(href: string, label: string, kind: 'primary' | 'ghost' = 'primary')}
	<a
		{href}
		class="font-display inline-flex items-center justify-center rounded-[var(--ra-radius-md)] border font-semibold tracking-wider uppercase transition duration-150 ease-[var(--ra-ease-out)] select-none hover:brightness-110 active:translate-y-px {kind ===
		'primary'
			? 'border-torch-dim text-canvas-0 bg-[linear-gradient(180deg,var(--ra-torch-bright),var(--ra-torch)_55%,var(--ra-torch-dim))] px-6 py-2.5 text-base'
			: 'border-line bg-surface text-ink px-5 py-2.5 text-sm'}"
	>
		{label}
	</a>
{/snippet}

<div>
	<!-- Hero Section -->
	<section class="relative mb-12 overflow-hidden rounded-[var(--ra-radius-lg)]">
		<Panel variant="void">
			<div class="relative">
				<h1
					class="font-display text-ink-hi text-3xl font-bold tracking-tight sm:text-4xl md:text-5xl"
				>
					Welcome to RWBYzon
				</h1>
				<p class="text-ink mt-4 max-w-3xl text-lg">
					The player-run market for RWBY cards. Find rare cards, complete your collection, and
					connect with fellow hunters.
				</p>
				<div class="mt-8 flex flex-wrap gap-4">
					{@render ctaButton('/market/listings/', 'Browse Listings')}
					{@render ctaButton('/market/auctions/', 'View Auctions', 'ghost')}
				</div>
			</div>

			<!-- Decorative torch glow -->
			<div
				class="pointer-events-none absolute -right-8 -bottom-16 h-48 w-48 rounded-full opacity-20 blur-3xl"
				style="background-color: var(--ra-torch);"
			></div>
		</Panel>
	</section>

	<!-- Latest Auctions Section -->
	<section class="mb-16">
		<h2 class="font-display text-ink-hi mb-6 text-2xl font-bold tracking-tight">Latest Auctions</h2>
		<FeaturedRow sales={live.latestAuctions} error={auctionsError}>
			{#snippet card(auction)}
				<AuctionCard {auction} onselect={(a) => (selectedAuction = a)} />
			{/snippet}
		</FeaturedRow>
	</section>

	<!-- Latest Listings Section -->
	<section class="mb-16">
		<h2 class="font-display text-ink-hi mb-6 text-2xl font-bold tracking-tight">Latest Listings</h2>
		<FeaturedRow sales={live.latestListings} error={listingsError}>
			{#snippet card(listing)}
				<ListingCard {listing} onselect={(l) => (selectedListing = l)} />
			{/snippet}
		</FeaturedRow>
	</section>

	{#if selectedListing}
		<ListingModal listing={selectedListing} onclose={() => (selectedListing = null)} />
	{/if}
	{#if selectedAuction}
		<AuctionModal auction={selectedAuction} onclose={() => (selectedAuction = null)} />
	{/if}
</div>
