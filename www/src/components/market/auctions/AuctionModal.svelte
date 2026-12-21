<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { gsap } from 'gsap';
	import {
		Modal,
		Button,
		Input,
		LienAmount,
		GameCard,
		RarityBadge,
		palette,
		alpha
	} from '@rwby/design-core';
	import type { Auction, AuctionBid } from '#lib/types.js';
	import {
		type TimeRemaining,
		calculateMinimumBid,
		calculateTimeRemaining,
		getCurrentPrice
	} from '#lib/auctions.js';
	import { bidOnAuction, subscribeToAuctionBids, marketSSE } from '#lib/market.js';
	import { formatIv, getCardIconUri } from '#lib/card.js';

	let {
		auction,
		show,
		onclose,
		onbid
	}: {
		auction: Auction;
		show: boolean;
		onclose?: () => void;
		onbid?: (bid: { auctionId: string; bidAmount: number }) => void;
	} = $props();

	// User's bid amount
	let bidAmount = $state<string>('');
	let minimumBid = $state<number>(0);
	let bidError = $state<string | null>(null);

	// GSAP animation references
	let modalContainer: HTMLElement | null = $state<HTMLElement | null>(null);
	let biddingForm: HTMLElement | null = $state<HTMLElement | null>(null);

	// Countdown timer
	let timeRemaining: TimeRemaining | null = $state<TimeRemaining | null>(null);
	let countdownTimer: ReturnType<typeof setInterval> | null = $state<ReturnType<
		typeof setInterval
	> | null>(null);
	let timerElement: HTMLElement | null = $state<HTMLElement | null>(null);

	// Subscription for real-time bid updates
	let bidSubscription: { unsubscribe: () => void } | null = null;

	// Subscription for auction removal events
	let removalSubscription: { unsubscribe: () => void } | null = null;

	// Close modal function
	function closeModal() {
		onclose?.();
	}

	// Format timeRemaining
	function updateTimeRemaining() {
		if (!auction) return;

		// Get the previous state to check for changes
		const prevTimeRemaining = timeRemaining;

		// Use the utility function to calculate time remaining
		timeRemaining = calculateTimeRemaining(auction.ends_at, true);

		if (timeRemaining.hasEnded) {
			if (countdownTimer) {
				clearInterval(countdownTimer);
				countdownTimer = null; // Clear the timer reference
			}

			// Animation for ended auction
			if (timerElement) {
				gsap.to(timerElement, {
					backgroundColor: alpha(palette.danger, 0.8),
					color: 'white',
					duration: 1,
					ease: 'power2.inOut'
				});
			}
			return;
		}

		// Animate the timer when seconds change or when it's the first update
		if (
			timerElement &&
			(!prevTimeRemaining || prevTimeRemaining.formatted !== timeRemaining.formatted)
		) {
			// For the last minute, make the timer more noticeable
			if (timeRemaining.minutes === 0 && timeRemaining.seconds <= 60) {
				gsap.to(timerElement, {
					backgroundColor:
						timeRemaining.seconds % 2 === 0 ? alpha(palette.torch, 0.9) : alpha(palette.torch, 0.6),
					scale: 1.03,
					duration: 0.3,
					yoyo: true,
					repeat: 1,
					ease: 'power1.inOut'
				});
			} else {
				gsap.to(timerElement, {
					scale: 1.03,
					duration: 0.2,
					yoyo: true,
					repeat: 1,
					ease: 'power1.inOut'
				});
			}
		}
	}

	// Place bid
	function placeBid() {
		const numericBid = Number(bidAmount);
		const bidInput = modalContainer?.querySelector('input[type="number"]');

		if (!bidAmount || isNaN(numericBid)) {
			bidError = 'Please enter a valid bid amount';
			// Shake animation for invalid input
			if (bidInput) {
				gsap.to(bidInput, {
					x: -5,
					duration: 0.4,
					ease: 'power2.inOut'
				});
			}
			return;
		}

		if (numericBid < minimumBid) {
			bidError = `Bid must be at least ${minimumBid} Liens`;
			// Shake animation for invalid input
			if (bidInput) {
				gsap.to(bidInput, {
					x: -5,
					duration: 0.4,
					ease: 'power2.inOut'
				});
			}
			return;
		}

		// Success animation before closing
		gsap.to(biddingForm, {
			scale: 1.03,
			duration: 0.2,
			ease: 'back.out(1.5)',
			onComplete: () => {
				// Clear error and dispatch bid event
				bidError = '';
				onbid?.({
					auctionId: auction.id,
					bidAmount: numericBid
				});

				// Close modal after bid
				closeModal();
			}
		});
	}

	// Handle auction bid updates from SSE
	function handleBidUpdate(bidData: AuctionBid) {
		// Update the auction with new bid data
		auction = {
			...auction,
			edges: {
				...auction.edges,
				bids: [bidData, ...(auction.edges.bids || [])]
			}
		};

		// Recalculate minimum bid based on new data
		minimumBid = calculateMinimumBid(auction);
		bidAmount = minimumBid.toString();
	}

	// Handle auction removal events
	function handleAuctionRemoval(removalData: any) {
		// Show a brief notification to the user before closing
		const notificationTl = gsap.timeline({
			onComplete: () => {
				// Close the modal after showing notification
				closeModal();
			}
		});

		// Create a notification element
		const notification = document.createElement('div');
		notification.className =
			'absolute inset-0 flex items-center justify-center bg-canvas-0/80 z-50';
		notification.innerHTML = `
			<div class="border-line bg-canvas-0 rounded-[var(--ra-radius-lg)] border p-4 text-center">
				<svg class="text-danger mx-auto mb-2 h-12 w-12" fill="currentColor" viewBox="0 0 20 20" xmlns="http://www.w3.org/2000/svg">
					<path fill-rule="evenodd" d="M10 18a8 8 0 100-16 8 8 0 000 16zM8.707 7.293a1 1 0 00-1.414 1.414L8.586 10l-1.293 1.293a1 1 0 101.414 1.414L10 11.414l1.293 1.293a1 1 0 001.414-1.414L11.414 10l1.293-1.293a1 1 0 00-1.414-1.414L10 8.586 8.707 7.293z" clip-rule="evenodd"></path>
				</svg>
				<p class="font-display text-ink-hi text-lg font-bold">Auction Removed</p>
				<p class="text-ink mt-1">This auction is no longer available</p>
			</div>
		`;

		// Add notification to modal content
		const modalContent = modalContainer?.querySelector('.ra-modal');
		if (modalContent) {
			modalContent.appendChild(notification);

			// Apply animations
			notificationTl
				.from(notification, {
					opacity: 0,
					scale: 0.8,
					duration: 0.3,
					ease: 'back.out(1.7)'
				})
				.to(
					modalContent,
					{
						filter: 'grayscale(80%)',
						duration: 0.5,
						ease: 'power2.out'
					},
					'-=0.1'
				)
				.to(notification, {
					opacity: 0,
					duration: 1,
					delay: 1.5
				});
		} else {
			// If no modal content reference, just close immediately
			closeModal();
		}
	}

	// Set up the component when it mounts
	onMount(() => {
		// Set the suggested bid amount
		minimumBid = calculateMinimumBid(auction);
		bidAmount = minimumBid.toString();

		// Initialize with fresh timer data
		timeRemaining = calculateTimeRemaining(auction.ends_at, true);

		// Start countdown timer (updates every second for smoother experience)
		countdownTimer = setInterval(updateTimeRemaining, 1000);

		// Subscribe to real-time bid updates and removal events
		bidSubscription = subscribeToAuctionBids(auction.id, handleBidUpdate);
		removalSubscription = marketSSE.subscribe(`auction_${auction.id}_remove`, handleAuctionRemoval);
	});

	// Clean up when component is destroyed
	onDestroy(() => {
		if (countdownTimer) {
			clearInterval(countdownTimer);
		}
		document.body.style.overflow = ''; // Ensure body scroll is restored

		// Clean up subscriptions
		if (bidSubscription) {
			bidSubscription.unsubscribe();
		}

		if (removalSubscription) {
			removalSubscription.unsubscribe();
		}
	});

	$effect(() => {
		if (show) {
			document.body.style.overflow = 'hidden'; // Prevent body scroll
		} else {
			document.body.style.overflow = ''; // Restore body scroll
		}
	});
