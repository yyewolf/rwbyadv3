<script lang="ts">
	import { getCardIconUri, formatIv } from '#lib/card.js';
	import { GameCard, Panel, Button, Skeleton } from '@rwby/design-core';
	import type { Card } from '#lib/card.js';

	export let card: Card | null = null;
	export let select: (cardId: string) => void = () => {};
</script>

{#if !card}
	<Panel variant="stone">
		<Skeleton variant="card" />
	</Panel>
{:else}
	<!-- One card: the game card is the whole surface. -->
	<div
		id="card-{card.id}"
		class="w-full max-w-[180px] transition-transform duration-300 hover:-translate-y-0.5"
	>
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
			{#snippet footer()}
				<Button size="sm" variant="ghost" onclick={() => select(card.id)}>Select</Button>
			{/snippet}
		</GameCard>
	</div>
{/if}
