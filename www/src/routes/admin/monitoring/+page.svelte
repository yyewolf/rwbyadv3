<script lang="ts">
	import { onMount } from 'svelte';
	import Chart from '#lib/admin/Chart.svelte';
	import { fmtCompact, getOverview, type ChartSeries, type Overview } from '#lib/admin/api.js';

	let data = $state<Overview | null>(null);
	let error = $state<string | null>(null);

	onMount(async () => {
		const res = await getOverview();
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			error = res.error?.message ?? 'Could not load the overview.';
		}
	});

	type Tile = { label: string; value: string; note?: string; warn?: boolean };

	// The headline row: today's live numbers, the recon mismatch wearing its
	// drift as a note and red when anything mismatches.
	const tiles = $derived<Tile[]>(
		data
			? [
					{ label: 'Players', value: fmtCompact.format(data.headline.players) },
					{ label: 'Active today', value: fmtCompact.format(data.headline.activeToday) },
					{ label: 'New today', value: fmtCompact.format(data.headline.newToday) },
					{ label: 'Supply · liens', value: fmtCompact.format(data.headline.supplyLiens) },
					{ label: 'Supply · dust', value: fmtCompact.format(data.headline.supplyDust) },
					{ label: 'Cards alive', value: fmtCompact.format(data.headline.cardsAlive) },
					{
						label: 'Recon mismatched',
						value: fmtCompact.format(data.headline.reconMismatched),
						note: `drift ${fmtCompact.format(data.headline.reconDriftLiens)} liens · ${fmtCompact.format(data.headline.reconDriftDust)} dust`,
						warn: data.headline.reconMismatched > 0
					}
				]
			: []
	);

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

	const netFlowSeries = $derived<ChartSeries[]>(
		data
			? [
					{ label: 'Liens', data: data.netFlow.map((p) => p.liens) },
					{ label: 'Dust', data: data.netFlow.map((p) => p.dust), axis: 'right' }
				]
			: []
	);

	const activeSeries = $derived<ChartSeries[]>(
		data ? [{ label: 'Active players', data: data.activePlayers.map((p) => p.count) }] : []
	);

	const newSeries = $derived<ChartSeries[]>(
		data ? [{ label: 'New players', data: data.newPlayers.map((p) => p.count) }] : []
	);
</script>

{#snippet card(title: string, subtitle: string, labels: string[], chartSeries: ChartSeries[])}
	<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">{title}</h2>
		<p class="text-ink-faint mb-3 text-xs">{subtitle}</p>
		<Chart type="line" {labels} series={chartSeries} height={240} />
	</section>
{/snippet}

<header class="mb-4">
	<h1 class="font-display text-ink-hi text-xl font-bold">Overview</h1>
	<p class="text-ink-faint text-sm">The game at a glance, today included live.</p>
</header>

{#if error}
	<p class="text-danger text-sm">{error}</p>
{:else if !data}
	<p class="text-ink-lo text-sm">Loading…</p>
{:else}
	<div class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-7">
		{#each tiles as tile (tile.label)}
			<div class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4">
				<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
					{tile.label}
				</div>
				<div
					class="mt-1 font-mono text-lg font-semibold tabular-nums {tile.warn
						? 'text-danger'
						: 'text-ink-hi'}"
				>
					{tile.value}
				</div>
				{#if tile.note}
					<div class="text-ink-faint mt-0.5 text-xs">{tile.note}</div>
				{/if}
			</div>
		{/each}
	</div>

	<div class="mt-4 grid gap-4 xl:grid-cols-2">
		{@render card(
			'Supply',
			'Liens and Dust in circulation, last 30 days',
			data.supply.map((p) => p.day),
			supplySeries
		)}
		{@render card(
			'Net flow',
			'Faucets minus sinks per day, sinks already negative',
			data.netFlow.map((p) => p.day),
			netFlowSeries
		)}
		{@render card(
			'Active players',
			'Players who did anything, last 30 days',
			data.activePlayers.map((p) => p.day),
			activeSeries
		)}
		{@render card(
			'New players',
			'Players who joined, last 30 days',
			data.newPlayers.map((p) => p.day),
			newSeries
		)}
	</div>
{/if}
