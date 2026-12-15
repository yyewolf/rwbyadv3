<script lang="ts">
	import { Button } from '@rwby/design-core';
	import { formatIv, getCardIconUri, getCardRarityName, rarityToColor } from '../card';
	import { newBadgeLine } from '../badges';
	import { pauses, sortByRarity } from './order';
	import type { Opened, OpenedCard } from './types';

	type Props = {
		opened: Opened;
		/** The session's "Skip animations" flag, or reduced motion: no flips. */
		skip: boolean;
		onBack: () => void;
	};
	let { opened, skip, onBack }: Props = $props();

	const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
	let skipAnim = $derived(skip || reduced());

	// The results are sorted by rarity from the start.
	let sorted = $derived(sortByRarity(opened.cards));

	// Flip delays: ~180 ms apart, with an extra ~500 ms pause before each
	// Rare-or-better card, so a good pull lands on its own beat.
	const STEP_MS = 180;
	const PAUSE_MS = 500;
	function delayFor(i: number): number {
		let extra = 0;
		for (let j = 0; j <= i; j++) {
			if (pauses(sorted[j].rarity)) extra += PAUSE_MS;
		}
		return i * STEP_MS + extra;
	}

	// The summary waits for the last flip, so it never spoils the grid.
	let doneMs = $derived(sorted.length > 0 ? delayFor(sorted.length - 1) + 350 : 0);

	// The best pull of the batch glows, when it is Legendary or better.
	let best = $derived(sorted.length > 0 && sorted[0].rarity >= 4);

	// Per-rarity counts, best first, only the rarities that came out.
	let counts = $derived.by(() => {
		const m = new Map<number, number>();
		for (const c of sorted) m.set(c.rarity, (m.get(c.rarity) ?? 0) + 1);
		return [...m.entries()].sort((a, b) => b[0] - a[0]);
	});

	function artOf(card: OpenedCard): string {
		return `/cdn/cards/${card.cardType}/battle.png`;
	}
	function artFailed(card: OpenedCard): void {
		const img = document.querySelector<HTMLImageElement>(`img[data-card="${card.id}"]`);
		const fallback = getCardIconUri(card.cardType);
		if (img && img.src !== new URL(fallback, window.location.href).href) img.src = fallback;
	}
</script>

<div class="batch">
	<div class="grid">
		{#each sorted as card, i (card.id)}
			<div
				class="mini"
				class:skip={skipAnim}
				class:best={best && i === 0}
				style={`--rc:${rarityToColor(card.rarity)}; animation-delay:${delayFor(i)}ms`}
			>
				<img
					src={artOf(card)}
					alt={card.name}
					data-card={card.id}
					onerror={() => artFailed(card)}
				/>
				<b>
					<span class="nm">{card.name}</span>
					<span class="ln">
						<em>{getCardRarityName(card.rarity)}</em><em>{formatIv(card.iv)}%</em>
					</span>
				</b>
			</div>
		{/each}
	</div>
	<div class="after" class:skip={skipAnim} style={`animation-delay:${doneMs}ms`}>
		{#if opened.left > 0}
			<p class="left">{opened.left} boxes left: your backpack is full</p>
		{/if}
		<div class="summary">
			{#each counts as [rarity, n] (rarity)}
				<i style={`color:${rarityToColor(rarity)}`}>
					{n}
					{getCardRarityName(rarity)}{n > 1 ? 's' : ''}
				</i>
			{/each}
		</div>
		{#if opened.newBadges.length}
			<div class="badges">
				{#each opened.newBadges as b (b.id)}
					<p>{newBadgeLine(b)}</p>
				{/each}
			</div>
		{/if}
	</div>
	<div class="actions">
		<Button variant="ghost" size="sm" onclick={onBack}>Back to shelf</Button>
	</div>
</div>

<style>
	.batch {
		display: flex;
		flex-direction: column;
		gap: 12px;
		width: 100%;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(84px, 1fr));
		gap: 8px;
	}
	.mini {
		aspect-ratio: 3 / 4;
		border-radius: 7px;
		border: 2px solid var(--rc);
		background: var(--ra-canvas-2);
		position: relative;
		overflow: hidden;
		opacity: 0;
		animation: flipin 0.35s ease-out forwards;
	}
	.mini img {
		width: 100%;
		height: 100%;
		object-fit: cover;
		object-position: top;
	}
	.mini.skip {
		animation: none;
		opacity: 1;
	}
	.mini b {
		position: absolute;
		left: 0;
		right: 0;
		bottom: 0;
		font-size: 9px;
		font-family: var(--ra-font-mono);
		padding: 2px 4px;
		background: color-mix(in srgb, var(--ra-canvas-0) 85%, transparent);
		color: var(--rc);
		font-weight: 400;
	}
	.mini b span {
		display: block;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.mini b .ln {
		display: flex;
		justify-content: space-between;
		gap: 4px;
	}
	.mini b .ln em {
		font-style: normal;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.mini b .ln em:last-child {
		flex: none;
	}
	.mini b .nm {
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-body);
		font-size: 10px;
		font-weight: 600;
	}
	.after {
		display: flex;
		flex-direction: column;
		gap: 12px;
		opacity: 0;
		animation: fadein 0.3s ease-out forwards;
	}
	.after.skip {
		animation: none;
		opacity: 1;
	}
	.mini.best {
		box-shadow: 0 0 16px -2px var(--rc);
		outline: 1px solid var(--rc);
	}
	.left {
		margin: 0;
		font-size: 13px;
		color: var(--ra-torch);
	}
	.summary {
		font-size: 12px;
		font-family: var(--ra-font-mono);
		color: var(--ra-ink-lo);
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
	}
	.summary i {
		font-style: normal;
	}
	.badges {
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.badges p {
		margin: 0;
		font-size: 13px;
		color: var(--ra-ink-hi);
	}
	.actions {
		display: flex;
		gap: 8px;
	}
	@keyframes fadein {
		to {
			opacity: 1;
		}
	}
	@keyframes flipin {
		from {
			opacity: 0;
			transform: rotateY(90deg);
		}
		to {
			opacity: 1;
			transform: none;
		}
	}
</style>
