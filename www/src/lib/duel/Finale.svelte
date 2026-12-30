<script lang="ts">
	import { Button, GameCard, formatLien } from '@rwby/design-core';
	import { getCardArtUri } from '../card';
	import type { DuelEnd, DuelFighter } from './types';

	type Props = {
		ended: DuelEnd;
		fighters: [DuelFighter, DuelFighter];
		/** Sides in screen order: the viewer's fighter first. */
		order: readonly [number, number];
		/** The side that won, -1 for nobody. */
		crowned: number;
		mySide: number;
		title: string;
		line: string;
		/** The name of the biggest hit's attack. */
		biggest: string;
		narrow: boolean;
		/** The cards by side, so the screen can fly them in from the fight. */
		cards: HTMLElement[];
		onLeave: () => void;
	};

	let {
		ended,
		fighters,
		order,
		crowned,
		mySide,
		title,
		line,
		biggest,
		narrow,
		cards = $bindable(),
		onLeave
	}: Props = $props();

	const recap = $derived(ended.recap);
	const tallies = $derived([
		{ label: 'Clashes won', values: order.map((i) => recap.clashes[i]) },
		{ label: 'Damage', values: order.map((i) => recap.damage[i]) }
	]);
	const share = (v: number, of: number[]) => (v / Math.max(1, ...of)) * 100;

	const rewards = $derived.by(() => {
		const r = ended.rewards;
		if (!r || mySide < 0) return [];
		return [
			{ value: `+${formatLien(r.liens)}`, label: 'Liens', on: r.liens > 0, liens: true },
			{
				value: `+${r.cardXp} XP`,
				label: fighters[mySide].name,
				on: r.cardXp > 0,
				liens: false
			},
			{ value: `+${r.playerXp} XP`, label: 'You', on: r.playerXp > 0, liens: false }
		].filter((x) => x.on);
	});
</script>

