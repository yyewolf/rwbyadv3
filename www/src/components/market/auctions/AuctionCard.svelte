<script lang="ts">
	import { createEventDispatcher, onMount, onDestroy } from 'svelte';
	import {
		GameCard,
		Panel,
		Button,
		LienAmount,
		RarityBadge,
		Skeleton,
		palette,
		alpha
	} from '@rwby/design-core';
	import { gsap } from 'gsap';
	import type { Auction, AuctionBid } from '#lib/types.js';
	import {
		type TimeRemaining,
		getCurrentPrice,
		isAuctionEndingSoon,
		calculateTimeRemaining
	} from '#lib/auctions.js';
	import { subscribeToAuctionBids, marketSSE } from '#lib/market.js';
	import { formatIv, getCardIconUri } from '#lib/card.js';

	export let auction: Auction | null = null;

	const dispatch = createEventDispatcher<{
		bid: { auctionId: string };
	}>();

	// Format the end date
	function formatEndDate(dateString: string): string {
		const date = new Date(dateString);
		return new Intl.DateTimeFormat('en-US', {
			month: 'short',
			day: 'numeric',
			hour: '2-digit',
			minute: '2-digit',
			second: '2-digit'
		}).format(date);
	}

	// Timer state
	let timeRemaining = auction ? calculateTimeRemaining(auction.ends_at, true) : null;
	let timerElement: HTMLElement;
	let countdownTimer: ReturnType<typeof setInterval>;
	let cardElement: HTMLElement;

	// Bid update subscription
	let bidSubscription: { unsubscribe: () => void } | null = null;

	// Removal state
	let isRemoved = '';
	let removalSubscription: { unsubscribe: () => void } | null = null;

	// Update the timer
	function updateTimer() {
		if (!auction) return;

		const prevTimeRemaining = timeRemaining;
		timeRemaining = calculateTimeRemaining(auction.ends_at, true);

		// Animate timer if it's ending soon
		if (timerElement && timeRemaining && isAuctionEndingSoon(timeRemaining, 5)) {
			// For auctions ending soon, highlight the timer
			if (!prevTimeRemaining || prevTimeRemaining.minutes !== timeRemaining.minutes) {
				gsap.to(timerElement, {
					backgroundColor: alpha(palette.torch, 0.9),
					scale: 1.05,
					duration: 0.3,
					yoyo: true,
					repeat: 1,
					ease: 'power1.inOut'
				});
			}
		}

		// If auction has ended, stop timer and change style
		if (timeRemaining?.hasEnded) {
			clearInterval(countdownTimer);
			if (timerElement) {
				gsap.to(timerElement, {
					backgroundColor: alpha(palette.danger, 0.8),
					color: 'white',
					duration: 0.5
				});
			}
		}
	}

	// Handler for auction bid updates
	function handleBidUpdate(bidData: AuctionBid) {
		if (!auction) return;

		// Update the auction with the new bid data
		auction = {
			...auction,
			edges: {
				...auction.edges,
				bids: [bidData, ...(auction.edges.bids || [])]
			}
		};

		// Animate the card to indicate new bid
		if (cardElement) {
			gsap.fromTo(
				cardElement,
				{
					boxShadow: '0 0 0 3px color-mix(in srgb, var(--ra-torch) 80%, transparent)',
					scale: 1.03
				},
				{
					boxShadow: '0 0 0 0px color-mix(in srgb, var(--ra-torch) 0%, transparent)',
					scale: 1,
					duration: 0.8,
					ease: 'elastic.out(1, 0.3)'
				}
			);
		}
	}

	// Handler for auction removal
	function handleAuctionRemoval(removalData: any) {
		if (!auction) return;

		isRemoved = removalData?.id ?? '';

		// Animate the card to indicate removal
		if (cardElement?.id === `auction-card-${auction.id}`) {
			gsap.to(cardElement, {
				filter: 'blur(3px) grayscale(80%)',
				opacity: 0.7,
				duration: 0.5,
				ease: 'power2.out'
			});
		}
	}

	onMount(() => {
		// Initialize timer
		updateTimer();

		// Update every 100ms for smooth countdown
		countdownTimer = setInterval(updateTimer, 100);

		// Subscribe to bid updates and removal events for this specific auction
		if (auction) {
			bidSubscription = subscribeToAuctionBids(auction.id, handleBidUpdate);

			// Subscribe to auction removal events
			removalSubscription = marketSSE.subscribe(
				`auction_${auction.id}_remove`,
				handleAuctionRemoval
			);
		}
	});

	onDestroy(() => {
		// Clean up timer
		clearInterval(countdownTimer);

		// Clean up subscriptions
		if (bidSubscription) {
			bidSubscription.unsubscribe();
		}

		if (removalSubscription) {
			removalSubscription.unsubscribe();
		}
	});

	function openBidModal() {
		const event = new CustomEvent('openModal', {
			detail: { auctionId: auction?.id }
		});
		document.dispatchEvent(event);

		dispatch('bid', { auctionId: auction?.id ?? '' });
	}

	$: bidCount = auction?.edges.bids?.length ?? 0;

	// Compact countdown for the card badge: seconds only under one hour.
	function compactTime(remaining: TimeRemaining | null): string {
		if (!remaining) return 'Loading...';
		if (remaining.hasEnded) return 'Ended';
		if (remaining.days > 0) return `${remaining.days}d ${remaining.hours}h`;
		if (remaining.hours > 0) return `${remaining.hours}h ${remaining.minutes}m`;
		return `${remaining.minutes}m ${remaining.seconds}s`;
	}
