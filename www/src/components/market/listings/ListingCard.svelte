<script lang="ts">
	import { createEventDispatcher, onMount, onDestroy } from 'svelte';
	import { GameCard, Panel, Button, LienAmount, RarityBadge, Skeleton } from '@rwby/design-core';
	import { gsap } from 'gsap';
	import type { Listing } from '#lib/types.js';
	import { marketSSE } from '#lib/market.js';
	import { formatIv, getCardIconUri } from '#lib/card.js';

	export let listing: Listing | null = null;

	// DOM reference for animation
	let cardElement: HTMLElement;

	// Removal state
	let isRemoved = '';
	let removalSubscription: { unsubscribe: () => void } | null = null;

	const dispatch = createEventDispatcher<{
		purchase: { listingId: string };
	}>();

	function openPurchaseModal() {
		// Announce to the page so it can open the purchase modal
		const event = new CustomEvent('openModal', {
			detail: { listingId: listing?.id }
		});
		document.dispatchEvent(event);

		dispatch('purchase', { listingId: listing?.id ?? '' });
	}

	// Handler for listing removal
	function handleListingRemoval(removalData: any) {
		if (!listing) return;

		isRemoved = removalData?.id ?? '';

		// Animate the card to indicate removal
		if (cardElement?.id === `listing-card-${listing.id}`) {
			gsap.to(cardElement, {
				filter: 'blur(3px) grayscale(80%)',
				opacity: 0.7,
				duration: 0.5,
				ease: 'power2.out'
			});
		}
	}

	// Set up subscription on component mount
	onMount(() => {
		if (listing) {
			removalSubscription = marketSSE.subscribe(
				`listing_${listing.id}_remove`,
				handleListingRemoval
			);
		}
	});

	// Clean up subscription on component destroy
	onDestroy(() => {
		if (removalSubscription) {
			removalSubscription.unsubscribe();
		}
	});
</script>

{#if !listing}
	<Panel variant="stone">
		<Skeleton variant="card" />
	</Panel>
{:else}
	<!-- One card per listing: the game card is the whole surface. -->
	<div
		bind:this={cardElement}
		id="listing-card-{listing.id}"
		class="card-root relative flex h-full flex-col transition-transform duration-300 hover:-translate-y-1"
	>
		<GameCard
			icon={getCardIconUri(listing.edges.card.card_type)}
			cutout
			name={listing.edges.card.edges.type.name}
			rarity={listing.edges.card.rarity ?? 0}
			level={listing.edges.card.level}
			iv={formatIv(listing.edges.card.individual_value)}
			ev={listing.edges.card.effort_value}
			size="sm"
		>
			{#snippet header()}
				<span class="whitespace-nowrap">
					<RarityBadge rarity={listing.edges.card.rarity ?? 0} />
				</span>
			{/snippet}
			{#snippet footer()}
				<div class="flex w-full flex-col gap-1">
					<div class="flex items-baseline justify-between gap-2 whitespace-nowrap">
						<LienAmount amount={listing.price} size="sm" compact />
						{#if listing.edges.owned_by?.username}
							<span
								class="text-ink-faint min-w-0 truncate text-xs"
								title={`Sold by ${listing.edges.owned_by.username}`}
							>
								by {listing.edges.owned_by.username}
							</span>
						{/if}
					</div>
					{#if !isRemoved}
						<Button size="sm" onclick={openPurchaseModal}>Purchase</Button>
					{:else}
						<Button size="sm" variant="ghost" disabled>No longer available</Button>
					{/if}
				</div>
			{/snippet}
		</GameCard>

		{#if isRemoved == listing?.id}
			<!-- Overlay with "Listing Removed" message -->
			<div class="absolute inset-0 flex items-center justify-center">
				<!-- backdrop -->
				<div class="bg-canvas-0/70 absolute inset-0 z-10"></div>
				<div
					class="border-line bg-canvas-0 z-20 rounded-[var(--ra-radius-lg)] border px-4 py-3 text-center"
				>
					<svg
						class="text-ink-faint mx-auto mb-2 h-12 w-12"
						fill="currentColor"
						viewBox="0 0 20 20"
						xmlns="http://www.w3.org/2000/svg"
					>
						<path
							fill-rule="evenodd"
							d="M4.293 4.293a1 1 0 011.414 0L10 8.586l4.293-4.293a1 1 0 111.414 1.414L11.414 10l4.293 4.293a1 1 0 01-1.414 1.414L10 11.414l-4.293 4.293a1 1 0 01-1.414-1.414L8.586 10 4.293 5.707a1 1 0 010-1.414z"
							clip-rule="evenodd"
						></path>
					</svg>
					<p class="font-display text-ink-hi text-lg font-bold">Listing Removed</p>
					<p class="text-ink mt-1 text-sm">This listing is no longer available</p>
				</div>
			</div>
		{/if}
	</div>
{/if}

<style>
	/* One card per listing: the game card fills the cell, capped so wide
	   columns keep a card-shaped surface. */
	.card-root {
		align-items: center;
	}
	.card-root :global(.ra-card) {
		width: 100%;
		max-width: 12rem;
		height: 100%;
	}
</style>
