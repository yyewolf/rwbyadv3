<script lang="ts">
	// The Forge tutorial overlay: one step at a time over the stage, with dots
	// and Next / Skip. First open shows it; the header's ? replays it from step
	// 1. The layer never grabs clicks outside its card, so Back stays live.
	import { forgeSteps, markSeen, seen } from './coach';

	let { onDone }: { onDone: () => void } = $props();

	const steps = forgeSteps();
	let at = $state(seen() ? -1 : 0);

	const current = $derived(at >= 0 ? (steps[at] ?? null) : null);

	function next(): void {
		if (at + 1 >= steps.length) finish();
		else at++;
	}

	function finish(): void {
		at = -1;
		markSeen();
		onDone();
	}
</script>

{#if current}
	<div class="layer">
		<div class="coach" role="status" aria-live="polite">
			<div class="n">Tutorial {at + 1}/{steps.length}</div>
			<p>{current}</p>
			<div class="dots" aria-hidden="true">
				{#each steps as _, i (i)}
					<span class="dot" class:on={i === at}></span>
				{/each}
			</div>
			<div class="row">
				<button type="button" onclick={() => next()}>Next</button>
				<button type="button" class="ghost" onclick={() => finish()}>Skip</button>
			</div>
		</div>
	</div>
{/if}

<style>
	/* Covers the stage, nothing else: pointer events only on the card. */
	.layer {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		pointer-events: none;
		z-index: 3;
	}
	.coach {
		pointer-events: auto;
		width: min(300px, 88vw);
		padding: 10px 12px;
		background: color-mix(in srgb, var(--ra-canvas-1) 90%, transparent);
		border: 2px solid var(--ra-torch-dim);
		border-radius: var(--ra-radius-md);
		box-shadow: 0 0 24px var(--ra-canvas-0);
		font-size: 14px;
		line-height: 1.35;
	}
	.n {
		font-size: 11px;
		color: var(--ra-torch);
		text-transform: uppercase;
		letter-spacing: 0.06em;
	}
	p {
		margin: 4px 0 8px;
		color: var(--ra-ink-hi);
	}
	.dots {
		display: flex;
		gap: 6px;
		margin-bottom: 8px;
	}
	.dot {
		width: 6px;
		height: 6px;
		border-radius: 50%;
		background: var(--ra-canvas-4);
	}
	.dot.on {
		background: var(--ra-torch);
	}
	.row {
		display: flex;
		gap: 6px;
		justify-content: flex-end;
	}
	button {
		font: inherit;
		font-size: 12px;
		padding: 4px 12px;
		border-radius: var(--ra-radius-sm);
		border: 1px solid var(--ra-torch);
		background: var(--ra-canvas-3);
		color: var(--ra-ink-hi);
		cursor: pointer;
	}
	button.ghost {
		border-color: var(--ra-canvas-4);
		color: var(--ra-ink-lo);
	}
	button:focus-visible {
		outline: 2px solid var(--ra-torch);
		outline-offset: 2px;
	}
</style>