</script>

{#if !auction}
	<!-- Skeleton loader for auction card -->
	<Panel variant="stone">
		<Skeleton variant="card" />
	</Panel>
{:else}
	<!-- One card per auction: the game card is the whole surface. -->
	{@const a = auction}
	<div
		bind:this={cardElement}
		id="auction-card-{a.id}"
		class="card-root relative flex h-full flex-col transition-transform duration-300 hover:-translate-y-1"
	>
		<GameCard
			icon={getCardIconUri(a.edges.card.card_type)}
			cutout
			name={a.edges.card.edges.type.name}
			rarity={a.edges.card.rarity ?? 0}
			level={a.edges.card.level}
			iv={formatIv(a.edges.card.individual_value)}
			ev={a.edges.card.effort_value}
			size="sm"
		>
			{#snippet header()}
				<span class="whitespace-nowrap">
					<RarityBadge rarity={a.edges.card.rarity ?? 0} />
				</span>
				<!-- Time remaining badge -->
				<div
					bind:this={timerElement}
					class="text-ink-hi rounded-[var(--ra-radius-sm)] px-2 py-1 text-xs font-medium whitespace-nowrap"
					style={timeRemaining?.hasEnded
						? 'background-color: color-mix(in srgb, var(--ra-danger) 80%, transparent);'
						: 'background-color: var(--ra-canvas-3);'}
				>
					{compactTime(timeRemaining)}
				</div>
			{/snippet}
			{#snippet footer()}
				<div class="flex w-full flex-col gap-1">
					<div class="flex items-baseline justify-between gap-2 whitespace-nowrap">
						<LienAmount amount={getCurrentPrice(a)} size="sm" compact />
						<span class="text-ink text-xs font-semibold">
							{bidCount ? bidCount : 'No'} bid{bidCount !== 1 ? 's' : ''}
						</span>
					</div>
					{#if a.edges.owned_by?.username}
						<span
							class="text-ink-faint min-w-0 truncate text-xs"
							title={`Sold by ${a.edges.owned_by.username}`}
						>
							by {a.edges.owned_by.username}
						</span>
					{/if}
					<span class="text-ink-faint min-w-0 truncate text-xs">
						Ends {formatEndDate(a.ends_at)}
					</span>
					{#if !isRemoved}
						<Button size="sm" onclick={openBidModal}>Place Bid</Button>
					{:else}
						<Button size="sm" variant="ghost" disabled>No longer available</Button>
					{/if}
				</div>
			{/snippet}
		</GameCard>

		{#if isRemoved == a.id}
			<!-- Overlay with "Auction Removed" message -->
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
					<p class="font-display text-ink-hi text-lg font-bold">Auction Removed</p>
					<p class="text-ink mt-1 text-sm">This auction is no longer available</p>
				</div>
			</div>
		{/if}
	</div>
{/if}

<style>
	/* One card per auction: the game card fills the cell, capped so wide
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
