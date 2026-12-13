<script lang="ts">
	import { getCardIconUri } from '#lib/card.js';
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
	<!-- Render the card -->
	<div
		id="card-{card.id}"
		class="w-full max-w-[180px] transition-transform duration-300 hover:-translate-y-0.5"
	>
		<Panel variant="stone" rarity={card.rarity ?? 0}>
			<div class="flex flex-col">
				<div class="flex justify-center">
					<GameCard
						icon={getCardIconUri(card.card_type)}
						name={card.edges.type.name}
						rarity={card.rarity ?? 0}
						level={card.level}
						iv={card.individual_value}
						size="sm"
					/>
				</div>
				<div class="mt-3 flex flex-col">
					<Button size="sm" variant="ghost" onclick={() => select(card.id)}>Select</Button>
				</div>
			</div>
		</Panel>
	</div>
{/if}
