<script lang="ts">
	import type { Snippet } from 'svelte';
	import { GameCard, Modal, RarityBadge } from '@rwby/design-core';
	import { formatIv, getCardIconUri, type Card } from '#lib/card.js';
	import RemovedNotice from './RemovedNotice.svelte';

	// The dialog of one sale: its card beside the price, then the form to take
	// it. It closes by itself when the sale ends.

	let {
		card,
		noun,
		removed,
		onclose,
		details,
		children
	}: {
		card: Card;
		noun: 'Listing' | 'Auction';
		removed: boolean;
		onclose: () => void;
		details: Snippet;
		children: Snippet;
	} = $props();

	// How long the notice stays before the dialog closes.
	const NOTICE_MS = 2500;

	$effect(() => {
		if (!removed) return;
		const timer = setTimeout(() => onclose(), NOTICE_MS);
		return () => clearTimeout(timer);
	});

	// The page behind does not scroll.
	$effect(() => {
		document.body.style.overflow = 'hidden';
		return () => {
			document.body.style.overflow = '';
		};
	});
</script>

<Modal open title={card.edges.type.name} rarity={card.rarity ?? 0} {onclose}>
	<div class="relative">
		<div class="flex items-start gap-4">
			<GameCard
				icon={getCardIconUri(card.card_type)}
				cutout
				name={card.edges.type.name}
				rarity={card.rarity ?? 0}
				level={card.level}
				iv={formatIv(card.individual_value)}
				ev={card.effort_value}
				size="sm"
			/>
			<div class="flex-1">
				<RarityBadge rarity={card.rarity ?? 0} />
				{@render details()}
			</div>
		</div>
		{@render children()}

		{#if removed}
			<RemovedNotice {noun} />
		{/if}
	</div>
</Modal>
