<script lang="ts">
	import type { Coach } from './coach.svelte';

	let { coach }: { coach: Coach } = $props();
</script>

{#if coach.current}
	<div class="coach" role="status" aria-live="polite">
		<div class="n">Tutorial {coach.at + 1}/{coach.list.length}</div>
		<p>{coach.current.text}</p>
		<div class="row">
			{#if coach.current.act === 'semblance'}
				<button type="button" onclick={() => coach.finish()}>Got it</button>
			{:else}
				<button type="button" class="ghost" onclick={() => coach.next()}>Next</button>
			{/if}
			<button type="button" class="ghost" onclick={() => coach.finish()}>Skip</button>
		</div>
	</div>
{/if}

<style>
	.coach {
		position: absolute;
		top: 38%;
		right: max(12px, env(safe-area-inset-right));
		width: min(260px, 40vw);
		padding: 10px 12px;
		background: color-mix(in srgb, var(--ra-canvas-1) 90%, transparent);
		border: 2px solid var(--ra-torch-dim);
		border-radius: var(--ra-radius-md);
		pointer-events: auto;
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
	/* On a phone the right side belongs to the thumb: the card goes top-centre,
	   under the boss bar. */
	@media (max-height: 520px), (pointer: coarse) {
		.coach {
			top: calc(var(--hud-top, 6px) + 36px);
			right: auto;
			left: 50%;
			transform: translateX(-50%);
			width: min(320px, 46vw);
			font-size: 12px;
			padding: 6px 10px;
		}
	}
</style>
