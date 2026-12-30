<script lang="ts">
	import ClashGlyph from './ClashGlyph.svelte';
	import { beaten, clashName } from './clash';
	import type { ClashType } from './types';

	type Props = {
		name: string;
		clash: ClashType;
		semblance?: boolean;
		/** Known for the player's own moves only: a played card shows name and suit. */
		power?: number;
		cost?: number;
		/** Why it can't be played now, in place of what it beats. */
		blocked?: string;
		/** Semblance only: how full the Aura it needs is, 0 to 1. */
		charge?: number;
		/** In the middle of the table: no numbers, smaller type. */
		played?: boolean;
	};

	let {
		name,
		clash,
		semblance = false,
		power = 0,
		cost = 0,
		blocked = '',
		charge = 1,
		played = false
	}: Props = $props();

	const kind = $derived(semblance ? 'semblance' : clash);
	const target = $derived(semblance ? undefined : beaten(clash));
	const suit = $derived(
		semblance ? 'var(--ra-torch)' : `var(--ra-clash-${clashName(clash) ? clash : 'none'})`
	);
</script>

<span
	class="face"
	class:semblance
	class:played
	class:blocked={!!blocked}
	style="--suit: {suit}; --charge: {charge}"
>
	{#if semblance && !played}<span class="charge" aria-hidden="true"></span>{/if}
	<span class="art"><ClashGlyph {kind} /></span>
	<span class="name">{name}</span>
	{#if !played}
		{#if power > 0}
			<span class="power"><span class="sr-only">Power </span>{power}</span>
		{/if}
		{#if cost > 0}<span class="cost">{cost} Aura</span>{/if}
		<span class="hint">
			{#if blocked}
				{blocked}
			{:else if target}
				beats <span class="mark"><ClashGlyph kind={target} /></span> {clashName(target)}
			{:else}
				{semblance ? 'Semblance' : 'no clash'}
			{/if}
		</span>
	{/if}
</span>

<style>
	.face {
		position: relative;
		display: grid;
		grid-template:
			'power cost' minmax(1.5rem, auto)
			'art art' 1fr
			'name name' auto
			'hint hint' auto / 1fr auto;
		gap: 2px 6px;
		width: 100%;
		height: 100%;
		padding: 11px 13px 12px;
		box-sizing: border-box;
		overflow: hidden;
		border: 2px solid color-mix(in oklab, var(--suit) 45%, var(--ra-canvas-3));
		border-radius: var(--ra-radius-md);
		background: var(--ra-canvas-2);
		color: var(--ra-ink);
		font-family: var(--ra-font-body);
		text-align: center;
	}
	.power {
		grid-area: power;
		justify-self: start;
		font: 700 1.5rem/1 var(--ra-font-display);
		color: var(--ra-ink-hi);
	}
	.cost {
		grid-area: cost;
		padding-top: 3px;
		font-size: 0.75rem;
		color: var(--ra-rarity-rare);
	}
	.art {
		grid-area: art;
		align-self: center;
		font-size: 3rem;
		line-height: 1;
		color: var(--suit);
	}
	.name {
		grid-area: name;
		font: 700 0.95rem/1.15 var(--ra-font-display);
		color: var(--ra-ink-hi);
		text-wrap: balance;
	}
	.hint {
		grid-area: hint;
		font-size: 0.75rem;
		line-height: 1.3;
		color: var(--ra-ink-lo);
	}

	/* The Semblance is the one card with a second frame, like a card back, and
	   it fills from the bottom as the Aura it needs comes in. */
	.semblance {
		border-color: var(--ra-torch-dim);
		box-shadow:
			inset 0 0 0 4px var(--ra-canvas-1),
			inset 0 0 0 5px var(--ra-torch-dim);
	}
	.semblance > :not(.charge) {
		position: relative;
	}
	.charge {
		position: absolute;
		inset: 5px;
		background: color-mix(in oklab, var(--ra-torch) 20%, var(--ra-canvas-2));
		transform: scaleY(var(--charge));
		transform-origin: bottom;
		transition: transform var(--ra-duration-slow) var(--ra-ease-out);
	}

	/* Out of reach: the card fades, the reason does not. */
	.blocked {
		border-color: var(--ra-line);
	}
	.blocked > :not(.hint, .charge) {
		opacity: 0.4;
	}
	.blocked .hint {
		color: var(--ra-ink-hi);
	}

	.played {
		grid-template: 'art' 1fr 'name' auto / 1fr;
	}
	.played .name {
		font-size: 0.85rem;
	}

	/* On phones a card lies on its side: suit left, words right. */
	@media (max-width: 479px) {
		.face {
			grid-template:
				'art name name power' auto
				'art hint cost cost' auto / auto 1fr auto auto;
			align-content: center;
			align-items: center;
			gap: 1px 6px;
			padding: 6px 9px;
			text-align: left;
		}
		.mark {
			display: none;
		}
		.art {
			font-size: 1.4rem;
		}
		.name {
			font-size: 0.85rem;
		}
		.power {
			font-size: 1.15rem;
			justify-self: end;
		}
		.cost {
			padding: 0;
		}
		.hint,
		.cost {
			white-space: nowrap;
			font-size: 0.7rem;
		}
		.played {
			grid-template: 'art name' auto / auto 1fr;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.charge {
			transition: none;
		}
	}
</style>
