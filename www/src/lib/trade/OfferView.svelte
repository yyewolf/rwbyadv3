<script lang="ts">
	import { Button, GameCard, LienAmount, Panel } from '@rwby/design-core';
	import { getCardIconUri, formatIv } from '../card';
	import { answerOffer, getOffer } from './api';
	import { cardName, expiresIn, offerActions } from './offer';
	import type { OfferView, TradeCard } from './types';

	type Props = {
		offer: OfferView;
		onChange: (o: OfferView) => void;
		onCounter: () => void;
		onBack: () => void;
	};
	let { offer, onChange, onCounter, onBack }: Props = $props();

	let busy = $state(false);
	let error = $state('');

	let actions = $derived(offerActions(offer));
	let closed = $derived(offer.status !== 'pending');
	let title = $derived(
		offer.you === 'sender' ? `Your offer to ${offer.other.name}` : `Offer from ${offer.other.name}`
	);

	const STATUS: Record<string, string> = {
		pending: 'Open',
		accepted: 'Accepted',
		declined: 'Declined',
		cancelled: 'Cancelled',
		expired: 'Expired',
		countered: 'Countered',
		failed: 'Failed'
	};

	async function act(a: 'accept' | 'decline' | 'cancel') {
		if (busy) return;
		busy = true;
		error = '';
		const res = await answerOffer(offer.id, a);
		if (res.ok) {
			busy = false;
			onChange(res.data);
			return;
		}
		// The offer may have moved on (lost a race, or failed on the other side):
		// show the real state with the message kept.
		error = res.error;
		const fresh = await getOffer(offer.id);
		if (fresh.ok) onChange(fresh.data);
		busy = false;
	}
</script>

<div class="view">
	<div class="body">
		<header>
			<h2>{title}</h2>
			<span class="chip {offer.status}">{STATUS[offer.status] ?? offer.status}</span>
			{#if !closed}<span class="exp">expires in {expiresIn(offer.expiresAt)}</span>{/if}
		</header>
		{#if offer.failReason}
			<p class="fail" role="status">{offer.failReason}</p>
		{/if}

		<div class="sides">
			{#each [['You give', offer.give, offer.giveLiens], ['You get', offer.get, offer.getLiens]] as const as [label, cards, liens] (label)}
				<Panel variant="void" class="oside" aria-label={label}>
					<h3>{label}</h3>
					{@render hand(cards as TradeCard[])}
					{#if liens > 0}
						<p class="liens">Liens <LienAmount amount={liens} /></p>
					{/if}
					{#if cards.length === 0 && liens === 0}<p class="none">Nothing</p>{/if}
				</Panel>
			{/each}
		</div>
	</div>

	<footer class="bar">
		{#if error}<p class="msg err" role="alert">{error}</p>{/if}
		<div class="actions">
			<Button variant="ghost" size="sm" onclick={onBack}>{closed ? 'Back' : 'Close'}</Button>
			{#if actions.includes('cancel')}
				<Button variant="danger" size="sm" disabled={busy} onclick={() => act('cancel')}>
					Cancel offer
				</Button>
			{/if}
			{#if actions.includes('decline')}
				<Button variant="danger" size="sm" disabled={busy} onclick={() => act('decline')}>
					Decline
				</Button>
			{/if}
			{#if actions.includes('counter')}
				<Button variant="ghost" size="sm" disabled={busy} onclick={onCounter}>Counter</Button>
			{/if}
			{#if actions.includes('accept')}
				<Button size="sm" disabled={busy} onclick={() => act('accept')}>Accept</Button>
			{/if}
		</div>
	</footer>
</div>

{#snippet hand(cards: TradeCard[])}
	<ul class="hand">
		{#each cards as c (c.id)}
			<li>
				<GameCard
					size="sm"
					icon={getCardIconUri(c.card_type)}
					cutout
					name={cardName(c)}
					rarity={c.rarity ?? 0}
					level={c.level ?? 0}
					iv={formatIv(c.individual_value ?? 0)}
					ev={c.effort_value ?? 0}
				/>
			</li>
		{/each}
	</ul>
{/snippet}

<style>
	.view {
		display: flex;
		flex-direction: column;
		height: 100%;
		min-height: 0;
	}
	.body {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		display: flex;
		flex-direction: column;
		gap: 14px;
		padding: 2px 2px 12px;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 10px;
	}
	h2 {
		margin: 0;
		font-size: 20px;
		color: var(--ra-ink-hi);
	}
	.exp {
		margin-left: auto;
		font-size: 13px;
		color: var(--ra-ink-lo);
	}
	.chip {
		padding: 1px 10px;
		font-size: 12px;
		border-radius: 999px;
		color: var(--ra-canvas-0);
		background: var(--ra-ink-lo);
	}
	.chip.pending {
		background: var(--ra-torch);
	}
	.chip.accepted {
		background: var(--ra-success);
	}
	.chip.failed,
	.chip.declined {
		background: var(--ra-danger-bright);
	}
	.fail {
		margin: 0;
		padding: 8px 12px;
		font-size: 14px;
		color: var(--ra-danger-bright);
		background: color-mix(in oklab, var(--ra-danger-bright) 12%, transparent);
		border-radius: var(--ra-radius-md);
	}
	.sides {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 12px;
	}
	:global(.ra-panel.oside) {
		display: flex;
		flex-direction: column;
		gap: 10px;
		padding: 12px;
	}
	h3 {
		margin: 0;
		font-size: 15px;
		color: var(--ra-ink-hi);
	}
	.hand {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(144px, 1fr));
		gap: 10px;
		justify-items: center;
	}
	/* A card with EV is a line taller: the row's other cards match it. */
	.hand li {
		display: flex;
	}
	.liens,
	.none {
		margin: 0;
		font-size: 14px;
		color: var(--ra-ink-lo);
	}
	.bar {
		display: flex;
		flex-direction: column;
		gap: 8px;
		padding: 10px 2px 0;
		border-top: 1px solid var(--ra-line);
		background: var(--ra-canvas-1);
	}
	.msg {
		margin: 0;
		font-size: 13px;
	}
	.err {
		color: var(--ra-danger-bright);
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: flex-end;
		gap: 10px;
	}
	/* Every action shares one row height and baseline. */
	.actions :global(.ra-btn) {
		min-height: 34px;
	}
	@media (max-width: 640px) {
		.sides {
			grid-template-columns: 1fr;
		}
		.actions {
			width: 100%;
		}
		.actions :global(.ra-btn) {
			flex: 1 1 40%;
		}
	}
</style>
