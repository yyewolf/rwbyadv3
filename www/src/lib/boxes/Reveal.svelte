<script lang="ts">
	import { Button } from '@rwby/design-core';
	import { getCardIconUri, formatIv, getCardRarityName, rarityToColor } from '../card';
	import { newBadgeLine } from '../badges';
	import type { BadgeView } from '../badges';
	import { revealLength } from './order';
	import type { OpenedCard } from './types';

	type Props = {
		card: OpenedCard;
		/** The color of the box being opened, e.g. "var(--ra-rarity-common)". */
		boxToken: string;
		/** Another box of this kind is on the shelf. */
		canNext: boolean;
		/** An open request is in flight; Next waits for it. */
		opening: boolean;
		/** The session's "Skip animations" flag. */
		skip: boolean;
		/** Badges this open newly earned, shown once the card is. */
		newBadges?: BadgeView[];
		onToggleSkip: () => void;
		onNext: () => void;
		onBack: () => void;
	};
	let { card, boxToken, canNext, opening, skip, newBadges, onToggleSkip, onNext, onBack }: Props =
		$props();

	// The animation timeline, from the approved mockup: the box shakes, pops,
	// a flash in the rarity color, then the card falls in under the rays.
	// The short one plays for Common and Uncommon pulls.
	type Timeline = { cardAt: number; doneAt: number };
	const FULL: Timeline = { cardAt: 1400, doneAt: 2000 };
	const SHORT: Timeline = { cardAt: 420, doneAt: 770 };

	const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

	let len = $derived(revealLength(card.rarity));
	let skipAnim = $derived(skip || reduced());

	// box → card → done: when the actions may show. skipAnim jumps to done.
	let phase = $state<'box' | 'card' | 'done'>('box');

	$effect(() => {
		if (skipAnim) {
			phase = 'done';
			return;
		}
		const tl = len === 'full' ? FULL : SHORT;
		const t1 = setTimeout(() => (phase = 'card'), tl.cardAt);
		const t2 = setTimeout(() => (phase = 'done'), tl.doneAt);
		return () => {
			clearTimeout(t1);
			clearTimeout(t2);
		};
	});

	// The card art: the battle render, falling back to the icon.
	// svelte-ignore state_referenced_locally
	let art = $state(`/cdn/cards/${card.cardType}/battle.png`);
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
	<div
		class="stage"
		class:short={len === 'short'}
		class:skip={skipAnim}
		style={`--rc:${rarityToColor(card.rarity)}; --tc:${boxToken}`}
	>
		{#if !skipAnim}
			<div class="rays" aria-hidden="true"></div>
			<div class="flash" aria-hidden="true"></div>
			<div class="box bigbox" aria-hidden="true"></div>
		{/if}
		<div class="card" aria-hidden={phase === 'box' && !skipAnim ? 'true' : undefined}>
			<img src={art} alt={card.name} onerror={artFailed} />
			<div class="lbl">
				{card.name}
				<small>
					{rarityIcon(card.rarity)}
					{getCardRarityName(card.rarity).toUpperCase()} · IV
					{formatIv(card.iv)}%
				</small>
			</div>
		</div>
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
		<Button variant="ghost" size="sm" onclick={onToggleSkip}>
			{skip ? 'Show animations' : 'Skip animations'}
		</Button>
		<Button variant="ghost" size="sm" onclick={onBack}>Back</Button>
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
	.flash {
		position: absolute;
		inset: 0;
		opacity: 0;
		background: radial-gradient(circle at 50% 55%, var(--rc) 0, transparent 60%);
	}
	.rays {
		position: absolute;
		width: 520px;
		height: 520px;
		opacity: 0;
		background: repeating-conic-gradient(
			from 0deg,
			color-mix(in oklab, var(--rc) 50%, transparent) 0 6deg,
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
	.card img {
		width: 100%;
		height: 100%;
		object-fit: cover;
		object-position: top;
	}
	.lbl {
		position: absolute;
		left: 0;
		right: 0;
		bottom: 0;
		padding: 6px 8px;
		background: linear-gradient(transparent, color-mix(in srgb, var(--ra-canvas-0) 95%, transparent));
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
	/* The full timeline: shake → pop → flash → rays → card. */
	.stage:not(.skip):not(.short) .bigbox {
		animation:
			shake 1.1s ease-in 0s 1 forwards,
			pop 0.25s ease-out 1.1s forwards;
	}
	.stage:not(.skip):not(.short) .flash {
		animation: flash 0.9s ease-out 1.25s forwards;
	}
	.stage:not(.skip):not(.short) .rays {
		animation:
			rays 3s linear 1.25s infinite,
			fadein 0.4s 1.25s forwards;
	}
	.stage:not(.skip):not(.short) .card {
		animation: cardin 0.6s cubic-bezier(0.2, 1.4, 0.4, 1) 1.4s forwards;
	}
	/* The short one for Common and Uncommon pulls: ~0.5 s to the card. */
	.stage:not(.skip).short .bigbox {
		animation:
			shake 0.3s ease-in 0s 1 forwards,
			pop 0.12s ease-out 0.3s forwards;
	}
	.stage:not(.skip).short .flash {
		animation: flash 0.3s ease-out 0.32s forwards;
	}
	.stage:not(.skip).short .rays {
		animation:
			rays 3s linear 0.32s infinite,
			fadein 0.25s 0.32s forwards;
	}
	.stage:not(.skip).short .card {
		animation: cardin 0.35s cubic-bezier(0.2, 1.4, 0.4, 1) 0.42s forwards;
	}
	/* Skipping: the card stands still, fully shown. */
	.stage.skip .card {
		animation: none;
		opacity: 1;
		transform: none;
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
		gap: 8px;
		justify-content: center;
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
