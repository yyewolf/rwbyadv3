<script lang="ts">
	// The shop: the same items, prices and refusals as /shop, with the
	// player's wallet on top. A box purchase offers to open them right away.
	import { onMount } from 'svelte';
	import { Button, LienAmount } from '@rwby/design-core';
	import Screen from '../activity/Screen.svelte';
	import { buy, getShop, type Shop, type ShopItem } from '../activity/api';

	type Props = { onLeave: () => void; onOpenBoxes: () => void };
	let { onLeave, onOpenBoxes }: Props = $props();

	let shop = $state<Shop | null>(null);
	let error = $state<string | null>(null);
	// The last purchase's sentence, or why it was refused.
	let notice = $state<{ text: string; ok: boolean; boxes: boolean } | null>(null);
	let busy = $state<string | null>(null);
	let amounts = $state<Record<string, number>>({});
	let specialCard = $state('');

	onMount(async () => {
		const res = await getShop();
		if (res.ok) shop = res.data;
		else error = res.error;
	});

	// The backpack extension is bought one at a time; everything else by amount.
	const counted = (item: ShopItem) => item.id !== 'backpack';
	const boxItem = (id: string) =>
		['boxes', 'rare_boxes', 'special_box', 'box_exchange'].includes(id);

	function priceTag(item: ShopItem): string {
		const n = counted(item) ? (amounts[item.id] ?? 1) : 1;
		const total = item.price * n;
		switch (item.currency) {
			case 'goldStars':
				return `${total} gold star${total === 1 ? '' : 's'}`;
			default:
				return 'free';
		}
	}

	async function purchase(item: ShopItem): Promise<void> {
		busy = item.id;
		const amount = counted(item) ? (amounts[item.id] ?? 1) : 0;
		const res = await buy(item.id, amount, item.id === 'special_box' ? specialCard : '');
		busy = null;
		if (!res.ok) {
			notice = { text: res.error, ok: false, boxes: false };
			return;
		}
		shop = res.data.shop;
		notice = { text: res.data.message, ok: true, boxes: boxItem(item.id) };
	}

	function boostLabel(until: number): string {
		return new Date(until * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
	}
</script>

<Screen title="Shop" onBack={onLeave}>
	{#if error}
		<p class="act-empty">{error}</p>
	{:else if !shop}
		<p class="act-empty">Loading…</p>
	{:else}
		<dl class="wallet" aria-label="Your wallet">
			<div>
				<dt class="act-label">Liens</dt>
				<dd><LienAmount amount={shop.liens} /></dd>
			</div>
			<div>
				<dt class="act-label">Gold stars</dt>
				<dd>{shop.goldStars}</dd>
			</div>
			<div>
				<dt class="act-label">Boxes</dt>
				<dd>{shop.boxes} / {shop.boxSlots}</dd>
			</div>
			<div>
				<dt class="act-label">XP boost</dt>
				<dd>{shop.boostUntil ? `to ${boostLabel(shop.boostUntil)}` : 'Off'}</dd>
			</div>
		</dl>

		{#if notice}
			<p class="act-notice" class:bad={!notice.ok}>
				{notice.text}
				{#if notice.ok && notice.boxes}
					<button type="button" class="act-link" onclick={onOpenBoxes}>Open them</button>
				{/if}
			</p>
		{/if}

		<ul class="act-list">
			{#each shop.items as item (item.id)}
				<li class="act-row">
					<span class="act-text">
						<span class="act-title">{item.name}</span>
						<span class="act-sub act-gold">
							{#if item.currency === 'liens'}
								<LienAmount
									amount={item.price * (counted(item) ? (amounts[item.id] ?? 1) : 1)}
								/>
							{:else}
								{priceTag(item)}
							{/if}
						</span>
					</span>
					<span class="act-controls">
						{#if item.id === 'special_box'}
							<select
								class="act-field card"
								bind:value={specialCard}
								aria-label="Card the special box is for"
							>
								<option value="">Any card</option>
								{#each shop.cards as c (c.id)}
									<option value={c.id}>{c.name}</option>
								{/each}
							</select>
						{/if}
						{#if counted(item)}
							<input
								class="act-field amount"
								type="number"
								min="1"
								max={shop.maxAmount}
								value={amounts[item.id] ?? 1}
								oninput={(e) =>
									(amounts[item.id] = Math.max(
										1,
										Math.min(shop!.maxAmount, Number(e.currentTarget.value) || 1)
									))}
								aria-label="Amount of {item.name}"
							/>
						{/if}
						<Button class="act-action" disabled={busy !== null} onclick={() => purchase(item)}>
							{busy === item.id ? '…' : 'Buy'}
						</Button>
					</span>
				</li>
			{/each}
		</ul>
	{/if}
</Screen>

<style>
	.wallet {
		margin: 0;
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 8px;
	}
	@media (max-width: 480px) {
		.wallet {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	.wallet div {
		display: flex;
		flex-direction: column;
		gap: 4px;
		padding: 10px 12px;
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-2);
		border: 2px solid var(--ra-canvas-4);
	}
	.wallet dt {
		font-size: 11px;
	}
	dd {
		margin: 0;
		font-size: 17px;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		color: var(--ra-ink-hi);
	}
	.amount {
		width: 72px;
	}
	.card {
		width: 140px;
	}
	@media (max-width: 480px) {
		.amount {
			width: 56px;
		}
		.card {
			width: 100%;
			flex: 1 1 100%;
		}
		.act-controls:has(.card) {
			flex-wrap: wrap;
			justify-content: flex-end;
			width: 100%;
		}
	}
</style>
