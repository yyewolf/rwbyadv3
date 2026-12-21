<script lang="ts">
	import { onMount, onDestroy, createEventDispatcher } from 'svelte';
	import { fly } from 'svelte/transition';
	import { gsap } from 'gsap';
	import { Modal, Button, LienAmount, GameCard, RarityBadge } from '@rwby/design-core';
	import type { Listing } from '#lib/types.js';
	import { notifySuccess } from '#lib/stores/notificationStore.js';
	import { purchaseListing } from '#lib/market.js';
	import { marketSSE } from '#lib/sseClient.js';
	import { formatIv, getCardIconUri } from '#lib/card.js';

	export let listing: Listing;

	export let show = false;

	const dispatch = createEventDispatcher();

	let modalContent: HTMLElement;

	// Format the individual value with one decimal at most
	$: formattedIV = formatIv(listing.edges.card.individual_value).toFixed(1);

	// Subscription for listing removal events
	let removalSubscription: { unsubscribe: () => void } | null = null;

	onMount(() => {
		// Subscribe to listing removal events
		removalSubscription = marketSSE.subscribe(`listing_${listing.id}_remove`, handleListingRemoval);

		return () => {
			document.body.style.overflow = ''; // Ensure body scroll is restored
		};
	});

	// Clean up subscriptions when component is destroyed
	onDestroy(() => {
		document.body.style.overflow = ''; // Ensure body scroll is restored

		// Clean up subscription
		if (removalSubscription) {
			removalSubscription.unsubscribe();
		}
	});

	// Handle listing removal events
	function handleListingRemoval(removalData: any) {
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
				<p class="font-display text-ink-hi text-lg font-bold">Listing Removed</p>
				<p class="text-ink mt-1">This listing is no longer available</p>
			</div>
		`;

		// Add notification to modal content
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

	// Watch for changes to the show prop
	$: if (show) {
		document.body.style.overflow = 'hidden'; // Prevent body scroll
	} else {
		document.body.style.overflow = ''; // Restore body scroll
	}

	function closeModal() {
		dispatch('close');
	}

	async function doPurchaseListing() {
		try {
			const resp = await purchaseListing(listing.id);
			if (!resp.meta.success) {
				console.error('Purchase failed:', resp.error);
				return;
			}

			notifySuccess(`Successfully purchased ${listing.edges.card.edges.type.name}!`);
			closeModal();
		} catch (error) {
			console.error('Purchase failed:', error);
		}
	}
</script>

{#if show}
	<Modal
		open={show}
		title={listing.edges.card.edges.type.name}
		rarity={listing.edges.card.rarity ?? 0}
		onclose={closeModal}
	>
		<div
			bind:this={modalContent}
			class="relative"
			role="dialog"
			tabindex="0"
			onkeydown={(e) => {
				if (e.key === 'Enter') {
					doPurchaseListing();
				}
			}}
			transition:fly={{ y: 20, duration: 250 }}
		>
			<div class="flex items-start gap-4">
				<GameCard
					icon={getCardIconUri(listing.edges.card.card_type)}
					cutout
					name={listing.edges.card.edges.type.name}
					rarity={listing.edges.card.rarity ?? 0}
					level={listing.edges.card.level}
					iv={formatIv(listing.edges.card.individual_value)}
					ev={listing.edges.card.effort_value}
					size="sm"
				/>
				<div class="flex-1">
					<RarityBadge rarity={listing.edges.card.rarity ?? 0} />
					<div class="mt-3">
						<p class="font-display text-ink-lo text-[10px] font-semibold tracking-wider uppercase">
							Asking price
						</p>
						<div class="mt-1">
							<LienAmount amount={listing.price} size="lg" />
						</div>
					</div>
				</div>
			</div>
			<div class="text-ink mt-4 text-sm leading-relaxed">
				<p>
					Are you sure you want to purchase this card ({formattedIV}%)? This action cannot be
					undone.
				</p>
			</div>
			<div class="border-line mt-4 flex flex-row-reverse gap-3 border-t pt-4">
				<Button variant="ghost" size="sm" onclick={closeModal}>Close</Button>
				<Button size="sm" onclick={doPurchaseListing}>Purchase</Button>
			</div>
		</div>
	</Modal>
{/if}
