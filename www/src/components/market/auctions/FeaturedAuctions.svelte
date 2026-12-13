<script lang="ts">
	import { createEventDispatcher } from 'svelte';
	import { Skeleton } from '@rwby/design-core';
	import type { Auction } from '#lib/types.js';
	import AuctionCard from './AuctionCard.svelte';

	export let auctions: Auction[] = [];
	export let isLoading = false;
	export let error: string | null = null;
	export let featuredCards: HTMLElement | undefined = undefined;

	const dispatch = createEventDispatcher<{
		select: { auctionId: string };
	}>();

	function handleBid(event: CustomEvent) {
		dispatch('select', { auctionId: event.detail.auctionId });
	}
</script>

{#if isLoading}
	<div class="flex justify-center py-12">
		<div
			class="border-torch inline-block h-12 w-12 animate-spin rounded-full border-4 border-r-transparent"
		></div>
	</div>
{:else if error}
	<div
		class="border-danger/40 text-ink rounded-[var(--ra-radius-md)] border bg-[color-mix(in_oklab,var(--ra-danger)_12%,transparent)] p-4"
	>
		<div class="flex items-center gap-3">
			<svg class="text-danger h-5 w-5" viewBox="0 0 20 20" fill="currentColor">
				<path
					fill-rule="evenodd"
					d="M10 18a8 8 0 100-16 8 8 0 000 16zM8.707 7.293a1 1 0 00-1.414 1.414L8.586 10l-1.293 1.293a1 1 0 101.414 1.414L10 11.414l1.293 1.293a1 1 0 001.414-1.414L11.414 10l1.293-1.293a1 1 0 00-1.414-1.414L10 8.586 8.707 7.293z"
					clip-rule="evenodd"
				/>
			</svg>
			<p class="text-sm">{error}</p>
		</div>
	</div>
{:else}
	<div class="overflow-x-auto pb-4">
		<div
			bind:this={featuredCards}
			class="flex gap-6 md:grid md:grid-cols-3 lg:grid-cols-5"
			style="min-width: min-content;"
		>
			{#each auctions as auction (auction.id)}
				<div class="featured-card h-full w-56 flex-shrink-0 md:w-auto">
					<AuctionCard {auction} on:bid={handleBid} />
				</div>
			{/each}

			{#if auctions.length < 5}
				{@const placeholders = Array(5 - auctions.length).fill(0)}
				{#each placeholders as _, i (i)}
					<div class="w-56 flex-shrink-0 md:w-auto">
						<AuctionCard />
					</div>
				{/each}
			{/if}
		</div>

		<!-- Scroll indicator for mobile -->
		<div class="mt-4 flex justify-center md:hidden">
			<div class="flex gap-2">
				<div class="bg-canvas-3 h-2 w-2 rounded-full"></div>
				<div class="bg-torch h-2 w-6 rounded-full"></div>
				<div class="bg-canvas-3 h-2 w-2 rounded-full"></div>
			</div>
		</div>
	</div>
{/if}
