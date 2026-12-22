<script lang="ts">
	import { onMount } from 'svelte';
	import {
		fmtCompact,
		getOnboarding,
		ranges,
		type Onboarding,
		type Range
	} from '#lib/admin/api.js';

	// The onboarding funnel: of the players who started in the range, how
	// many reached each first step. Each bar is a share of the cohort.

	let data = $state<Onboarding | null>(null);
	let range = $state<Range>('30d');
	let error = $state<string | null>(null);

	let requestSeq = 0;

	async function load(r: Range) {
		range = r;
		const seq = ++requestSeq;
		error = null;
		const res = await getOnboarding(r);
		if (seq !== requestSeq) return;
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			error = res.error?.message ?? 'Could not load the onboarding funnel.';
		}
	}

	onMount(() => load('30d'));

	const share = (n: number) => (data && data.started > 0 ? n / data.started : 0);
	const pct = (v: number) => `${Math.round(v * 100)}%`;
</script>

{#snippet doorTile(label: string, value: number, note: string)}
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
		<h1 class="font-display text-ink-hi text-xl font-bold">Onboarding</h1>
		<p class="text-ink-faint text-sm">Players who started in the range, and how far they got.</p>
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
		{@render doorTile('Through /begin', data.doors.command, 'started with the command')}
		{@render doorTile('Through the Activity', data.doors.activity, 'started on the welcome screen')}
		{@render doorTile('Unknown door', data.doors.unknown, 'started before doors were recorded')}
	</div>

	<section class="ra-panel-stone mt-4 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Funnel</h2>
		<p class="text-ink-faint mb-3 text-xs">
			Each step counts the cohort's players who did it once.
		</p>
		{#if data.started === 0}
			<p class="text-ink-lo text-sm">Nobody started in this range.</p>
		{:else}
			<ol class="flex flex-col gap-2">
				{#each data.steps as st (st.key)}
					<li class="grid grid-cols-[10rem_1fr_6rem] items-center gap-3 text-sm">
						<span class="text-ink-lo">{st.label}</span>
						<span class="bg-surface h-3 overflow-hidden rounded-full">
							<span class="bg-torch block h-full rounded-full" style="width: {pct(share(st.count))}"
							></span>
						</span>
						<span class="text-ink-hi text-right font-mono tabular-nums">
							{fmtCompact.format(st.count)} · {pct(share(st.count))}
						</span>
					</li>
				{/each}
			</ol>
		{/if}
	</section>
{/if}
