<script lang="ts" generics="T extends { id: string }">
	import type { Snippet } from 'svelte';
	import { Panel, Skeleton } from '@rwby/design-core';

	// The newest sales in a row that scrolls sideways on phones. Empty places
	// keep a row of five.

	let { sales, error, card }: { sales: T[] | null; error: string | null; card: Snippet<[T]> } =
		$props();

	const PLACES = 5;
</script>

{#if sales}
	<div class="overflow-x-auto pb-4">
		<div class="flex min-w-min gap-6 md:grid md:grid-cols-3 lg:grid-cols-5">
			{#each sales as sale, i (sale.id)}
				<div class="featured h-full w-56 flex-shrink-0 md:w-auto" style:--i={i}>
					{@render card(sale)}
				</div>
			{/each}
			{#each { length: PLACES - sales.length }, i (i)}
				<div class="w-56 flex-shrink-0 md:w-auto">
					<Panel><Skeleton variant="card" /></Panel>
				</div>
			{/each}
		</div>
	</div>
{:else if error}
	<p
		class="border-danger/40 text-ink rounded-[var(--ra-radius-md)] border bg-[color-mix(in_oklab,var(--ra-danger)_12%,transparent)] p-4 text-sm"
		role="alert"
	>
		{error}
	</p>
{:else}
	<div class="flex justify-center py-12" role="status">
		<div
			class="border-torch inline-block h-12 w-12 animate-spin rounded-full border-4 border-r-transparent motion-reduce:animate-[spin_1.5s_linear_infinite]"
		></div>
		<span class="sr-only">Loading...</span>
	</div>
{/if}

<style>
	@media (prefers-reduced-motion: no-preference) {
		.featured {
			animation: rise 400ms var(--ra-ease-out) backwards;
			animation-delay: calc(var(--i) * 60ms);
		}
	}

	@keyframes rise {
		from {
			opacity: 0;
			transform: translateY(20px);
		}
	}
</style>
