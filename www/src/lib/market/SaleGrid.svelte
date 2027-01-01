<script lang="ts" generics="T extends { id: string }, S">
	import type { Snippet } from 'svelte';
	import type { Attachment } from 'svelte/attachments';
	import type { PagedSearch } from './paged.svelte.js';

	// Every sale a search found, reading the next page as its end nears.

	let {
		id,
		sales,
		noun,
		card
	}: { id: string; sales: PagedSearch<T, S>; noun: string; card: Snippet<[T]> } = $props();

	const loadsMore: Attachment = (node) => {
		const observer = new IntersectionObserver(
			([entry]) => {
				if (entry.isIntersecting) sales.more();
			},
			{ rootMargin: '200px' }
		);
		observer.observe(node);
		return () => observer.disconnect();
	};
</script>

<div {id} class="grid grid-cols-1 gap-6 p-4 sm:grid-cols-2 xl:grid-cols-4">
	{#each sales.items as sale (sale.id)}
		<div class="h-full">{@render card(sale)}</div>
	{/each}

	{#if sales.error}
		<p class="text-danger col-span-full py-8 text-center" role="alert">{sales.error}</p>
	{:else if sales.hasNext || sales.loading}
		<!-- Rebuilt with each page: an observer reports a change, and the end may
		     still be in view once a short page is in. -->
		{#key sales.items}
			<div class="col-span-full flex justify-center py-4" {@attach loadsMore}>
				<div
					class="border-torch inline-block h-8 w-8 animate-spin rounded-full border-4 border-r-transparent motion-reduce:animate-[spin_1.5s_linear_infinite]"
					role="status"
				>
					<span class="sr-only">Loading...</span>
				</div>
			</div>
		{/key}
	{:else}
		<p class="text-ink-faint col-span-full py-8 text-center">
			{sales.items.length === 0 ? `No ${noun} found` : `No more ${noun}`}
		</p>
	{/if}
</div>
