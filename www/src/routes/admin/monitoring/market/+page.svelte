<script lang="ts">
	import { onMount } from 'svelte';
	import Chart from '#lib/admin/Chart.svelte';
	import {
		fmtCompact,
		getMarket,
		ranges,
		type ChartSeries,
		type Market,
		type Range
	} from '#lib/admin/api.js';

	let data = $state<Market | null>(null);
	let range = $state<Range>('30d');
	let error = $state<string | null>(null);

	let requestSeq = 0;

	async function load(r: Range) {
		range = r;
		const seq = ++requestSeq;
		error = null;
		const res = await getMarket(r);
		if (seq !== requestSeq) return;
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			error = res.error?.message ?? 'Could not load the market.';
		}
	}

	onMount(() => load('30d'));

	const salesSeries = $derived<ChartSeries[]>(
		data ? [{ label: 'Sales', data: data.sales.map((p) => p.count) }] : []
	);
	const volumeSeries = $derived<ChartSeries[]>(
		data ? [{ label: 'Volume', data: data.sales.map((p) => p.volume) }] : []
	);
</script>

{#snippet lineCard(title: string, subtitle: string, labels: string[], chartSeries: ChartSeries[])}
	<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">{title}</h2>
		<p class="text-ink-faint mb-3 text-xs">{subtitle}</p>
		<Chart type="line" {labels} series={chartSeries} height={240} />
	</section>
{/snippet}

{#snippet tile(label: string, value: string, note = '')}
	<div class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4">
		<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
			{label}
		</div>
		<div class="text-ink-hi mt-1 font-mono text-lg font-semibold tabular-nums">{value}</div>
		{#if note}
			<div class="text-ink-faint mt-0.5 text-xs">{note}</div>
		{/if}
	</div>
{/snippet}

<header class="mb-4 flex flex-wrap items-center justify-between gap-3">
	<div>
		<h1 class="font-display text-ink-hi text-xl font-bold">Market</h1>
		<p class="text-ink-faint text-sm">
			Sales through the market, prices, and what is up right now.
		</p>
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
	<div class="grid gap-3 sm:grid-cols-2">
		{@render tile('Open listings', fmtCompact.format(data.open.listings), 'for sale right now')}
		{@render tile('Running auctions', fmtCompact.format(data.open.auctions), 'bidding right now')}
	</div>

	<div class="mt-4 grid gap-4 xl:grid-cols-2">
		{@render lineCard(
			'Sales per day',
			'How many card sales went through',
			data.sales.map((p) => p.day),
			salesSeries
		)}
		{@render lineCard(
			'Volume per day',
			'What the sales sold for, in liens',
			data.sales.map((p) => p.day),
			volumeSeries
		)}
	</div>

	<section class="ra-panel-stone mt-4 min-w-0 overflow-x-auto rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Median prices</h2>
		<p class="text-ink-faint mb-3 text-xs">
			Per card type over the range, most volume first — the valuation the alt score and the player
			drill-down reuse.
		</p>
		{#if data.medians.length === 0}
			<p class="text-ink-faint py-10 text-center text-xs">No sales recorded in this range yet.</p>
		{:else}
			<table class="w-full text-left text-sm">
				<thead>
					<tr
						class="text-ink-faint font-display text-[11px] font-semibold tracking-wider uppercase"
					>
						<th class="px-2 py-2 font-semibold">Card type</th>
						<th class="px-2 py-2 font-semibold">Sales</th>
						<th class="px-2 py-2 font-semibold">Volume</th>
						<th class="px-2 py-2 font-semibold">Median</th>
					</tr>
				</thead>
				<tbody>
					{#each data.medians as m (m.cardType)}
						<tr class="border-line border-t">
							<td class="text-ink px-2 py-2">{m.name || m.cardType}</td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">
								{fmtCompact.format(m.sales)}
							</td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">
								{fmtCompact.format(m.volume)}
							</td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">
								{fmtCompact.format(m.median)}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</section>
{:else if !error}
	<p class="text-ink-lo text-sm">Loading…</p>
{/if}
