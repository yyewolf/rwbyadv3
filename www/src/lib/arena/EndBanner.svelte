<script lang="ts">
	import type { Snippet } from 'svelte';
	import LeaveButton from './LeaveButton.svelte';

	// How a fight ended, over the scene, with what it paid.

	let {
		title,
		text,
		rows,
		leave,
		onleave
	}: {
		title: string;
		text: string;
		/** The table's rows, left out when there is nothing to list. */
		rows?: Snippet;
		/** The way out's label, once there is one. */
		leave?: string;
		onleave: () => void;
	} = $props();
</script>

<div class="banner">
	<h2>{title}</h2>
	<div>{text}</div>
	{#if rows}
		<table>
			<tbody>{@render rows()}</tbody>
		</table>
	{/if}
	{#if leave}
		<LeaveButton label={leave} onclick={onleave} />
	{/if}
</div>

<style>
	.banner {
		position: absolute;
		top: 34%;
		left: 50%;
		transform: translate(-50%, -50%);
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
	}
	h2 {
		margin: 0 0 6px;
		font-size: 34px;
	}
	table {
		margin: 8px auto 0;
		border-collapse: collapse;
		font-size: 14px;
	}
	/* No weight of its own, so the rows style their cells freely. */
	table :global(:where(td)) {
		padding: 2px 10px;
		text-align: left;
	}
	@media (max-height: 520px), (pointer: coarse) {
		.banner {
			top: 40%;
			padding: 8px 14px;
		}
		h2 {
			font-size: 24px;
		}
	}
</style>
