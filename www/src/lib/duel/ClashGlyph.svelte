<script lang="ts">
	import type { ClashType } from './types';

	/** The suit of a move. Solid shapes, distinct in outline alone: color only confirms them. */
	let { kind }: { kind: ClashType | 'semblance' } = $props();
</script>

<svg class="glyph" viewBox="0 0 24 24" aria-hidden="true">
	{#if kind === 'melee'}
		<!-- A blade, point up. -->
		<path d="M12 1 15.5 6v9h-7V6ZM5 16h14v2.5h-5.2V23h-3.6v-4.5H5Z" />
	{:else if kind === 'ranged'}
		<!-- A sight. -->
		<path
			fill-rule="evenodd"
			d="M10.7 1h2.6v3.1a8 8 0 0 1 6.6 6.6H23v2.6h-3.1a8 8 0 0 1-6.6 6.6V23h-2.6v-3.1a8 8 0 0 1-6.6-6.6H1v-2.6h3.1a8 8 0 0 1 6.6-6.6ZM12 6.7a5.3 5.3 0 1 0 0 10.6 5.3 5.3 0 0 0 0-10.6Zm0 3.1a2.2 2.2 0 1 1 0 4.4 2.2 2.2 0 0 1 0-4.4Z"
		/>
	{:else if kind === 'dash'}
		<path d="M2 3h5.5l6 9-6 9H2l6-9ZM11 3h5.5l6 9-6 9H11l6-9Z" />
	{:else if kind === 'semblance'}
		<path
			d="M12 0c1.2 7.2 4.8 10.8 12 12-7.2 1.2-10.8 4.8-12 12C10.8 16.8 7.2 13.2 0 12 7.2 10.8 10.8 7.2 12 0Z"
		/>
	{:else}
		<!-- Outside the triangle: an empty diamond. -->
		<path fill-rule="evenodd" d="M12 2 22 12 12 22 2 12Zm0 4.200L6.2 12l5.8 5.800L17.8 12Z" />
	{/if}
</svg>

<style>
	.glyph {
		display: inline-block;
		width: 1em;
		height: 1em;
		flex: none;
		vertical-align: -0.12em;
		fill: currentColor;
	}
</style>
