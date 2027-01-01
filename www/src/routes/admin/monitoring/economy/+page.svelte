<script lang="ts">
	import { onMount } from 'svelte';
	import Chart from '#lib/admin/Chart.svelte';
	import { economySeries, getEconomy, type ChartSeries } from '#lib/admin/api.js';
	import RangePicker from '#lib/admin/RangePicker.svelte';
	import { RangeStats } from '#lib/admin/rangeStats.svelte.js';

	const stats = new RangeStats(getEconomy, 'Could not load the economy.');
	const data = $derived(stats.data);

	onMount(() => stats.load());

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
	<RangePicker range={stats.range} onpick={stats.load} />
</header>

{#if stats.error}
	<p class="text-danger text-sm" role="alert">{stats.error}</p>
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
{:else if !stats.error}
	<p class="text-ink-lo text-sm">Loading…</p>
{/if}
