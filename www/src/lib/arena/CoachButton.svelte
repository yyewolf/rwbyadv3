<script lang="ts">
	import type { Coach } from './coach.svelte';

	let { coach }: { coach: Coach } = $props();
</script>

<!-- Sits beside the mute button and matches it. -->
<button
	type="button"
	class="help"
	aria-label="Show the tutorial"
	title="Show the tutorial"
	onclick={(e) => {
		coach.replay();
		// Space must keep rolling, not press this button again
		(e.currentTarget as HTMLButtonElement).blur();
	}}
>
	?
</button>

<style>
	.help {
		display: inline-grid;
		place-items: center;
		width: 2.25rem;
		height: 2.25rem;
		padding: 0;
		border-radius: var(--ra-radius-md);
		border: 1px solid var(--ra-line);
		background: var(--ra-canvas-3);
		color: var(--ra-torch);
		font: inherit;
		font-size: 1.1rem;
		font-weight: 700;
		cursor: pointer;
		pointer-events: auto;
	}
	.help:hover {
		border-color: var(--ra-torch-dim);
	}
	.help:focus-visible {
		outline: 2px solid var(--ra-torch);
		outline-offset: 2px;
	}
</style>