</script>

{#if show}
	<!-- Kit modal: backdrop, Escape and focus hand-off come from design-core -->
	<div bind:this={modalContainer}>
		<Modal
			open={show}
			title={auction.edges.card.edges.type.name}
			rarity={auction.edges.card.rarity ?? 0}
			onclose={closeModal}
		>
			<div
				class="relative"
				role="dialog"
				tabindex="0"
				onkeydown={(e) => {
					if (e.key === 'Enter') {
						placeBid();
					}
				}}
			>
				<div class="flex items-start gap-4">
					<GameCard
						icon={getCardIconUri(auction.edges.card.card_type)}
						cutout
						name={auction.edges.card.edges.type.name}
						rarity={auction.edges.card.rarity ?? 0}
						level={auction.edges.card.level}
						iv={formatIv(auction.edges.card.individual_value)}
						ev={auction.edges.card.effort_value}
						size="sm"
					/>
					<div class="flex-1">
						<RarityBadge rarity={auction.edges.card.rarity ?? 0} />
						<div
							bind:this={timerElement}
							class="text-ink-hi mt-3 inline-block rounded-[var(--ra-radius-sm)] px-2 py-1 text-xs font-medium"
							style="background-color: var(--ra-canvas-3);"
						>
							{timeRemaining?.formatted || 'Loading...'}
						</div>
						<!-- Card details -->
						<div class="text-ink mt-3 grid grid-cols-2 gap-x-2 gap-y-1 text-sm">
							<div class="text-ink-faint">Current price:</div>
							<div>
								<LienAmount amount={getCurrentPrice(auction)} />
							</div>
							<div class="text-ink-faint">Total bids:</div>
							<div class="font-medium">{auction.edges.bids?.length || 0}</div>
						</div>
					</div>
				</div>

				<!-- Bidding form -->
				<div bind:this={biddingForm} class="border-line mt-4 border-t pt-4">
					<Input
						label="Your bid (minimum {minimumBid} Ⱡ)"
						type="number"
						error={bidError ?? undefined}
						bind:value={bidAmount}
					/>
				</div>

				<!-- Action buttons -->
				<div class="mt-4 flex justify-end gap-3">
					<Button variant="ghost" size="sm" onclick={closeModal}>Cancel</Button>
					<Button size="sm" onclick={placeBid}>Place Bid</Button>
				</div>
			</div>
		</Modal>
	</div>
{/if}
