<script lang="ts">
	import { LienAmount } from '@rwby/design-core';
	import type { Auction } from '#lib/types.js';
	import { compactTimeLeft, currentPrice, mergeBids, timeLeft } from './auctions.js';
	import { clock } from './clock.svelte.js';
	import { live } from './live.svelte.js';
	import SaleCard from './SaleCard.svelte';

	let { auction, onselect }: { auction: Auction; onselect: (auction: Auction) => void } = $props();

	const endDate = new Intl.DateTimeFormat('en-US', {
		month: 'short',
		day: 'numeric',
		hour: '2-digit',
		minute: '2-digit'
	});

	const seller = $derived(auction.edges.owned_by?.username);
	const liveBids = $derived(live.bids.get(auction.id));
	const bids = $derived(mergeBids(auction.edges.bids, liveBids));
	const left = $derived(timeLeft(auction.ends_at, clock.now));
</script>

<div class="relative h-full">
	<SaleCard
		card={auction.edges.card}
		noun="Auction"
		removed={live.removed.has(auction.id)}
		action="Place Bid"
		onaction={() => onselect(auction)}
	>
		{#snippet badge()}
			<div
				class={[
					'countdown text-ink-hi rounded-[var(--ra-radius-sm)] px-2 py-1 text-xs font-medium whitespace-nowrap',
					left.ended && 'ended',
					left.endingSoon && 'ending-soon'
				]}
			>
				{compactTimeLeft(left)}
			</div>
		{/snippet}
		{#snippet details()}
			<div class="flex items-baseline justify-between gap-2 whitespace-nowrap">
				<LienAmount amount={currentPrice(bids)} size="sm" compact />
				<span class="text-ink text-xs font-semibold">
					{bids.length || 'No'} bid{bids.length === 1 ? '' : 's'}
				</span>
			</div>
			{#if seller}
				<span class="text-ink-faint min-w-0 truncate text-xs" title="Sold by {seller}">
					by {seller}
				</span>
			{/if}
			<span class="text-ink-faint min-w-0 truncate text-xs">
				Ends {endDate.format(new Date(auction.ends_at))}
			</span>
		{/snippet}
	</SaleCard>

	<!-- A ring fades out around the card at each new bid. -->
	{#key liveBids}
		{#if liveBids}
			<span class="bid-ring" aria-hidden="true"></span>
		{/if}
	{/key}
</div>

<style>
	.countdown {
		background-color: var(--ra-canvas-3);
	}

	.countdown.ended {
		background-color: color-mix(in srgb, var(--ra-danger) 80%, transparent);
	}

	.countdown.ending-soon {
		background-color: color-mix(in srgb, var(--ra-torch) 45%, var(--ra-canvas-3));
	}

	.bid-ring {
		position: absolute;
		inset: 0;
		border-radius: var(--ra-radius-lg);
		pointer-events: none;
		opacity: 0;
	}

	@media (prefers-reduced-motion: no-preference) {
		.countdown.ending-soon {
			animation: pulse 2s var(--ra-ease-out) infinite;
		}

		.bid-ring {
			box-shadow: 0 0 0 3px var(--ra-torch);
			animation: ring 800ms var(--ra-ease-out);
		}
	}

	@keyframes pulse {
		50% {
			transform: scale(1.05);
		}
	}

	@keyframes ring {
		from {
			opacity: 0.8;
		}
		to {
			opacity: 0;
		}
	}
</style>
