<script lang="ts">
	import { onMount } from 'svelte';
	import Chart from '#lib/admin/Chart.svelte';
	import {
		economySeries,
		getEconomy,
		ranges,
		type ChartSeries,
		type Economy,
		type Range
	} from '#lib/admin/api.js';

	let data = $state<Economy | null>(null);
	let range = $state<Range>('30d');
	let error = $state<string | null>(null);

	// The in-flight load's sequence number: only the newest click may apply
	// its answer, so fast range switches never race.
	let requestSeq = 0;

	async function load(r: Range) {
		range = r;
		const seq = ++requestSeq;
		error = null;
		const res = await getEconomy(r);
		if (seq !== requestSeq) return;
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			// The old charts stay visible under the error until a retry lands.
			error = res.error?.message ?? 'Could not load the economy.';
		}
	}

	onMount(() => load('30d'));

	// The stacked bars: every source its own color, its in bar above zero and
	// its out bar below, on the day axis the flows carry.
	const liensFlows = $derived(data ? economySeries(data.flows) : { labels: [], series: [] });
	const dustFlows = $derived(data ? economySeries(data.dustFlows) : { labels: [], series: [] });

	// Dust's scale is two orders below liens', so it plots on its own right
	// axis instead of flattening onto the liens floor.
	const supplySeries = $derived<ChartSeries[]>(
		data
			? [
					{ label: 'Liens', data: data.supply.map((p) => p.liens) },
					{ label: 'Dust', data: data.supply.map((p) => p.dust), axis: 'right' }
				]
			: []
	);

	const percentileSeries = $derived<ChartSeries[]>(
		data
			? [
					{ label: 'p50', data: data.percentiles.map((p) => p.p50) },
					{ label: 'p90', data: data.percentiles.map((p) => p.p90) },
					{ label: 'p99', data: data.percentiles.map((p) => p.p99) }
				]
			: []
	);
</script>

{#snippet lineCard(title: string, subtitle: string, labels: string[], chartSeries: ChartSeries[])}
	<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">{title}</h2>
		<p class="text-ink-faint mb-3 text-xs">{subtitle}</p>
		<Chart type="line" {labels} series={chartSeries} height={240} />
	</section>
{/snippet}

{#snippet flowCard(
	title: string,
	subtitle: string,
	flows: { labels: string[]; series: ChartSeries[] }
)}
	<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">{title}</h2>
		<p class="text-ink-faint mb-3 text-xs">{subtitle}</p>
		{#if flows.labels.length === 0}
			<p class="text-ink-faint py-10 text-center text-xs">No flows recorded in this range yet.</p>
		{:else}
			<Chart type="bar" labels={flows.labels} series={flows.series} height={280} />
		{/if}
	</section>
{/snippet}

<header class="mb-4 flex flex-wrap items-center justify-between gap-3">
	<div>
		<h1 class="font-display text-ink-hi text-xl font-bold">Economy</h1>
		<p class="text-ink-faint text-sm">Supply, faucets and sinks, and who holds what.</p>
	</div>
	<div class="flex gap-1" role="group" aria-label="Range">
		{#each ranges as r (r)}
			<button
				type="button"
				onclick={() => load(r)}
				aria-pressed={range === r}
				class="font-display rounded-[var(--ra-radius-md)] border px-3 py-1.5 text-xs font-semibold tracking-wider uppercase transition duration-150 ease-[var(--ra-ease-out)] {range ===
				r
					? 'border-torch text-torch-bright bg-[color-mix(in_oklab,var(--ra-torch)_14%,transparent)]'
					: 'border-line text-ink-lo hover:text-ink-hi'}"
			>
				{r}
			</button>
		{/each}
	</div>
</header>

{#if error}
	<p class="text-danger text-sm" role="alert">{error}</p>
{/if}

{#if data}
	<div class="grid gap-4 xl:grid-cols-2">
		{@render lineCard(
			'Supply',
			'Liens and Dust in circulation',
			data.supply.map((p) => p.day),
			supplySeries
		)}
		{@render lineCard(
			'Balance percentiles',
			'p50, p90 and p99 player balance, in liens',
			data.percentiles.map((p) => p.day),
			percentileSeries
		)}
		{@render flowCard(
			'Liens in / out by source',
			'Faucets above zero, sinks below, per source and day',
			liensFlows
		)}
		{@render flowCard(
			'Dust in / out by source',
			'Faucets above zero, sinks below, per source and day',
			dustFlows
		)}
	</div>
{:else if !error}
	<p class="text-ink-lo text-sm">Loading…</p>
{/if}
