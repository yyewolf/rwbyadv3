<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { gsap } from 'gsap';
	import { Panel } from '@rwby/design-core';
	import { getLatestListings, getLatestAuctions, marketSSE } from '#lib/market.js';
	import type { Listing, Auction } from '#lib/types.js';
	import ListingModal from '../../components/market/listings/ListingModal.svelte';
	import AuctionModal from '../../components/market/auctions/AuctionModal.svelte';
	import FeaturedListings from '../../components/market/listings/FeaturedListings.svelte';
	import FeaturedAuctions from '../../components/market/auctions/FeaturedAuctions.svelte';

	// References for animation
	let heroSection: HTMLElement;
	let featuredListingCards: HTMLElement;
	let featuredAuctionCards: HTMLElement;

	// Modal states
	let selectedListing: Listing | null = null;
	let showListingModal = false;
	let selectedAuction: Auction | null = null;
	let showAuctionModal = false;

	// State for latest listings and auctions
	let latestListings: Listing[] = [];
	let latestAuctions: Auction[] = [];
	let isListingsLoading = true;
	let isAuctionsLoading = true;
	let listingsError: string | null = null;
	let auctionsError: string | null = null;

	// Subscribe to SSE updates for latest listings and auctions
	const unsubscribeListings = marketSSE.latestListings.subscribe((listings) => {
		latestListings = listings;
		isListingsLoading = false;
	});

	const unsubscribeAuctions = marketSSE.latestAuctions.subscribe((auctions) => {
		latestAuctions = auctions;
		isAuctionsLoading = false;
	});

	// Function to animate cards when they update
	function animateCards(container: HTMLElement | undefined) {
		if (!container) return;

		setTimeout(() => {
			gsap.fromTo(
				container?.querySelectorAll('.featured-card'),
				{ opacity: 0, y: 20, scale: 0.95 },
				{
					opacity: 1,
					y: 0,
					scale: 1,
					stagger: 0.1,
					duration: 0.6,
					ease: 'back.out(1.2)'
				}
			);
		}, 100);
	}

	onMount(async () => {
		// Hero section animation
		gsap.fromTo(
			heroSection,
			{ opacity: 0, y: 30 },
			{ opacity: 1, y: 0, duration: 0.8, ease: 'power2.out' }
		);

		// Connect to SSE and fetch initial data
		marketSSE.connect();

		// Fetch latest listings initially (will be updated by SSE afterward)
		try {
			const listingsResponse = await getLatestListings();
			latestListings = listingsResponse.data ?? [];
			isListingsLoading = false;

			// Run animations after data is loaded
			animateCards(featuredListingCards);
		} catch (e) {
			listingsError = e instanceof Error ? e.message : 'Failed to fetch listings';
			isListingsLoading = false;
		}

		// Fetch latest auctions initially
		try {
			const auctionsResponse = await getLatestAuctions();
			latestAuctions = auctionsResponse.data ?? [];
			isAuctionsLoading = false;
			// Animate auction cards after they load
			animateCards(featuredAuctionCards);
		} catch (e) {
			auctionsError = e instanceof Error ? e.message : 'Failed to fetch auctions';
			isAuctionsLoading = false;
		}
	});

	// Clean up SSE connection and subscription when component unmounts
	onDestroy(() => {
		unsubscribeListings();
		unsubscribeAuctions();
		marketSSE.disconnect();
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
	<section
		bind:this={heroSection}
		class="relative mb-12 overflow-hidden rounded-[var(--ra-radius-lg)]"
	>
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
		<FeaturedAuctions
			auctions={latestAuctions}
			isLoading={isAuctionsLoading}
			error={auctionsError}
			bind:featuredCards={featuredAuctionCards}
			on:select={(event) => {
				selectedAuction = latestAuctions.find((a) => a.id === event.detail.auctionId) || null;
				if (selectedAuction) showAuctionModal = true;
			}}
		/>
	</section>

	<!-- Latest Listings Section -->
	<section class="mb-16">
		<h2 class="font-display text-ink-hi mb-6 text-2xl font-bold tracking-tight">Latest Listings</h2>
		<FeaturedListings
			listings={latestListings}
			isLoading={isListingsLoading}
			error={listingsError}
			bind:featuredCards={featuredListingCards}
			on:select={(event) => {
				selectedListing = latestListings.find((l) => l.id === event.detail.listingId) || null;
				if (selectedListing) showListingModal = true;
			}}
		/>
	</section>

	{#if selectedListing && showListingModal}
		<ListingModal
			listing={selectedListing}
			show={showListingModal}
			on:close={() => (showListingModal = false)}
		/>
	{/if}

	{#if selectedAuction && showAuctionModal}
		<AuctionModal
			auction={selectedAuction}
			show={showAuctionModal}
			onclose={() => (showAuctionModal = false)}
		/>
	{/if}
</div>
