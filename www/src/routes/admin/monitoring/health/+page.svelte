<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		fmtCompact,
		getHealth,
		type ErrorLogItem,
		type Health,
		type HealthFilter,
		type JobCount
	} from '#lib/admin/api.js';
	import { fmtWhen, fmtWhenFull } from '#lib/admin/events.js';

	let data = $state<Health | null>(null);
	let error = $state<string | null>(null);
	let loading = $state(false);

	// The filters the current view was fetched with, kept apart from the
	// form's inputs.
	let applied = $state<HealthFilter>({});

	// The form's inputs. They follow the URL and feed Apply.
	let level = $state('');
	let q = $state('');

	// The in-flight load's sequence number: only the newest load may apply
	// its answer.
	let requestSeq = 0;

	// The query the last load was made with, as a plain (untracked) string.
	let lastQuery = '';

	async function load(filter: HealthFilter) {
		const seq = ++requestSeq;
		loading = true;
		const res = await getHealth(filter);
		if (seq !== requestSeq) return;
		loading = false;
		if (res.meta?.success === true) {
			data = res.data;
		} else {
			error = res.error?.message ?? 'Could not load the health.';
		}
	}

	// The URL is the single source of truth: every navigation to this page
	// with a ?level or ?q lands here and reloads, so shared links and
	// same-route clicks always show their URL's slice.
	$effect(() => {
		const p = page.url.searchParams;
		const next: HealthFilter = { level: p.get('level') ?? '', q: p.get('q') ?? '' };
		level = next.level ?? '';
		q = next.q ?? '';
		applied = next;
		const sig = JSON.stringify(next);
		if (sig === lastQuery) return;
		lastQuery = sig;
		error = null;
		load(next);
	});

	// Apply navigates through the router, so page.url and the effect above
	// stay in step.
	function apply() {
		const u = new URL(page.url.href);
		u.search = '';
		if (level) u.searchParams.set('level', level);
		if (q) u.searchParams.set('q', q);
		goto(`${u.pathname}${u.search}`, { replace: true, reset: false });
	}

	// One job error list rendered as the messages it carries.
	const errorTexts = (errors: unknown[]): string[] =>
		errors
			.map((e) => {
				if (typeof e === 'string') return e;
				if (e && typeof e === 'object' && 'error' in e) {
					const inner = (e as { error: unknown }).error;
					return typeof inner === 'string' ? inner : JSON.stringify(inner);
				}
				return JSON.stringify(e);
			})
			.filter((s) => s.length > 0);

	const jobTile = (jobs: JobCount[], state: string): number =>
		jobs.find((j) => j.state === state)?.count ?? 0;

	const inputClass =
		'font-body bg-canvas-1 text-ink border-line focus:border-torch rounded-[var(--ra-radius-md)] border px-2.5 py-1.5 text-sm outline-none';
</script>

<header class="mb-4">
	<h1 class="font-display text-ink-hi text-xl font-bold">Health</h1>
	<p class="text-ink-faint text-sm">
		The job queue, its failures, the ledger's reconciliation and the error logs.
	</p>
</header>

