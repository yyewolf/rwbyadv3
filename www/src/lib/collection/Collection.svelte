<script lang="ts">
	// The backpack: every available card, filtered like /inventory, with a
	// detail panel to read a card, select it or favourite it. In pick mode
	// (Missions) the panel's action picks the card instead.
	import { onMount } from 'svelte';
	import { Button, RarityBadge, formatEv, tierToken } from '@rwby/design-core';
	import { getCards, selectCard, setFavorite, type OwnedCard } from '../activity/api';
	import { formatIv, getCardArtUri, getCardIconUri } from '../card';
	import { filterCards, type Kind } from './filter';
	import Screen from '../activity/Screen.svelte';

	type Pick = {
		/** The screen title, e.g. "Send on a mission". */
		title: string;
		/** The panel button, e.g. "Send". */
		action: string;
		/** Cards that may not be picked show why, or null when they may. */
		refuse: (card: OwnedCard, selectedId: string) => string | null;
		onPick: (card: OwnedCard) => void;
	};

	type Props = {
		onLeave: () => void;
		/** Called after the selected card changed, so Home can follow. */
		onSelected?: () => void;
		/** Opens the Forge on a card; absent hides the panel's Upgrade button. */
		onUpgrade?: (cardId: string) => void;
		/** Opens the boxes screen: the empty backpack's button. */
		onOpenBoxes?: () => void;
		pick?: Pick;
	};
	let { onLeave, onSelected, onUpgrade, onOpenBoxes, pick }: Props = $props();

	let cards = $state<OwnedCard[] | null>(null);
	let selectedId = $state('');
	let error = $state<string | null>(null);
	let actionError = $state<string | null>(null);
	let busy = $state(false);

	let name = $state('');
	let kind = $state<Kind>('all');
	let favorites = $state(false);
	let open = $state<OwnedCard | null>(null);

	const shown = $derived(cards ? filterCards(cards, { name, kind, favorites }) : []);

	onMount(load);

	async function load(): Promise<void> {
		const res = await getCards();
		if (!res.ok) {
			error = res.error;
			return;
		}
		cards = res.data.cards;
		selectedId = res.data.selectedId;
	}

	function show(card: OwnedCard): void {
		open = card;
		actionError = null;
	}

	async function choose(card: OwnedCard): Promise<void> {
		busy = true;
		const res = await selectCard(card.id);
		busy = false;
		if (!res.ok) {
			actionError = res.error;
			return;
		}
		cards = res.data.cards;
		selectedId = res.data.selectedId;
		onSelected?.();
	}

	async function toggleFavorite(card: OwnedCard): Promise<void> {
		const want = !card.favorite;
		card.favorite = want;
		const res = await setFavorite(card.id, want);
		if (!res.ok) {
			card.favorite = !want;
			actionError = res.error;
		}
	}

	const refusal = $derived(open && pick ? pick.refuse(open, selectedId) : null);

	// EV reads as part of the IV line and is hidden until the card has some;
	// a buffed card adds its Dust count, like the forge's panel shows them.
	// Built as a string so its separators survive the template's whitespace
	// trimming.
	function evLabel(ev: number, buffs: number): string {
		const evPart = ev > 0 ? ` · EV +${formatEv(ev)}` : '';
		const dustPart = buffs > 0 ? ` · ✨${buffs}` : '';
		return evPart + dustPart;
	}
</script>

