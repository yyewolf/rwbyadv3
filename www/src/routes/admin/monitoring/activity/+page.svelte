<script lang="ts">
	import { onMount } from 'svelte';
	import Chart from '#lib/admin/Chart.svelte';
	import {
		fmtCompact,
		getActivity,
		ranges,
		type Activity,
		type ChartSeries,
		type GameStats,
		type Range
	} from '#lib/admin/api.js';

	let data = $state<Activity | null>(null);
	let range = $state<Range>('30d');
	let error = $state<string | null>(null);

	let requestSeq = 0;

	async function load(r: Range) {
		range = r;
		const seq = ++requestSeq;
		error = null;
		const res = await getActivity(r);
		if (seq !== requestSeq) return;
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			error = res.error?.message ?? 'Could not load the activity.';
		}
	}

	onMount(() => load('30d'));

	const launchesSeries = $derived<ChartSeries[]>(
		data ? [{ label: 'Activity launches', data: data.activityLaunches.map((p) => p.count) }] : []
	);
	const activeSeries = $derived<ChartSeries[]>(
		data ? [{ label: 'Active players', data: data.activePlayers.map((p) => p.count) }] : []
	);
	const newSeries = $derived<ChartSeries[]>(
		data ? [{ label: 'New players', data: data.newPlayers.map((p) => p.count) }] : []
	);

	// The mode tiles: a win rate as a whole percent.
	const pct = (v: number) => `${Math.round(v * 100)}%`;
</script>

{#snippet card(title: string, subtitle: string, labels: string[], chartSeries: ChartSeries[])}
	<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">{title}</h2>
		<p class="text-ink-faint mb-3 text-xs">{subtitle}</p>
		<Chart type="line" {labels} series={chartSeries} height={240} />
	</section>
{/snippet}

{#snippet modeTile(name: string, stats: GameStats)}
	<div class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4">
		<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
			{name}
		</div>
		<div class="text-ink-hi mt-1 font-mono text-lg font-semibold tabular-nums">
			{fmtCompact.format(stats.games)} games · {pct(stats.winRate)} wins
		</div>
		<div class="text-ink-faint mt-0.5 text-xs">{fmtCompact.format(stats.wins)} won</div>
	</div>
{/snippet}

{#snippet mineTile(label: string, value: number, note: string)}
	<div class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4">
		<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
			{label}
		</div>
		<div class="text-ink-hi mt-1 font-mono text-lg font-semibold tabular-nums">
			{fmtCompact.format(value)}
		</div>
		<div class="text-ink-faint mt-0.5 text-xs">{note}</div>
	</div>
{/snippet}

<header class="mb-4 flex flex-wrap items-center justify-between gap-3">
	<div>
		<h1 class="font-display text-ink-hi text-xl font-bold">Activity</h1>
		<p class="text-ink-faint text-sm">What players run, how many show up, who wins.</p>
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
	<div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
		{@render modeTile('Dungeon', data.dungeon)}
		{@render modeTile('Duel', data.duel)}
		{@render modeTile('Arena', data.arena)}
		{@render modeTile('PvE', data.pve)}
	</div>

	<div class="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
		{@render mineTile('Mines found', data.dustMines.minesFound, 'runs that took a crystal')}
		{@render mineTile('Crystals taken', data.dustMines.crystalsTaken, 'picked from the mines')}
		{@render mineTile('Crystals paid', data.dustMines.crystalsPaid, 'credited on won runs')}
		{@render mineTile(
			'Crystals lost',
			data.dustMines.crystalsLost,
			'taken on runs without the win'
		)}
	</div>

	<div class="mt-4 grid gap-4 xl:grid-cols-2">
		{@render card(
			'Active players',
			'Players who did anything, per day',
			data.activePlayers.map((p) => p.day),
			activeSeries
		)}
		{@render card(
			'New players',
			'Players who joined, per day',
			data.newPlayers.map((p) => p.day),
			newSeries
		)}
		{@render card(
			'Activity launches',
			'Activity sessions started, per day',
			data.activityLaunches.map((p) => p.day),
			launchesSeries
		)}
		<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
			<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Command usage</h2>
			<p class="text-ink-faint mb-3 text-xs">
				Total runs per command over the range, most used first.
			</p>
			{#if data.commands.length === 0}
				<p class="text-ink-faint py-10 text-center text-xs">
					No commands recorded in this range yet.
				</p>
			{:else}
				<div class="max-h-64 space-y-1.5 overflow-y-auto pr-1">
					{#each data.commands as c (c.name)}
						<div class="flex items-center gap-2 text-sm">
							<span class="text-ink w-48 shrink-0 truncate font-mono text-xs">{c.name}</span>
							<span class="text-ink-hi font-mono text-xs tabular-nums">
								{fmtCompact.format(c.count)}
							</span>
							<span
								class="h-1.5 rounded-full bg-[color-mix(in_oklab,var(--ra-torch)_35%,transparent)]"
								style="width: {Math.min(100, (c.count / (data?.commands[0]?.count || 1)) * 100)}%"
							></span>
						</div>
					{/each}
				</div>
			{/if}
		</section>
	</div>
{:else if !error}
	<p class="text-ink-lo text-sm">Loading…</p>
{/if}
