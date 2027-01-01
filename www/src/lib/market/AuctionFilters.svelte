<script lang="ts">
	import { Button, Input, Panel, Select } from '@rwby/design-core';
	import type { AuctionFilters, AuctionSort } from './api.js';

	let { filters = $bindable() }: { filters: AuctionFilters } = $props();

	const SORTS: { value: AuctionSort; label: string }[] = [
		{ value: 'ending_soon', label: 'Ending Soon' },
		{ value: 'newest', label: 'Newest First' },
		{ value: 'price_low', label: 'Price: Low to High' },
		{ value: 'price_high', label: 'Price: High to Low' },
		{ value: 'bids', label: 'Most Bids' }
	];

	let minPrice = $state('');
	let maxPrice = $state('');
	let sort = $state<string>('ending_soon');

	/** A price field's whole Liens, null when it sets no limit. */
	function price(text: string): number | null {
		const liens = Math.floor(Number(text));
		return liens > 0 ? liens : null;
	}

	function apply() {
		filters = {
			minPrice: price(minPrice),
			maxPrice: price(maxPrice),
			sort: sort as AuctionSort
		};
	}

	function clear() {
		minPrice = '';
		maxPrice = '';
		sort = 'ending_soon';
		apply();
	}
</script>

<Panel>
	<h2 class="font-display text-ink-hi text-lg font-semibold">Filter &amp; Sort</h2>

	<!-- The fields' change events bubble here: a price applies once typed, not at
	     each key. -->
	<form
		onchange={apply}
		onsubmit={(event) => {
			event.preventDefault();
			apply();
		}}
	>
		<div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-3">
			<Input
				id="min-price"
				label="Min Price"
				type="number"
				inputmode="numeric"
				placeholder="0"
				bind:value={minPrice}
			/>
			<Input
				id="max-price"
				label="Max Price"
				type="number"
				inputmode="numeric"
				placeholder="No limit"
				bind:value={maxPrice}
			/>
			<Select id="sort-by" label="Sort By" options={SORTS} bind:value={sort} />
		</div>
		<div class="mt-4 flex justify-end">
			<Button variant="ghost" size="sm" onclick={clear}>Clear Filters</Button>
		</div>
	</form>
</Panel>
