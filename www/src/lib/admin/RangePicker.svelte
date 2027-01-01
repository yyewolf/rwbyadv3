<script lang="ts">
	import { ranges, type Range } from './api.js';

	let { range, onpick }: { range: Range; onpick: (range: Range) => void } = $props();
</script>

<div class="flex gap-1" role="group" aria-label="Range">
	{#each ranges as r (r)}
		<button
			type="button"
			onclick={() => onpick(r)}
			aria-pressed={range === r}
			class={[
				'font-display rounded-[var(--ra-radius-md)] border px-3 py-1.5 text-xs font-semibold tracking-wider uppercase transition duration-150 ease-[var(--ra-ease-out)]',
				range === r
					? 'border-torch text-torch-bright bg-[color-mix(in_oklab,var(--ra-torch)_14%,transparent)]'
					: 'border-line text-ink-lo hover:text-ink-hi'
			]}
		>
			{r}
		</button>
	{/each}
</div>
