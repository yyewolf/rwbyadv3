<script lang="ts">
	let { label, onclick }: { label: string; onclick: () => void } = $props();
</script>

<button type="button" {onclick}>{label}</button>

<style>
	button {
		margin-top: 12px;
		font: inherit;
		font-size: 15px;
		padding: 8px 22px;
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-1);
		color: var(--ra-ink-hi);
		cursor: pointer;
		/* the HUD swallows pointers; the Back button must take them */
		pointer-events: auto;
	}
	button:hover {
		border-color: var(--ra-torch);
	}
</style>
