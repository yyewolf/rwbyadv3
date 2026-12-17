<script lang="ts">
	import { onMount } from 'svelte';
	import { tierName } from '@rwby/design-core';
	import Chart from '#lib/admin/Chart.svelte';
	import {
		fmtCompact,
		getCards,
		ranges,
		type Cards,
		type ChartSeries,
		type Range
	} from '#lib/admin/api.js';

	let data = $state<Cards | null>(null);
	let range = $state<Range>('30d');
	let error = $state<string | null>(null);

	let requestSeq = 0;

	async function load(r: Range) {
		range = r;
		const seq = ++requestSeq;
		error = null;
		const res = await getCards(r);
		if (seq !== requestSeq) return;
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			error = res.error?.message ?? 'Could not load the cards data.';
		}
	}

	onMount(() => load('30d'));

	// The created series: one dataset per rarity, stacked, the rarity text
	// ("0"–"5") wearing its readable name. Colors fall to the chart's
	// position palette — rarity is not a ledger source, so it takes no key.
	const created = $derived.by(() => {
		if (!data) return { labels: [], series: [] as ChartSeries[] };
		const days = [...new Set(data.created.map((r) => r.day))].sort();
		const rarities = [...new Set(data.created.map((r) => r.rarity))].sort(
			(a, b) => Number(a) - Number(b)
		);
		const series = rarities.map((rarity) => ({
			label: tierName(Number(rarity)),
			data: days.map(
				(day) => data?.created.find((r) => r.day === day && r.rarity === rarity)?.count ?? 0
			),
			stack: 'created'
		}));
		return { labels: days, series };
	});

	// The boxes series: one dataset per box type, stacked.
	const boxes = $derived.by(() => {
		if (!data) return { labels: [], series: [] as ChartSeries[] };
		const days = [...new Set(data.boxes.map((b) => b.day))].sort();
		const types = [...new Set(data.boxes.map((b) => b.boxType))].sort();
		const series = types.map((type) => ({
			label: type,
			data: days.map(
				(day) => data?.boxes.find((b) => b.day === day && b.boxType === type)?.count ?? 0
			),
			stack: 'boxes'
		}));
		return { labels: days, series };
	});
</script>

{#snippet stackedCard(
	title: string,
	subtitle: string,
	chart: { labels: string[]; series: ChartSeries[] },
	emptyText: string
)}
	<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">{title}</h2>
		<p class="text-ink-faint mb-3 text-xs">{subtitle}</p>
		{#if chart.labels.length === 0}
			<p class="text-ink-faint py-10 text-center text-xs">{emptyText}</p>
		{:else}
			<Chart type="bar" labels={chart.labels} series={chart.series} height={260} />
		{/if}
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
		<h1 class="font-display text-ink-hi text-xl font-bold">Cards</h1>
		<p class="text-ink-faint text-sm">
			What the boxes rolled, what is alive, and the upgrade grind.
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
	<div class="grid gap-3 sm:grid-cols-3">
		{@render tile(
			'Upgrade spend',
			fmtCompact.format(data.upgrade.spent),
			'liens the sessions spent'
		)}
		{@render tile(
			'Upgrade banks',
			fmtCompact.format(data.upgrade.banks),
			'sessions the card kept the EV'
		)}
		{@render tile(
			'Upgrade misses',
			fmtCompact.format(data.upgrade.misses),
			'sessions the EV was lost'
		)}
	</div>

	<div class="mt-4 grid gap-4 xl:grid-cols-2">
		{@render stackedCard(
			'Cards created',
			'Per rarity and day',
			created,
			'No cards created in this range yet.'
		)}
		{@render stackedCard(
			'Boxes opened',
			'Per box type and day',
			boxes,
			'No boxes opened in this range yet.'
		)}
	</div>

	<section class="ra-panel-stone mt-4 min-w-0 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Cards alive</h2>
		<p class="text-ink-faint mb-3 text-xs">
			Today's snapshot of every card in circulation, per rarity.
		</p>
		{#if data.alive.length === 0}
			<p class="text-ink-faint py-6 text-center text-xs">No cards alive.</p>
		{:else}
			<div class="flex flex-wrap gap-3">
				{#each data.alive as c (c.rarity)}
					<div class="border-line rounded-[var(--ra-radius-md)] border px-3 py-2">
						<div class="text-ink text-xs">{tierName(Number(c.rarity))}</div>
						<div class="text-ink-hi font-mono text-sm font-semibold tabular-nums">
							{fmtCompact.format(c.count)}
						</div>
					</div>
				{/each}
			</div>
		{/if}
	</section>
{:else if !error}
	<p class="text-ink-lo text-sm">Loading…</p>
{/if}
