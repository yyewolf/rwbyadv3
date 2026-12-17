<script lang="ts">
	// The frame every Activity menu screen shares: one width, the title at the
	// same place, Back at the same place, content from the top. Moving between
	// Home, Collection, Shop, Missions and Settings keeps the eye where it was.
	import type { Snippet } from 'svelte';
	import { Button } from '@rwby/design-core';
	import './screen.css';

	type Props = {
		title: string;
		/** A line under the title, e.g. Home's selected card. */
		subtitle?: Snippet;
		/** Extra header controls, left of Back. */
		tools?: Snippet;
		/** Shows Back when given. */
		onBack?: () => void;
		children: Snippet;
	};
	let { title, subtitle, tools, onBack, children }: Props = $props();
</script>

<div class="act-screen">
	<header>
		<div class="heading">
			<h2>{title}</h2>
			{#if subtitle}<p>{@render subtitle()}</p>{/if}
		</div>
		{#if tools || onBack}
			<span class="tools">
				{@render tools?.()}
				{#if onBack}<Button variant="ghost" size="sm" onclick={onBack}>Back</Button>{/if}
			</span>
		{/if}
	</header>
	{@render children()}
</div>

<style>
	header {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 12px;
	}
	.heading {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}
	h2 {
		margin: 0;
		font-family: var(--ra-font-display);
		font-size: 24px;
		line-height: 32px;
		letter-spacing: 0.5px;
		color: var(--ra-ink-hi);
	}
	p {
		margin: 0;
		font-size: 15px;
		color: var(--ra-ink-lo);
	}
	.tools {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-shrink: 0;
		min-height: 32px;
	}
</style>
