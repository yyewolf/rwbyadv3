<script lang="ts">
	import { Button, LienAmount } from '@rwby/design-core';
	import { formatIv } from '#lib/card.js';
	import { notifySuccess } from '#lib/stores/notificationStore.js';
	import type { Listing } from '#lib/types.js';
	import { purchaseListing } from './api.js';
	import { live } from './live.svelte.js';
	import SaleModal from './SaleModal.svelte';

	let { listing, onclose }: { listing: Listing; onclose: () => void } = $props();

	const card = $derived(listing.edges.card);
	const removed = $derived(live.removed.has(listing.id));
	let busy = $state(false);

	async function purchase(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		const res = await purchaseListing(listing.id);
		busy = false;
		// The request helper already told why it failed.
		if (!res.meta.success) return;

		notifySuccess(`Successfully purchased ${card.edges.type.name}!`);
		onclose();
	}
</script>

<SaleModal {card} noun="Listing" {removed} {onclose}>
	{#snippet details()}
		<p
			class="font-display text-ink-lo mt-3 mb-1 text-[10px] font-semibold tracking-wider uppercase"
		>
			Asking price
		</p>
		<LienAmount amount={listing.price} size="lg" />
	{/snippet}

	<form onsubmit={purchase}>
		<p class="text-ink mt-4 text-sm leading-relaxed">
			Are you sure you want to purchase this card ({formatIv(card.individual_value)}%)? This action
			cannot be undone.
		</p>
		<div class="border-line mt-4 flex justify-end gap-3 border-t pt-4">
			<Button variant="ghost" size="sm" onclick={onclose}>Cancel</Button>
			<Button size="sm" type="submit" disabled={busy || removed}>Purchase</Button>
		</div>
	</form>
</SaleModal>
