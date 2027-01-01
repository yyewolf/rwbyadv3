<script lang="ts">
	import { LienAmount } from '@rwby/design-core';
	import type { Listing } from '#lib/types.js';
	import { live } from './live.svelte.js';
	import SaleCard from './SaleCard.svelte';

	let { listing, onselect }: { listing: Listing; onselect: (listing: Listing) => void } = $props();

	const seller = $derived(listing.edges.owned_by?.username);
</script>

<SaleCard
	card={listing.edges.card}
	noun="Listing"
	removed={live.removed.has(listing.id)}
	action="Purchase"
	onaction={() => onselect(listing)}
>
	{#snippet details()}
		<div class="flex items-baseline justify-between gap-2 whitespace-nowrap">
			<LienAmount amount={listing.price} size="sm" compact />
			{#if seller}
				<span class="text-ink-faint min-w-0 truncate text-xs" title="Sold by {seller}">
					by {seller}
				</span>
			{/if}
		</div>
	{/snippet}
</SaleCard>
