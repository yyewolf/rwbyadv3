<script lang="ts" module>
	/** What covers the scene while there is no fight to show. */
	export type Notice = { title: string; body: string; back?: boolean };
</script>

<script lang="ts">
	import LeaveButton from './LeaveButton.svelte';

	let { notice, leave, onleave }: { notice: Notice; leave: string; onleave: () => void } = $props();
</script>

<div class="overlay">
	<div class="box">
		<h2>{notice.title}</h2>
		{#if notice.body}<p>{notice.body}</p>{/if}
		{#if notice.back}
			<LeaveButton label={leave} onclick={onleave} />
		{/if}
	</div>
</div>

<style>
	.overlay {
		position: fixed;
		inset: 0;
		z-index: 20;
		display: grid;
		place-items: center;
		padding: 16px;
	}

	.box {
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
		max-width: 420px;
	}

	h2 {
		margin: 0 0 6px;
		font-size: 30px;
	}

	p {
		margin: 0;
		color: var(--ra-ink-lo);
		line-height: 1.5;
	}
</style>
