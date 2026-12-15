<script lang="ts">
	import { isMuted, play, setMuted, unlock } from './index';

	let muted = $state(isMuted());

	function toggleSound(): void {
		unlock();
		muted = !muted;
		setMuted(muted);
		if (!muted) play('click');
	}
</script>

<!-- The glyphs are drawn: 🔇 and 🔊 are missing from too many fonts. -->
<button
	type="button"
	class="sound"
	aria-pressed={muted}
	aria-label={muted ? 'Unmute sounds' : 'Mute sounds'}
	title={muted ? 'Unmute sounds' : 'Mute sounds'}
	onclick={toggleSound}
>
	<svg class="icon" viewBox="0 0 16 16" aria-hidden="true">
		{#if muted}
			<path d="M2.5 6v4h2.5L9 13V3L5 6Z" /><path d="m11.5 6 3 4M14.5 6l-3 4" />
		{:else}
			<path d="M2.5 6v4h2.5L9 13V3L5 6Z" /><path
				d="M11.5 5.5a3.5 3.5 0 0 1 0 5M13 3.5a6.3 6.3 0 0 1 0 9"
			/>
		{/if}
	</svg>
</button>

<style>
	.sound {
		display: inline-grid;
		place-items: center;
		width: 2.25rem;
		height: 2.25rem;
		padding: 0;
		border-radius: var(--ra-radius-md);
		border: 1px solid var(--ra-line);
		background: var(--ra-canvas-3);
		color: var(--ra-torch);
		font-size: 1.1rem;
		cursor: pointer;
		transition:
			border-color var(--ra-duration-fast) var(--ra-ease-out),
			color var(--ra-duration-fast) var(--ra-ease-out);
	}
	.sound:hover {
		border-color: var(--ra-torch-dim);
	}
	.sound[aria-pressed='true'] {
		color: var(--ra-ink-lo);
	}
	.sound:focus-visible {
		outline: 2px solid var(--ra-torch);
		outline-offset: 2px;
	}
	.icon {
		display: inline-block;
		width: 1em;
		height: 1em;
		vertical-align: -0.12em;
		fill: none;
		stroke: currentColor;
		stroke-width: 1.6;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	@media (prefers-reduced-motion: reduce) {
		.sound {
			transition: none;
		}
	}
</style>
