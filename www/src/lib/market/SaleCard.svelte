<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Button, GameCard, RarityBadge } from '@rwby/design-core';
	import { formatIv, getCardIconUri, type Card } from '#lib/card.js';
	import RemovedNotice from './RemovedNotice.svelte';

	// A card for sale: the game card is the whole surface, with the price and
	// the action in its footer.

	let {
		card,
		noun,
		removed,
		action,
		onaction,
		badge,
		details
	}: {
		card: Card;
		noun: 'Listing' | 'Auction';
		/** The sale ended while the page was open. */
		removed: boolean;
		action: string;
		onaction: () => void;
		badge?: Snippet;
		details: Snippet;
	} = $props();
</script>

<div
	class="sale-card relative flex h-full flex-col items-center transition-transform duration-300 hover:-translate-y-1 motion-reduce:transition-none"
>
	<div class={['flex h-full w-full flex-col items-center', removed && 'opacity-70 grayscale']}>
		<GameCard
			icon={getCardIconUri(card.card_type)}
			cutout
			name={card.edges.type.name}
			rarity={card.rarity ?? 0}
			level={card.level}
			iv={formatIv(card.individual_value)}
			ev={card.effort_value}
			size="sm"
		>
			{#snippet header()}
				<span class="whitespace-nowrap"><RarityBadge rarity={card.rarity ?? 0} /></span>
				{@render badge?.()}
			{/snippet}
			{#snippet footer()}
				<div class="flex w-full flex-col gap-1">
					{@render details()}
					{#if removed}
						<Button size="sm" variant="ghost" disabled>No longer available</Button>
					{:else}
						<Button size="sm" onclick={onaction}>{action}</Button>
					{/if}
				</div>
			{/snippet}
		</GameCard>
	</div>

	{#if removed}
		<!-- As wide as the card, not its cell. -->
		<div class="absolute inset-y-0 w-full max-w-48">
			<RemovedNotice {noun} />
		</div>
	{/if}
</div>

<style>
	/* The game card fills the cell, capped so wide columns keep a card-shaped
	   surface. */
	.sale-card :global(.ra-card) {
		width: 100%;
		max-width: 12rem;
		height: 100%;
	}
</style>
