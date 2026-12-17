<script lang="ts">
	import { onMount } from 'svelte';
	import { fmtCompact, getAlts, type AltsPage } from '#lib/admin/api.js';
	import PlayerLink from '#lib/admin/PlayerLink.svelte';

	let data = $state<AltsPage | null>(null);
	let error = $state<string | null>(null);

	onMount(async () => {
		const res = await getAlts();
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			error = res.error?.message ?? 'Could not load the alt flags.';
		}
	});

	// One-wayness and income share are fractions (0–1); the table shows them
	// as whole percents.
	const pct = (v: number) => `${Math.round(v * 100)}%`;
</script>

<header class="mb-4">
	<h1 class="font-display text-ink-hi text-xl font-bold">Alt farming</h1>
	<p class="text-ink-faint text-sm">
		One-way value flows between player pairs over the last 30 days, highest score first.
	</p>
</header>

{#if error}
	<p class="text-danger text-sm">{error}</p>
{:else if !data}
	<p class="text-ink-lo text-sm">Loading…</p>
{:else if data.items.length === 0}
	<p class="text-ink-faint py-10 text-center text-sm">
		No pair crossed the flag threshold in the last run.
	</p>
{:else}
	<div class="ra-panel-stone overflow-x-auto rounded-[var(--ra-radius-lg)] p-4">
		<table class="w-full text-left text-sm">
			<thead>
				<tr class="text-ink-faint font-display text-[11px] font-semibold tracking-wider uppercase">
					<th class="px-2 py-2 font-semibold">Score</th>
					<th class="px-2 py-2 font-semibold">Pair</th>
					<th class="px-2 py-2 font-semibold">Given</th>
					<th class="px-2 py-2 font-semibold">Received</th>
					<th class="px-2 py-2 font-semibold">One-way</th>
					<th class="px-2 py-2 font-semibold">Income share</th>
					<th class="px-2 py-2 font-semibold">Giver</th>
					<th class="px-2 py-2 font-semibold"></th>
				</tr>
			</thead>
			<tbody>
				{#each data.items as p (`${p.giverId}>${p.receiverId}`)}
					<tr class="border-line border-t">
						<td class="text-ink-hi px-2 py-2 font-mono font-semibold tabular-nums">
							{p.score.toFixed(2)}
						</td>
						<td class="px-2 py-2">
							<div class="flex items-center gap-1.5">
								<PlayerLink id={p.giverId} name={p.giverName} />
								<span class="text-ink-faint">→</span>
								<PlayerLink id={p.receiverId} name={p.receiverName} />
							</div>
						</td>
						<td class="text-ink px-2 py-2 font-mono tabular-nums">
							{fmtCompact.format(p.givenValue)}
						</td>
						<td class="text-ink px-2 py-2 font-mono tabular-nums">
							{fmtCompact.format(p.receivedValue)}
						</td>
						<td class="text-ink px-2 py-2 font-mono tabular-nums">{pct(p.oneWay)}</td>
						<td class="text-ink px-2 py-2 font-mono tabular-nums">{pct(p.incomeShare)}</td>
						<td class="text-ink-lo px-2 py-2 text-xs whitespace-nowrap">
							age {p.giverAgeDays}d · lvl {p.giverLevel} · {p.giverDaysActive}d active
						</td>
						<td class="px-2 py-2 whitespace-nowrap">
							<a
								href="/admin/monitoring/events/?player={p.giverId}&other={p.receiverId}"
								class="text-torch-bright hover:underline"
							>
								Events
							</a>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
	<p class="text-ink-faint mt-3 text-xs">
		Flags computed {new Date(data.items[0]?.computedAt ?? Date.now()).toLocaleString('en-US', {
			hour12: false
		})}
		by the nightly job.
	</p>
{/if}