<section class="finale" aria-label="Result">
	<header>
		<h2 class:win={crowned >= 0 && (mySide < 0 || crowned === mySide)}>{title}</h2>
		{#if line}<p>{line}</p>{/if}
	</header>

	<div class="stage">
		{#each order as i (i)}
			{@const f = fighters[i]}
			<div class="fcard" class:lost={crowned >= 0 && crowned !== i} bind:this={cards[i]}>
				<!-- The result is the duel's showcase moment: full art, like the pack reveal. -->
				<div class="pose">
					<GameCard
						icon={getCardArtUri(f.card)}
						cutout
						name={f.name}
						rarity={f.rarity}
						level={f.level}
						size={crowned === i && !narrow ? 'lg' : narrow && crowned !== i ? 'sm' : 'md'}
						style={narrow ? `width: ${crowned === i ? 11 : crowned < 0 ? 9 : 7.5}rem` : undefined}
					/>
				</div>
			</div>
		{/each}
	</div>

	{#if rewards.length}
		<ul class="rewards" aria-label="Rewards">
			{#each rewards as r, n (r.label)}
				<li style="--n: {n}">
					<b class:liens={r.liens}>{r.value}</b>
					<span>{r.label}</span>
				</li>
			{/each}
		</ul>
	{/if}
	{#each ended.notes as n (n)}<p class="note">{n}</p>{/each}

	<div class="tallies">
		{#each tallies as t (t.label)}
			<div class="tally">
				<b class:more={t.values[0] > t.values[1]}>{t.values[0]}</b>
				<span class="track left"><i style="width: {share(t.values[0], t.values)}%"></i></span>
				<span class="what">{t.label}</span>
				<span class="track"><i style="width: {share(t.values[1], t.values)}%"></i></span>
				<b class:more={t.values[1] > t.values[0]}>{t.values[1]}</b>
			</div>
		{/each}
		{#if recap.biggest.amount > 0}
			<p class="biggest">
				Biggest hit: {biggest} by {fighters[recap.biggest.side]?.name}, {recap.biggest.amount}
			</p>
		{/if}
	</div>

	<Button onclick={onLeave}>Back</Button>
</section>

<style>
	.finale {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 20px;
		margin-block: auto;
	}
	header {
		text-align: center;
	}
	h2 {
		margin: 0;
		font: 700 3rem/1.1 var(--ra-font-display);
		color: var(--ra-ink-hi);
		text-wrap: balance;
	}
	h2.win {
		color: var(--ra-torch-bright);
		animation: slam 600ms var(--ra-ease-spring);
	}
	header p {
		margin: 8px 0 0;
		color: var(--ra-ink);
	}

	/* The winner stands in front; the loser is shoved back, like a card that lost a clash. */
	.stage {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 28px;
	}
	.pose {
		transition:
			transform 500ms var(--ra-ease-out),
			filter 500ms var(--ra-ease-out);
	}
	.lost .pose {
		transform: rotate(5deg);
		filter: saturate(0.25) brightness(0.8);
	}
	.lost:first-child .pose {
		transform: rotate(-5deg);
	}

	.rewards {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 10px 36px;
		margin: 0;
		padding: 0;
		list-style: none;
		text-align: center;
	}
	.rewards li {
		display: flex;
		flex-direction: column;
		animation: rise 400ms var(--ra-ease-out) both;
		animation-delay: calc(500ms + var(--n) * 140ms);
	}
	.rewards b {
		font: 500 1.6rem/1.2 var(--ra-font-mono);
		color: var(--ra-ink-hi);
	}
	.rewards b.liens {
		color: var(--ra-torch-bright);
	}
	.rewards span {
		font-size: 0.85rem;
		color: var(--ra-ink-lo);
	}
	.note {
		margin: -8px 0 0;
		text-align: center;
		font-size: 0.9rem;
		color: var(--ra-ink);
	}

	/* Both fighters against each other, in the order their cards stand. */
	.tallies {
		display: grid;
		gap: 6px;
		width: 100%;
		max-width: 520px;
	}
	.tally {
		display: grid;
		grid-template-columns: 3.5ch 1fr 6.5rem 1fr 3.5ch;
		align-items: center;
		gap: 10px;
		font-family: var(--ra-font-mono);
		color: var(--ra-ink-lo);
	}
	.tally b {
		font-weight: 500;
	}
	.tally b:first-child {
		text-align: right;
	}
	.tally b.more {
		color: var(--ra-ink-hi);
	}
	.track {
		display: flex;
		height: 6px;
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-2);
	}
	.track.left {
		justify-content: flex-end;
	}
	.track i {
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-6);
	}
	.tally:has(b.more:first-child) .left i,
	.tally:has(b.more:last-child) .track:not(.left) i {
		/* Ink, not an accent: gold and purple are rarities and would point at a card. */
		background: var(--ra-ink);
	}
	.what {
		text-align: center;
		font: 0.85rem var(--ra-font-body);
		white-space: nowrap;
	}
	.biggest {
		margin: 6px 0 0;
		text-align: center;
		font-size: 0.85rem;
		color: var(--ra-ink-lo);
	}

	@keyframes slam {
		from {
			transform: scale(1.7);
			opacity: 0;
		}
	}
	@keyframes rise {
		from {
			opacity: 0;
			translate: 0 10px;
		}
	}

	/* A short window keeps the way out on screen: smaller cards, tighter rows. */
	@media (max-height: 740px) and (min-width: 480px) {
		.finale {
			gap: 12px;
		}
		h2 {
			font-size: 2.25rem;
		}
		.stage :global(.ra-card-lg) {
			width: 11.5rem;
		}
		.stage :global(.ra-card-md) {
			width: 9rem;
		}
	}
	@media (max-width: 479px) {
		.finale {
			gap: 14px;
		}
		h2 {
			font-size: 2.25rem;
		}
		.stage {
			gap: 14px;
		}
		.rewards {
			gap: 8px 22px;
		}
		.rewards b {
			font-size: 1.25rem;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		h2.win,
		.rewards li {
			animation: none;
		}
		.pose {
			transition: none;
		}
	}
</style>
