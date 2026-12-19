<script lang="ts">
	// The Dust panel under the Forge's EV controls: one sparkle pip per buff
	// slot (lit per owned buff, dim up to the cap), what one more buff would
	// do to the card's stats, the price and the player's Dust, and the one
	// Buff button. Presentational: the Forge makes the call, plays the sound
	// and lights the card's shimmer.
	import { Button } from '@rwby/design-core';
	import type { ForgeState } from './api';
	import { buffLabel, pips } from './dust';
	import { statLine } from './forge';

	type Props = { forge: ForgeState; busy: boolean; onBuff: () => void };
	let { forge, busy, onBuff }: Props = $props();

	const label = $derived(buffLabel(forge));
	const row = $derived(pips(forge.buffs, forge.maxBuffs));
	// The promise: only the stats one more buff would change.
	const buffedLine = $derived(
		forge.statsBuffed ? statLine(forge.statsNow, forge.statsBuffed).join(' · ') : ''
	);

	// A fresh buff pops its pip once. A plain snapshot decides, seeded on the
	// first effect run, so a reload that didn't add one stays quiet.
	let prevBuffs = -1;
	let pop = $state(-1);
	$effect(() => {
		if (prevBuffs < 0) {
			prevBuffs = forge.buffs;
			return;
		}
		if (forge.buffs === prevBuffs) return;
		const grew = forge.buffs > prevBuffs;
		prevBuffs = forge.buffs;
		if (!grew) return;
		pop = forge.buffs - 1;
		const t = setTimeout(() => (pop = -1), 700);
		return () => clearTimeout(t);
	});
</script>

<section class="dust" aria-label="Dust buffs">
	<header>
		<span class="label">Dust</span>
		<span class="balance" title="Your Dust crystals">✨ {forge.dust}</span>
	</header>
	<div class="piprow" role="img" aria-label={`${forge.buffs} of ${forge.maxBuffs} buffs`}>
		{#each row as lit, i (i)}
			<span class="pip" class:lit class:pop={i === pop}>
				<svg viewBox="0 0 24 24" aria-hidden="true">
					<path
						d="M12 1.5 C12.9 7.6 16.4 11.1 22.5 12 16.4 12.9 12.9 16.4 12 22.5 11.1 16.4 7.6 12.9 1.5 12 7.6 11.1 11.1 7.6 12 1.5 Z"
					/>
				</svg>
			</span>
		{/each}
	</div>
	{#if buffedLine}
		<p class="buffed">{buffedLine}</p>
	{/if}
	<div class="buy">
		{#if forge.buffCost != null}
			<span class="price">Next buff <b>{forge.buffCost} ✨</b></span>
		{/if}
		<Button disabled={busy || label.disabled} onclick={onBuff}>{label.text}</Button>
	</div>
</section>

<style>
	.dust {
		display: grid;
		gap: 8px;
		width: min(340px, 100%);
		margin: 0 auto;
		box-sizing: border-box;
		padding: 10px 12px;
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-md);
		background: var(--ra-canvas-2);
	}

	header {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
	}

	.label {
		font-size: 12px;
		letter-spacing: 0.08em;
		color: var(--ra-ink-lo);
		text-transform: uppercase;
	}

	.balance {
		font-family: var(--ra-font-mono);
		font-size: 13px;
		color: var(--ra-dust-bright);
	}

	.piprow {
		display: flex;
		gap: 12px;
	}

	.pip {
		width: 18px;
		height: 18px;
		color: var(--ra-dust-dim);
	}

	.pip svg {
		width: 100%;
		height: 100%;
		fill: currentColor;
	}

	.pip.lit {
		border-radius: 50%;
		color: var(--ra-dust);
		box-shadow: var(--ra-dust-glow);
	}

	.pip.pop {
		animation: pip-pop 0.6s cubic-bezier(0.3, 1.6, 0.6, 1);
	}

	@keyframes pip-pop {
		40% {
			transform: scale(1.45);
		}
	}

	.buffed {
		margin: 0;
		font-family: var(--ra-font-mono);
		font-size: 12px;
		color: var(--ra-ink-hi);
	}

	.buy {
		display: flex;
		align-items: center;
		gap: 8px;
	}

	.buy :global(.ra-btn) {
		flex: 1;
	}

	.price {
		font-family: var(--ra-font-mono);
		font-size: 12px;
		color: var(--ra-ink-lo);
		white-space: nowrap;
	}

	.price b {
		color: var(--ra-dust-bright);
	}

	/* Reduced motion: the new pip still lights, it just doesn't pop. */
	@media (prefers-reduced-motion: reduce) {
		.pip.pop {
			animation: none;
		}
	}
</style>
