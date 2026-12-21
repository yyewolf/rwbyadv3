<script lang="ts">
	import { onMount } from 'svelte';
	import { flip } from 'svelte/animate';
	import { Button } from '@rwby/design-core';
	import {
		formatIv,
		getCardArtUri,
		getCardIconUri,
		getCardRarityName,
		rarityToColor
	} from '../card';
	import { newBadgeLine } from '../badges';
	import { accentFor, bestOf, sortByRarity } from './order';
	import { flipDelays } from './timing';
	import { play, stopGroup } from '../sound';
	import type { Opened, OpenedCard } from './types';

	type Props = {
		opened: Opened;
		onBack: () => void;
	};
	let { opened, onBack }: Props = $props();

	const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
	let rm = $derived(reduced());

	// The grid shows the cards in draw order, so nothing marks a good pull
	// before its card is visible. Once the last one has flipped, the grid
	// re-orders by rarity, and only then the summary shows and the best pull
	// glows.
	let sortedNow = $state(false);
	let order = $derived(sortedNow ? sortByRarity(opened.cards) : opened.cards);

	// Flip starts in draw order, evenly spaced. Each card keeps its own start
	// after the sort: a moved card's delay must not change, or its finished
	// flip would rewind and hide it.
	let delays = $derived(flipDelays(opened.cards.length));
	let delayOf = $derived(new Map(opened.cards.map((c, i) => [c.id, delays[i]])));

	// The summary waits for the last flip, so it never spoils the grid.
	let doneMs = $derived(delays.length > 0 ? delays[delays.length - 1] + 350 : 0);

	// The best pull glows after the sort, when it is Legendary or better.
	let bestId = $state<string | null>(null);

	// Per-rarity counts, best first, only the rarities that came out.
	let counts = $derived.by(() => {
		const m = new Map<number, number>();
		for (const c of sortByRarity(opened.cards)) m.set(c.rarity, (m.get(c.rarity) ?? 0) + 1);
		return [...m.entries()].sort((a, b) => b[0] - a[0]);
	});

	// The sound: the pack opens, one jingle as the flips start, a short flick
	// per flip so a long batch riffles, and the best card's accent when the
	// summary shows. Leaving the batch fades the boxes group out.
	onMount(() => {
		play('pack-open');
		play('jingle');
		for (const d of delays) play('card-flick', { delay: d / 1000 });
		const accent = accentFor(bestOf(opened.cards)?.rarity ?? 0);
		if (accent) play(accent, { delay: doneMs / 1000 });
		const t = setTimeout(() => {
			sortedNow = true;
			const best = bestOf(opened.cards);
			if (best && best.rarity >= 4) bestId = best.id;
		}, doneMs);
		return () => {
			clearTimeout(t);
			stopGroup('boxes', 150);
		};
	});

	function artOf(card: OpenedCard): string {
		return getCardArtUri(card.cardType);
	}
	function artFailed(card: OpenedCard): void {
		const img = document.querySelector<HTMLImageElement>(`img[data-card="${card.id}"]`);
		const fallback = getCardIconUri(card.cardType);
		if (img && img.src !== new URL(fallback, window.location.href).href) img.src = fallback;
	}
</script>

<div class="batch">
	<div class="grid">
		{#each order as card (card.id)}
			<div
				class="mini"
				class:rm
				class:best={bestId === card.id}
				style={`--rc:${rarityToColor(card.rarity)}; animation-delay:${delayOf.get(card.id)}ms`}
				animate:flip={{ duration: rm ? 0 : 350 }}
			>
				<img
					class="ra-cutout"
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
	<div class="after" style={`animation-delay:${doneMs}ms`}>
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
		--ra-art-tier: var(--rc);
		width: 100%;
		height: 100%;
		object-fit: cover;
		object-position: top;
	}
	/* Reduced motion: the cards just show, and the sort jumps instead of sliding. */
	.mini.rm {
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
