<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '@rwby/design-core';
	import {
		getCardArtUri,
		getCardIconUri,
		formatIv,
		getCardRarityName,
		rarityToColor
	} from '../card';
	import { newBadgeLine } from '../badges';
	import type { BadgeView } from '../badges';
	import { accentFor } from './order';
	import { ACCENT_AFTER_JINGLE_S, CARD_AT_MS, DONE_AT_MS } from './timing';
	import { play, stopGroup } from '../sound';
	import type { OpenedCard } from './types';

	type Props = {
		card: OpenedCard;
		/** The color of the box being opened, e.g. "var(--ra-rarity-common)". */
		boxToken: string;
		/** Another box of this kind is on the shelf. */
		canNext: boolean;
		/** An open request is in flight; Next waits for it. */
		opening: boolean;
		/** Badges this open newly earned, shown once the card is. */
		newBadges?: BadgeView[];
		onNext: () => void;
		onBack: () => void;
	};
	let { card, boxToken, canNext, opening, newBadges, onNext, onBack }: Props = $props();

	// Every pull runs the same full timeline, so nothing hints at the rarity
	// before the card shows: the box shakes, pops, a flash in the box color,
	// then the card falls in under the rays. The flash and rays take the box
	// color (--tc); only the card itself wears the rarity color (--rc).
	const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
	let rm = $derived(reduced());

	// box → card → done: when the actions may show. Reduced motion keeps the
	// timers, so the card simply appears at CARD_AT_MS.
	let phase = $state<'box' | 'card' | 'done'>('box');

	$effect(() => {
		const t1 = setTimeout(() => (phase = 'card'), CARD_AT_MS);
		const t2 = setTimeout(() => (phase = 'done'), DONE_AT_MS);
		return () => {
			clearTimeout(t1);
			clearTimeout(t2);
		};
	});

	// The sound runs in full even without motion: the pack opens, paper
	// rustles under the shake, the card lands on the jingle's first note, and
	// the rarity accent rides the jingle's final chord. Leaving this reveal —
	// next box or a tap on the card — fades the boxes group out.
	onMount(() => {
		play('pack-open');
		play('paper-rustle', { delay: 0.15 });
		const atCard = CARD_AT_MS / 1000;
		play('card-place', { delay: atCard });
		play('jingle', { delay: atCard });
		const accent = accentFor(card.rarity);
		if (accent) play(accent, { delay: atCard + ACCENT_AFTER_JINGLE_S });
		return () => stopGroup('boxes', 150);
	});

	// The card art: the battle render, falling back to the icon.
	// svelte-ignore state_referenced_locally
	let art = $state(getCardArtUri(card.cardType));
	function artFailed(): void {
		const fallback = getCardIconUri(card.cardType);
		if (art !== fallback) art = fallback;
	}

	const ICONS = ['□', '◇', '♡', '♤', '♧', '☆'];
	function rarityIcon(rarity: number): string {
		return ICONS[rarity] ?? ICONS[0];
	}
</script>

