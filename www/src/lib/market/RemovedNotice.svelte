<script lang="ts">
	import { fade } from 'svelte/transition';

	// Covers a sale that ended while it was on screen. Its parent is relative.

	let { noun }: { noun: 'Listing' | 'Auction' } = $props();
</script>

<div
	class="bg-canvas-0/70 absolute inset-0 z-10 flex items-center justify-center p-3"
	role="status"
	transition:fade={{ duration: 200 }}
>
	<div class="border-line bg-canvas-0 rounded-[var(--ra-radius-lg)] border px-4 py-3 text-center">
		<p class="font-display text-ink-hi text-lg font-bold">{noun} removed</p>
		<p class="text-ink mt-1 text-sm">This {noun.toLowerCase()} is no longer available</p>
	</div>
</div>
