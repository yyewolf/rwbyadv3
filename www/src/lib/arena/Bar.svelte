<script lang="ts">
	import { hpFrac } from './fight.svelte';

	// A health or aura bar. The parent sizes and colors it through --bar-height,
	// --bar-border and --bar-fill.

	let {
		value,
		max,
		trail = false,
		pulse = false
	}: {
		value: number;
		max: number;
		/** A pale bar lags behind the fill, showing what the last hit took. */
		trail?: boolean;
		pulse?: boolean;
	} = $props();

	const scale = $derived(`scaleX(${hpFrac(value, max)})`);
</script>

<div class="bar">
	{#if trail}<b style:transform={scale}></b>{/if}
	<i class={{ pulse }} style:transform={scale}></i>
</div>

<style>
	.bar {
		height: var(--bar-height, 14px);
		background: var(--ra-canvas-1);
		border: var(--bar-border, 2px) solid var(--ra-team-black);
		border-radius: 4px;
		overflow: hidden;
		position: relative;
	}
	i,
	b {
		position: absolute;
		inset: 0;
		transform-origin: left;
	}
	i {
		background: var(--bar-fill, var(--ra-danger));
		transition: transform 0.12s linear;
	}
	b {
		background: color-mix(in srgb, var(--ra-ink-hi) 53%, transparent);
		transition: transform 0.6s ease-out 0.15s;
	}
	.pulse {
		animation: pulse 0.5s infinite alternate;
	}
	@keyframes pulse {
		to {
			filter: brightness(1.4);
		}
	}
</style>