<div class="reveal">
	<div class="stage" class:rm style={`--rc:${rarityToColor(card.rarity)}; --tc:${boxToken}`}>
		{#if !rm}
			<div class="rays" aria-hidden="true"></div>
			<div class="flash" aria-hidden="true"></div>
			<div class="box bigbox" aria-hidden="true"></div>
		{/if}
		<!-- The card is the way out: tap it to return to the shelf. -->
		<button
			type="button"
			class="card"
			class:shown={phase !== 'box'}
			disabled={phase === 'box'}
			aria-hidden={phase === 'box' ? 'true' : undefined}
			aria-label={`${card.name}: back to the shelf`}
			onclick={onBack}
		>
			<img class="ra-cutout" src={art} alt={card.name} onerror={artFailed} />
			<span class="lbl">
				{card.name}
				<small>
					{rarityIcon(card.rarity)}
					{getCardRarityName(card.rarity).toUpperCase()} · IV
					{formatIv(card.iv)}%
				</small>
			</span>
		</button>
	</div>
	{#if phase === 'done' && newBadges?.length}
		<div class="badges" role="status">
			{#each newBadges as b (b.id)}
				<p>{newBadgeLine(b)}</p>
			{/each}
		</div>
	{/if}
	<div class="actions">
		{#if canNext}
			<Button size="sm" disabled={opening} onclick={onNext}>Next box</Button>
		{/if}
		<p class="hint" class:on={phase === 'done'}>Tap the card to return to the shelf</p>
	</div>
</div>

<style>
	.reveal {
		display: flex;
		flex-direction: column;
		gap: 10px;
		width: 100%;
	}
	.stage {
		height: 330px;
		display: flex;
		align-items: center;
		justify-content: center;
		position: relative;
		border-radius: 10px;
		background: radial-gradient(circle at 50% 55%, var(--ra-canvas-3), var(--ra-canvas-0) 70%);
		overflow: hidden;
	}
	.bigbox {
		width: 120px;
		height: 120px;
		position: absolute;
	}
	.bigbox.box {
		border-radius: 12px;
		background: linear-gradient(
			145deg,
			var(--tc),
			color-mix(in oklab, var(--tc) 35%, var(--ra-canvas-0))
		);
		box-shadow:
			0 0 24px -4px var(--tc),
			inset 0 0 0 3px color-mix(in oklab, var(--tc) 60%, white);
	}
	.bigbox.box::after {
		content: '';
		position: absolute;
		left: 0;
		right: 0;
		top: 44%;
		height: 14px;
		background: color-mix(in oklab, var(--tc) 40%, var(--ra-canvas-0));
	}
	/* The flash and rays glow in the box color until the card is visible;
	 * only the card's frame and label carry the rarity color. */
	.flash {
		position: absolute;
		inset: 0;
		opacity: 0;
		background: radial-gradient(circle at 50% 55%, var(--tc) 0, transparent 60%);
	}
	.rays {
		position: absolute;
		width: 520px;
		height: 520px;
		opacity: 0;
		background: repeating-conic-gradient(
			from 0deg,
			color-mix(in oklab, var(--tc) 50%, transparent) 0 6deg,
			transparent 6deg 18deg
		);
		border-radius: 50%;
		mask: radial-gradient(circle, black 20%, transparent 65%);
	}
	.card {
		width: 150px;
		height: 210px;
		border-radius: 10px;
		position: absolute;
		opacity: 0;
		overflow: hidden;
		border: 2px solid var(--rc);
		box-shadow: 0 0 30px -4px var(--rc);
		background: var(--ra-canvas-2);
	}
	button.card {
		padding: 0;
		font: inherit;
		color: inherit;
		text-align: left;
		cursor: pointer;
		/* translate/scale, not transform: the cardin animation holds transform. */
		transition:
			translate 0.15s ease-out,
			scale 0.15s ease-out,
			box-shadow 0.15s ease-out;
	}
	button.card:disabled {
		cursor: default;
	}
	button.card:not(:disabled):hover {
		translate: 0 -3px;
		scale: 1.03;
		box-shadow: 0 0 40px -2px var(--rc);
	}
	button.card:focus-visible {
		outline: 2px solid var(--ra-ink-hi);
		outline-offset: 3px;
	}
	.card img {
		--ra-art-tier: var(--rc);
		width: 100%;
		height: 100%;
		object-fit: cover;
		object-position: top;
	}
	.lbl {
		display: block;
		position: absolute;
		left: 0;
		right: 0;
		bottom: 0;
		padding: 6px 8px;
		background: linear-gradient(
			transparent,
			color-mix(in srgb, var(--ra-canvas-0) 95%, transparent)
		);
		font-family: var(--ra-font-display);
		color: var(--ra-ink-hi);
		font-size: 13px;
	}
	.lbl small {
		display: block;
		color: var(--rc);
		font-family: var(--ra-font-mono);
		font-size: 10.5px;
	}
	/* The timeline: shake → pop → flash → rays → card at 1.4s (CARD_AT_MS). */
	.stage:not(.rm) .bigbox {
		animation:
			shake 1.1s ease-in 0s 1 forwards,
			pop 0.25s ease-out 1.1s forwards;
	}
	.stage:not(.rm) .flash {
		animation: flash 0.9s ease-out 1.25s forwards;
	}
	.stage:not(.rm) .rays {
		animation:
			rays 3s linear 1.25s infinite,
			fadein 0.4s 1.25s forwards;
	}
	.stage:not(.rm) .card {
		animation: cardin 0.6s cubic-bezier(0.2, 1.4, 0.4, 1) 1.4s forwards;
	}
	/* Reduced motion: no shake, flash, rays or flip; the phase timers are
	 * unchanged, so the card simply appears when the phase turns. */
	.stage.rm .card {
		animation: none;
	}
	.stage.rm .card.shown {
		opacity: 1;
	}
	@keyframes shake {
		0% {
			transform: rotate(0);
		}
		20% {
			transform: rotate(-4deg);
		}
		40% {
			transform: rotate(5deg) scale(1.03);
		}
		60% {
			transform: rotate(-7deg) scale(1.06);
		}
		80% {
			transform: rotate(8deg) scale(1.09);
		}
		100% {
			transform: rotate(0) scale(1.12);
		}
	}
	@keyframes pop {
		to {
			transform: scale(1.6);
			opacity: 0;
		}
	}
	@keyframes flash {
		0% {
			opacity: 0;
		}
		25% {
			opacity: 1;
		}
		100% {
			opacity: 0.35;
		}
	}
	@keyframes rays {
		to {
			transform: rotate(360deg);
		}
	}
	@keyframes fadein {
		to {
			opacity: 0.9;
		}
	}
	@keyframes cardin {
		0% {
			opacity: 0;
			transform: scale(0.4) rotateY(90deg);
		}
		100% {
			opacity: 1;
			transform: scale(1) rotateY(0);
		}
	}
	.actions {
		display: flex;
		flex-direction: column;
		gap: 8px;
		align-items: center;
	}
	.hint {
		margin: 0;
		font-size: 12px;
		color: var(--ra-ink-lo);
		opacity: 0;
		transition: opacity 0.3s;
	}
	.hint.on {
		opacity: 1;
	}
	.badges {
		display: flex;
		flex-direction: column;
		gap: 4px;
		align-items: center;
	}
	.badges p {
		margin: 0;
		font-size: 13px;
		color: var(--ra-ink-hi);
	}
</style>
