<script lang="ts">
	import { createEventDispatcher } from 'svelte';
	import { Panel, Button } from '@rwby/design-core';

	export let filters = {
		minPrice: '',
		maxPrice: '',
		sortBy: 'ending_soon' // Default sort by ending soon
	};

	const dispatch = createEventDispatcher();

	// Sorting options
	const sortOptions = [
		{ value: 'ending_soon', label: 'Ending Soon' },
		{ value: 'newest', label: 'Newest First' },
		{ value: 'price_low', label: 'Price: Low to High' },
		{ value: 'price_high', label: 'Price: High to Low' },
		{ value: 'bids', label: 'Most Bids' }
	];

	function updateFilters() {
		dispatch('filter', filters);
	}

	function clearFilters() {
		filters = {
			minPrice: '',
			maxPrice: '',
			sortBy: 'ending_soon'
		};
		dispatch('filter', filters);
	}
</script>

<Panel variant="stone">
	<h3 class="font-display text-ink-hi text-lg font-semibold">Filter &amp; Sort</h3>

	<div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-3">
		<!-- Price Range -->
		<div class="flex flex-col">
			<label
				for="min-price"
				class="font-display text-ink-lo mb-1.5 text-xs font-semibold tracking-wider uppercase"
			>
				Min Price
			</label>
			<input
				type="number"
				id="min-price"
				bind:value={filters.minPrice}
				onchange={updateFilters}
				placeholder="0"
				min="0"
				class="bg-surface text-ink placeholder:text-ink-faint border-line focus:border-torch w-full rounded-[var(--ra-radius-md)] border px-3 py-2 text-sm transition-colors duration-150 ease-[var(--ra-ease-out)] focus:outline-none"
			/>
		</div>

		<div class="flex flex-col">
			<label
				for="max-price"
				class="font-display text-ink-lo mb-1.5 text-xs font-semibold tracking-wider uppercase"
			>
				Max Price
			</label>
			<input
				type="number"
				id="max-price"
				bind:value={filters.maxPrice}
				onchange={updateFilters}
				placeholder="No limit"
				min="0"
				class="bg-surface text-ink placeholder:text-ink-faint border-line focus:border-torch w-full rounded-[var(--ra-radius-md)] border px-3 py-2 text-sm transition-colors duration-150 ease-[var(--ra-ease-out)] focus:outline-none"
			/>
		</div>

		<!-- Sort Options -->
		<div class="flex flex-col">
			<label
				for="sort-by"
				class="font-display text-ink-lo mb-1.5 text-xs font-semibold tracking-wider uppercase"
			>
				Sort By
			</label>
			<select
				id="sort-by"
				bind:value={filters.sortBy}
				onchange={updateFilters}
				class="bg-surface text-ink border-line focus:border-torch w-full rounded-[var(--ra-radius-md)] border px-3 py-2 text-sm transition-colors duration-150 ease-[var(--ra-ease-out)] focus:outline-none"
			>
				{#each sortOptions as option (option.value)}
					<option value={option.value}>{option.label}</option>
				{/each}
			</select>
		</div>
	</div>

	<!-- Action Buttons -->
	<div class="mt-4 flex justify-end">
		<Button variant="ghost" size="sm" onclick={clearFilters}>Clear Filters</Button>
	</div>
</Panel>
