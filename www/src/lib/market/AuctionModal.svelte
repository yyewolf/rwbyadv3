<script lang="ts">
	import { Button, Input, LienAmount } from '@rwby/design-core';
	import { notifySuccess } from '#lib/stores/notificationStore.js';
	import type { Auction } from '#lib/types.js';
	import { bidOnAuction } from './api.js';
	import { currentPrice, formatTimeLeft, mergeBids, minimumBid, timeLeft } from './auctions.js';
	import { clock } from './clock.svelte.js';
	import { live } from './live.svelte.js';
	import SaleModal from './SaleModal.svelte';

	let { auction, onclose }: { auction: Auction; onclose: () => void } = $props();

	const card = $derived(auction.edges.card);
	const removed = $derived(live.removed.has(auction.id));
	const bids = $derived(mergeBids(auction.edges.bids, live.bids.get(auction.id)));
	const minimum = $derived(minimumBid(bids));
	const left = $derived(timeLeft(auction.ends_at, clock.now));

	// The field starts at the minimum, and follows it when someone else bids.
	let amount = $derived(String(minimum));
	let error = $state<string | undefined>();
	let busy = $state(false);

	async function placeBid(event: SubmitEvent) {
		event.preventDefault();
		const liens = Number(amount);
		if (!Number.isInteger(liens) || liens < minimum) {
			error = `Bid at least ${minimum} Liens, in whole Liens.`;
			return;
		}

		error = undefined;
		busy = true;
		const res = await bidOnAuction(auction.id, liens);
		busy = false;
		// The request helper already told why it failed.
		if (!res.meta.success) return;

		notifySuccess(`You bid ${liens} Liens on ${card.edges.type.name}.`);
		onclose();
	}
</script>

<SaleModal {card} noun="Auction" {removed} {onclose}>
	{#snippet details()}
		<div
			class="text-ink-hi bg-canvas-3 mt-3 w-fit rounded-[var(--ra-radius-sm)] px-2 py-1 text-xs font-medium"
		>
			{formatTimeLeft(left)}
		</div>
		<dl class="text-ink mt-3 grid grid-cols-2 gap-x-2 gap-y-1 text-sm">
			<dt class="text-ink-faint">Current price:</dt>
			<dd><LienAmount amount={currentPrice(bids)} /></dd>
			<dt class="text-ink-faint">Total bids:</dt>
			<dd class="font-medium">{bids.length}</dd>
		</dl>
	{/snippet}

	<form onsubmit={placeBid} novalidate>
		<div class="border-line mt-4 border-t pt-4">
			<Input
				label="Your bid (minimum {minimum} Ⱡ)"
				type="number"
				inputmode="numeric"
				{error}
				bind:value={amount}
			/>
		</div>
		<div class="mt-4 flex justify-end gap-3">
			<Button variant="ghost" size="sm" onclick={onclose}>Cancel</Button>
			<Button size="sm" type="submit" disabled={busy || removed || left.ended}>Place Bid</Button>
		</div>
	</form>
</SaleModal>