{#if error}
	<p class="text-danger text-sm">{error}</p>
{:else if !data && loading}
	<p class="text-ink-lo text-sm">Loading…</p>
{:else if data}
	<section class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Reconciliation</h2>
		<p class="text-ink-faint mb-3 text-xs">
			The nightly rollup's comparison of ledger sums to balances; a non-zero drift means a money
			path bypassed the ledger.
		</p>
		<div class="grid gap-3 sm:grid-cols-4">
			<div>
				<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
					Day
				</div>
				<div class="text-ink-hi mt-1 font-mono text-sm font-semibold tabular-nums">
					{data.recon.day}
				</div>
			</div>
			<div>
				<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
					Mismatched
				</div>
				<div
					class="mt-1 font-mono text-sm font-semibold tabular-nums {data.recon.mismatchedPlayers > 0
						? 'text-danger'
						: 'text-ink-hi'}"
				>
					{fmtCompact.format(data.recon.mismatchedPlayers)}
				</div>
			</div>
			<div>
				<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
					Drift · liens
				</div>
				<div class="text-ink-hi mt-1 font-mono text-sm font-semibold tabular-nums">
					{fmtCompact.format(data.recon.driftLiens)}
				</div>
			</div>
			<div>
				<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
					Drift · dust
				</div>
				<div class="text-ink-hi mt-1 font-mono text-sm font-semibold tabular-nums">
					{fmtCompact.format(data.recon.driftDust)}
				</div>
			</div>
		</div>
	</section>

	<div class="mt-4 grid gap-4 xl:grid-cols-2">
		<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
			<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Job queue</h2>
			<p class="text-ink-faint mb-3 text-xs">
				River's jobs by state, read from the queue's own tables.
			</p>
			{#if data.jobs.length === 0}
				<p class="text-ink-faint py-6 text-center text-xs">The queue is empty.</p>
			{:else}
				<div class="flex flex-wrap gap-2">
					{#each data.jobs as j (j.state)}
						<div class="border-line rounded-[var(--ra-radius-md)] border px-3 py-2">
							<div class="text-ink text-xs">{j.state}</div>
							<div class="text-ink-hi font-mono text-sm font-semibold tabular-nums">
								{fmtCompact.format(j.count)}
							</div>
						</div>
					{/each}
				</div>
			{/if}
		</section>

		<section class="ra-panel-stone min-w-0 overflow-x-auto rounded-[var(--ra-radius-lg)] p-4">
			<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Failed jobs</h2>
			<p class="text-ink-faint mb-3 text-xs">
				The newest jobs being retried or discarded.
				{#if jobTile(data.jobs, 'retryable') > 0 || jobTile(data.jobs, 'discarded') > 0}
					<span class="text-danger">The queue has failures.</span>
				{/if}
			</p>
			{#if data.failedJobs.length === 0}
				<p class="text-ink-faint py-6 text-center text-xs">No failed jobs.</p>
			{:else}
				<table class="w-full text-left text-sm">
					<thead>
						<tr
							class="text-ink-faint font-display text-[11px] font-semibold tracking-wider uppercase"
						>
							<th class="px-2 py-1.5 font-semibold">When</th>
							<th class="px-2 py-1.5 font-semibold">Kind</th>
							<th class="px-2 py-1.5 font-semibold">State</th>
							<th class="px-2 py-1.5 font-semibold">Try</th>
							<th class="px-2 py-1.5 font-semibold">Errors</th>
						</tr>
					</thead>
					<tbody>
						{#each data.failedJobs as j (j.id)}
							<tr class="border-line border-t">
								<td
									class="text-ink-lo px-2 py-1.5 whitespace-nowrap"
									title={fmtWhenFull(j.createdAt)}
								>
									{fmtWhen(j.createdAt)}
								</td>
								<td class="text-ink px-2 py-1.5 font-mono text-xs">{j.kind}</td>
								<td class="px-2 py-1.5 {j.state === 'discarded' ? 'text-danger' : 'text-ink'}">
									{j.state}
								</td>
								<td class="text-ink px-2 py-1.5 font-mono tabular-nums">{j.attempt}</td>
								<td
									class="text-ink-lo max-w-72 truncate px-2 py-1.5 text-xs"
									title={errorTexts(j.errors).join(' | ')}
								>
									{errorTexts(j.errors)[0] ?? '—'}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</section>
	</div>

	<section class="ra-panel-stone mt-4 rounded-[var(--ra-radius-lg)] p-4">
		<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Error logs</h2>
		<p class="text-ink-faint mb-3 text-xs">The site's warn and error records, newest first.</p>

		<form
			class="mb-3 flex flex-wrap items-end gap-2"
			aria-label="Error log filters"
			onsubmit={(e) => {
				e.preventDefault();
				apply();
			}}
		>
			<label class="text-ink-faint flex flex-col gap-1 text-xs">
				Level
				<select class={inputClass} bind:value={level}>
					<option value="">All levels</option>
					<option value="WARN">WARN</option>
					<option value="ERROR">ERROR</option>
				</select>
			</label>
			<label class="text-ink-faint flex flex-col gap-1 text-xs">
				Search
				<input class={inputClass} bind:value={q} placeholder="message contains…" />
			</label>
			<button
				type="submit"
				class="font-display border-torch text-torch-bright rounded-[var(--ra-radius-md)] border bg-[color-mix(in_oklab,var(--ra-torch)_14%,transparent)] px-3 py-1.5 text-xs font-semibold tracking-wider uppercase"
			>
				Apply
			</button>
		</form>

		{#if data.errors.items.length === 0}
			<p class="text-ink-faint py-6 text-center text-xs">No error logs match.</p>
		{:else}
			<div class="overflow-x-auto">
				<table class="w-full text-left text-sm">
					<tbody>
						{#each data.errors.items as item (item.id)}
							<tr class="border-line border-t">
								<td class="text-ink-lo px-2 py-2 whitespace-nowrap" title={fmtWhenFull(item.at)}>
									{fmtWhen(item.at)}
								</td>
								<td class="px-2 py-2">
									<span
										class="font-display text-[11px] font-semibold tracking-wider uppercase {item.level ===
										'ERROR'
											? 'text-danger'
											: 'text-torch'}"
									>
										{item.level}
									</span>
								</td>
								<td class="text-ink px-2 py-2">{item.message}</td>
								<td
									class="text-ink-lo max-w-96 truncate px-2 py-2 font-mono text-xs"
									title={JSON.stringify(item.attrs)}
								>
									{Object.keys(item.attrs).length > 0 ? JSON.stringify(item.attrs) : ''}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
			{#if data.errors.nextCursor}
				<p class="text-ink-faint mt-3 text-center text-xs">More logs on the next page.</p>
			{/if}
		{/if}
	</section>
{/if}