<Screen title={pick ? pick.title : 'Collection'} onBack={open ? () => (open = null) : onLeave}>
	{#if error}
		<p class="act-empty">{error}</p>
	{:else if !cards}
		<p class="act-empty">Loading…</p>
	{:else if open}
		{@const c = open}
		<section class="detail" style="--tier: var({tierToken(c.rarity, c.grimm)})">
			<img class="art ra-cutout" src={getCardArtUri(c.cardType)} alt="" />
			<div class="facts">
				<h3>
					{c.name}
					{#if c.id === selectedId}<span class="chip">Selected</span>{/if}
				</h3>
				<p class="line">
					<RarityBadge rarity={c.rarity} grimm={c.grimm} />
					{#if c.buffs}<span class="buffs">+{c.buffs}</span>{/if}
					<span class="muted">N°{c.number}</span>
				</p>
				<p class="line">
					<span>Level {c.level}</span>
					<span class="muted">{c.xp.toLocaleString()} / {c.xpNext.toLocaleString()} XP</span>
					<span>IV {formatIv(c.iv)}%{evLabel(c.ev, c.buffs)}</span>
				</p>
				{#if c.categories.length}
					<p class="muted small">{c.categories.join(', ')}</p>
				{/if}
				<dl class="stats">
					<div>
						<dt>Health</dt>
						<dd>{c.stats.health}</dd>
					</div>
					<div>
						<dt>Damage</dt>
						<dd>{c.stats.damage}</dd>
					</div>
					<div>
						<dt>Aura</dt>
						<dd>{c.stats.aura}</dd>
					</div>
					<div>
						<dt>Armor</dt>
						<dd>{c.stats.armor}</dd>
					</div>
					<div>
						<dt>Healing</dt>
						<dd>{c.stats.healing}</dd>
					</div>
					<div>
						<dt>Speed</dt>
						<dd>{c.stats.speed}</dd>
					</div>
				</dl>
				<div class="actions">
					{#if pick}
						<Button disabled={busy || !!refusal} onclick={() => pick.onPick(c)}>
							{pick.action}
						</Button>
					{:else}
						<Button disabled={busy || c.id === selectedId} onclick={() => choose(c)}>
							{c.id === selectedId ? 'Selected' : 'Select'}
						</Button>
						{#if onUpgrade}
							<Button variant="ghost" onclick={() => onUpgrade(c.id)}>Upgrade</Button>
						{/if}
						<Button variant="ghost" onclick={() => toggleFavorite(c)}>
							{c.favorite ? '★ Favourite' : '☆ Favourite'}
						</Button>
					{/if}
				</div>
				{#if refusal}<p class="error">{refusal}</p>{/if}
				{#if actionError}<p class="error">{actionError}</p>{/if}
			</div>
		</section>
	{:else}
		<div class="filters">
			<input
				class="act-field"
				type="search"
				placeholder="Search by name"
				bind:value={name}
				aria-label="Search"
			/>
			<div class="chips" role="group" aria-label="Kind">
				{#each [['all', 'All'], ['characters', 'Characters'], ['grimm', 'Grimm']] as [k, label] (k)}
					<button
						type="button"
						class="chip-btn"
						aria-pressed={kind === k}
						onclick={() => (kind = k as Kind)}
					>
						{label}
					</button>
				{/each}
				<button
					type="button"
					class="chip-btn"
					aria-pressed={favorites}
					onclick={() => (favorites = !favorites)}
				>
					★
				</button>
			</div>
		</div>
		{#if shown.length === 0}
			<p class="act-empty">
				{cards.length === 0
					? 'Your backpack is empty. Open a box to get cards.'
					: 'No card matches.'}
			</p>
			{#if cards.length === 0 && onOpenBoxes}
				<Button class="empty-action" onclick={onOpenBoxes}>Open your boxes</Button>
			{/if}
		{:else}
			<ul class="grid">
				{#each shown as c (c.id)}
					{@const refused = pick ? pick.refuse(c, selectedId) : null}
					<li>
						<button
							type="button"
							class="tile"
							class:dim={!!refused}
							style="--tier: var({tierToken(c.rarity, c.grimm)})"
							onclick={() => show(c)}
						>
							<img class="ra-cutout" src={getCardIconUri(c.cardType)} alt="" loading="lazy" />
							<span class="name"><span>{c.name}</span></span>
							<span class="lvl">
								Lv {c.level} <span class="iv" title="IV">· {formatIv(c.iv)}%</span>
							</span>
							{#if c.id === selectedId}<span class="mark sel" title="Selected">●</span>{/if}
							{#if c.favorite}<span class="mark fav" title="Favourite">★</span>{/if}
						</button>
					</li>
				{/each}
			</ul>
		{/if}
	{/if}
</Screen>

<style>
	/* The empty backpack's button sits centered under its line. */
	:global(.empty-action) {
		align-self: center;
	}
	.filters {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.chips {
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
	}
	.chip-btn {
		font: inherit;
		font-size: 14px;
		height: 32px;
		min-width: 44px;
		box-sizing: border-box;
		padding: 0 14px;
		border-radius: 999px;
		border: 2px solid var(--ra-canvas-4);
		background: var(--ra-canvas-2);
		color: var(--ra-ink-lo);
		cursor: pointer;
	}
	.chip-btn[aria-pressed='true'] {
		border-color: var(--ra-torch);
		color: var(--ra-ink-hi);
	}
	.grid {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(100px, 1fr));
		grid-auto-rows: 1fr;
		gap: 8px;
	}
	.grid li {
		display: flex;
	}
	.tile {
		position: relative;
		width: 100%;
		font: inherit;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 4px;
		box-sizing: border-box;
		padding: 10px 6px 8px;
		border-radius: var(--ra-radius-sm);
		border: 2px solid var(--tier);
		background: var(--ra-canvas-2);
		color: var(--ra-ink-hi);
		cursor: pointer;
	}
	.tile:hover {
		background: var(--ra-canvas-3);
	}
	.tile.dim {
		opacity: 0.45;
	}
	.tile img {
		--ra-art-tier: var(--tier);
		width: 56px;
		height: 56px;
		object-fit: cover;
		border-radius: var(--ra-radius-sm);
	}
	/* Two lines are always kept for the name, so every tile is as tall. */
	.tile .name {
		font-size: 13px;
		line-height: 16px;
		min-height: 32px;
		display: flex;
		align-items: center;
		justify-content: center;
		text-align: center;
	}
	.tile .name span {
		overflow: hidden;
		display: -webkit-box;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		-webkit-box-orient: vertical;
	}
	.tile .lvl {
		font-size: 12px;
		line-height: 16px;
		color: var(--ra-team-yellow);
		white-space: nowrap;
	}
	.tile .iv {
		color: var(--ra-ink-lo);
	}
	.mark {
		position: absolute;
		top: 4px;
		font-size: 12px;
		line-height: 16px;
	}
	.mark.sel {
		left: 6px;
		color: var(--ra-torch);
	}
	.mark.fav {
		right: 6px;
		color: var(--ra-team-yellow);
	}
	.detail {
		display: flex;
		align-items: flex-start;
		gap: 16px;
		flex-wrap: wrap;
		background: var(--ra-canvas-2);
		border: 2px solid var(--tier);
		border-radius: var(--ra-radius-sm);
		padding: 14px;
	}
	.art {
		--ra-art-tier: var(--tier);
		border-radius: var(--ra-radius-md);
		width: 160px;
		height: 160px;
		object-fit: contain;
		flex-shrink: 0;
		margin: 0 auto;
	}
	.facts {
		flex: 1 1 240px;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	h3 {
		margin: 0;
		font-family: var(--ra-font-display);
		font-size: 20px;
		line-height: 28px;
		color: var(--ra-ink-hi);
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.chip {
		font-family: var(--ra-font-body);
		font-size: 12px;
		line-height: 1;
		padding: 4px 8px;
		border-radius: 999px;
		background: var(--ra-torch);
		color: var(--ra-canvas-0);
	}
	.line {
		margin: 0;
		display: flex;
		align-items: center;
		gap: 4px 12px;
		flex-wrap: wrap;
		color: var(--ra-ink-hi);
	}
	.muted {
		color: var(--ra-ink-lo);
	}
	.small {
		margin: 0;
		font-size: 13px;
	}
	.buffs {
		color: var(--ra-team-yellow);
	}
	.stats {
		margin: 0;
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 6px;
	}
	.stats div {
		background: var(--ra-canvas-1);
		border-radius: var(--ra-radius-sm);
		padding: 6px 10px;
	}
	dt {
		font-family: var(--ra-font-display);
		font-size: 11px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 1px;
		color: var(--ra-ink-lo);
	}
	dd {
		margin: 0;
		font-size: 16px;
		color: var(--ra-ink-hi);
	}
	.actions {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
	}
	.actions :global(.ra-btn) {
		min-width: 140px;
	}
	.error {
		margin: 0;
		color: var(--ra-team-red, #e5484d);
	}
</style>
