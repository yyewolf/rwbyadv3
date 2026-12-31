<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { debounce } from '../../../../utils/debounce.js';
	import {
		fmtCompact,
		getPlayer,
		getPlayers,
		type PlayerDetail,
		type PlayersPage
	} from '#lib/admin/api.js';
	import { tierName } from '@rwby/design-core';
	import { fmtWhen, fmtWhenFull } from '#lib/admin/events.js';
	import EventTable from '#lib/admin/EventTable.svelte';
	import PlayerLink from '#lib/admin/PlayerLink.svelte';

	// The drill-down's player rides the query string — ?id= — the way a
	// static adapter serves every page from the same file. Derived from the
	// URL, never set by hand.
	let id = $state(page.url.searchParams.get('id') ?? '');

	// The id the current view was loaded for, as a plain (untracked) string:
	// a navigation with the same id — clicking the shown player again — must
	// not reload. Null until the effect's first run, so the initial list
	// always loads.
	let lastId: string | null = null;

	// List state.
	let data = $state<PlayersPage | null>(null);
	let nextCursor = $state('');
	let query = $state('');
	let loading = $state(false);
	let error = $state<string | null>(null);

	// The search the current rows were fetched with, kept apart from the
	// input: Load more extends the applied query with its cursor, never a
	// half-typed search.
	let appliedQuery = $state('');

	// Drill-down state.
	let detail = $state<PlayerDetail | null>(null);
	let detailError = $state<string | null>(null);
	let detailLoading = $state(false);

	let requestSeq = 0;

	async function loadList(reset: boolean) {
		if (reset) appliedQuery = query;
		const seq = ++requestSeq;
		if (reset) {
			data = null;
			nextCursor = '';
		}
		loading = true;
		error = null;
		const res = await getPlayers(appliedQuery, reset ? '' : nextCursor);
		if (seq !== requestSeq) return;
		loading = false;
		if (res.meta?.success === true) {
			const page_ = res.data;
			data = reset
				? page_
				: { items: [...(data?.items ?? []), ...page_.items], nextCursor: page_.nextCursor };
			nextCursor = page_.nextCursor;
		} else {
			error = res.error?.message ?? 'Could not load the players.';
		}
	}

	const search = debounce(() => loadList(true), 400);

	async function loadDetail(playerId: string) {
		const seq = ++requestSeq;
		detailLoading = true;
		detailError = null;
		detail = null;
		const res = await getPlayer(playerId);
		if (seq !== requestSeq) return;
		detailLoading = false;
		if (res.meta?.success === true) {
			detail = res.data;
		} else {
			detailError = res.error?.message ?? 'Could not load the player.';
		}
	}

	// The drill-down's player is the URL's ?id, reactively: every navigation
	// to this page — a PlayerLink from a counterparty or an event, "← All
	// players", the nav — lands here and loads what its URL names, so the
	// same-route clicks that reuse this component never show a stale player.
	$effect(() => {
		const next = page.url.searchParams.get('id') ?? '';
		if (lastId !== null && next === lastId) return;
		lastId = next;
		id = next;
		if (next) {
			loadDetail(next);
		} else {
			// The URL does not carry the list's search, so arriving at the
			// list starts from the full one.
			query = '';
			loadList(true);
		}
	});

	const joined = (d: string | null) =>
		d
			? new Date(d).toLocaleDateString('en-US', { year: 'numeric', month: 'short', day: 'numeric' })
			: 'before the ledger';
</script>

{#if id}
	<header class="mb-4">
		<a
			href="/admin/monitoring/players/"
			class="text-torch-bright text-xs font-semibold tracking-wider uppercase hover:underline"
		>
			← All players
		</a>
		<h1 class="font-display text-ink-hi mt-2 text-xl font-bold">
			{detail?.profile.username ?? (detailLoading ? 'Player' : id)}
		</h1>
		{#if detail}
			<a href="/admin/?player={id}" class="text-torch-bright text-sm hover:underline">
				Manage this player
			</a>
		{/if}
	</header>

	{#if detailError}
		<p class="text-danger text-sm">{detailError}</p>
	{:else if detailLoading || !detail}
		<p class="text-ink-lo text-sm">Loading…</p>
	{:else}
		{#snippet tile(label: string, value: string, warn = false)}
			<div class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4">
				<div class="font-display text-ink-lo text-[11px] font-semibold tracking-wider uppercase">
					{label}
				</div>
				<div
					class="text-ink-hi mt-1 font-mono text-lg font-semibold tabular-nums {warn
						? 'text-danger'
						: ''}"
				>
					{value}
				</div>
			</div>
		{/snippet}

		<div class="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6">
			{@render tile('Level', String(detail.profile.level))}
			{@render tile('Liens', fmtCompact.format(detail.balances.liens))}
			{@render tile('Escrow', fmtCompact.format(detail.balances.escrow))}
			{@render tile('Dust', fmtCompact.format(detail.balances.dust))}
			{@render tile(
				'Cards',
				fmtCompact.format(detail.cards.countByRarity.reduce((n, c) => n + c.count, 0))
			)}
			{@render tile('Ledger', detail.recon.ok ? 'adds up' : 'drift!', !detail.recon.ok)}
		</div>

		<p class="text-ink-faint mt-3 text-xs">
			Discord id <span class="text-ink-lo font-mono">{detail.profile.id}</span> · joined
			{joined(detail.profile.joinedAt)} · account created
			{new Date(detail.profile.createdAt).toLocaleDateString('en-US', {
				year: 'numeric',
				month: 'short',
				day: 'numeric'
			})}
			{#if !detail.recon.ok}
				· <span class="text-danger">
					ledger sums {fmtCompact.format(detail.recon.liensSum)} Ⱡ / {fmtCompact.format(
						detail.recon.dustSum
					)}
					dust, drift {fmtCompact.format(detail.recon.liensDrift)} Ⱡ / {fmtCompact.format(
						detail.recon.dustDrift
					)} dust
				</span>
			{/if}
		</p>

		<div class="mt-4 grid gap-4 xl:grid-cols-2">
			<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
				<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Cards by rarity</h2>
				{#if detail.cards.countByRarity.length === 0}
					<p class="text-ink-faint mt-3 text-xs">No cards.</p>
				{:else}
					<ul class="mt-3 space-y-1.5">
						{#each detail.cards.countByRarity as c (c.rarity)}
							<li class="flex items-center gap-2 text-sm">
								<span class="text-ink w-24">{tierName(Number(c.rarity))}</span>
								<span class="text-ink-hi font-mono tabular-nums">{fmtCompact.format(c.count)}</span>
							</li>
						{/each}
					</ul>
				{/if}
			</section>

			<section class="ra-panel-stone min-w-0 overflow-x-auto rounded-[var(--ra-radius-lg)] p-4">
				<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Top cards by value</h2>
				{#if detail.cards.top.length === 0}
					<p class="text-ink-faint mt-3 text-xs">No cards.</p>
				{:else}
					<table class="mt-3 w-full text-left text-sm">
						<thead>
							<tr
								class="text-ink-faint font-display text-[11px] font-semibold tracking-wider uppercase"
							>
								<th class="px-2 py-1.5 font-semibold">Card</th>
								<th class="px-2 py-1.5 font-semibold">Rarity</th>
								<th class="px-2 py-1.5 font-semibold">Level</th>
								<th class="px-2 py-1.5 font-semibold">IV</th>
								<th class="px-2 py-1.5 font-semibold">Value</th>
							</tr>
						</thead>
						<tbody>
							{#each detail.cards.top as c (c.id)}
								<tr class="border-line border-t">
									<td class="text-ink px-2 py-1.5">{c.name || c.cardType}</td>
									<td class="text-ink px-2 py-1.5">{tierName(c.rarity)}</td>
									<td class="text-ink px-2 py-1.5 font-mono tabular-nums">{c.level}</td>
									<td class="text-ink px-2 py-1.5 font-mono tabular-nums">{c.iv.toFixed(1)}</td>
									<td class="text-ink px-2 py-1.5 font-mono tabular-nums">
										{fmtCompact.format(c.value)}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				{/if}
			</section>

			<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
				<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Badges</h2>
				{#if detail.badges.length === 0}
					<p class="text-ink-faint mt-3 text-xs">None yet.</p>
				{:else}
					<ul class="mt-3 flex flex-wrap gap-2">
						{#each detail.badges as b (b.id)}
							<li
								class="border-line text-ink rounded-[var(--ra-radius-md)] border px-2.5 py-1 text-sm"
							>
								{b.emoji}
								{b.name}
							</li>
						{/each}
					</ul>
				{/if}
			</section>

			<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4">
				<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Counterparties</h2>
				{#if detail.counterparties.length === 0}
					<p class="text-ink-faint mt-3 text-xs">Nobody named in their events.</p>
				{:else}
					<ul class="mt-3 space-y-1.5 text-sm">
						{#each detail.counterparties as c (c.playerId)}
							<li class="flex items-center justify-between gap-2">
								<PlayerLink id={c.playerId} name={c.name} />
								<span class="text-ink-lo font-mono text-xs tabular-nums">{c.count} events</span>
							</li>
						{/each}
					</ul>
				{/if}
			</section>

			<section
				class="ra-panel-stone min-w-0 overflow-x-auto rounded-[var(--ra-radius-lg)] p-4 xl:col-span-2"
			>
				<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Trades</h2>
				{#if detail.trades.length === 0}
					<p class="text-ink-faint mt-3 text-xs">No trades.</p>
				{:else}
					<table class="mt-3 w-full text-left text-sm">
						<thead>
							<tr
								class="text-ink-faint font-display text-[11px] font-semibold tracking-wider uppercase"
							>
								<th class="px-2 py-1.5 font-semibold">When</th>
								<th class="px-2 py-1.5 font-semibold">Status</th>
								<th class="px-2 py-1.5 font-semibold">With</th>
								<th class="px-2 py-1.5 font-semibold">Offered</th>
								<th class="px-2 py-1.5 font-semibold">Received</th>
							</tr>
						</thead>
						<tbody>
							{#each detail.trades as t (t.id)}
								<tr class="border-line border-t">
									<td
										class="text-ink-lo px-2 py-1.5 whitespace-nowrap"
										title={fmtWhenFull(t.createdAt)}
									>
										{fmtWhen(t.createdAt)}
									</td>
									<td class="text-ink px-2 py-1.5">{t.status}</td>
									<td class="px-2 py-1.5">
										<PlayerLink
											id={t.initiatorId === detail.profile.id ? t.receiverId : t.initiatorId}
										/>
									</td>
									<td class="text-ink px-2 py-1.5">
										{t.offerCards.length} cards
										{#if t.offerLiens !== 0}
											+ {t.offerLiens} Ⱡ
										{/if}
									</td>
									<td class="text-ink px-2 py-1.5">
										{t.receiveCards.length} cards
										{#if t.receiveLiens !== 0}
											+ {t.receiveLiens} Ⱡ
										{/if}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				{/if}
			</section>

			<section class="ra-panel-stone min-w-0 rounded-[var(--ra-radius-lg)] p-4 xl:col-span-2">
				<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Recent events</h2>
				<div class="mt-3">
					<EventTable events={detail.events} empty="No events recorded for this player." />
				</div>
			</section>
		</div>
	{/if}
{:else}
	<header class="mb-4">
		<h1 class="font-display text-ink-hi text-xl font-bold">Players</h1>
		<p class="text-ink-faint text-sm">Search by name or id, newest first.</p>
	</header>

	<form
		class="mb-4"
		aria-label="Player search"
		onsubmit={(e) => {
			e.preventDefault();
			loadList(true);
		}}
	>
		<input
			class="font-body bg-canvas-1 text-ink border-line focus:border-torch w-full max-w-md rounded-[var(--ra-radius-md)] border px-3 py-2 text-sm outline-none"
			type="search"
			placeholder="Search by name or id…"
			aria-label="Search players"
			bind:value={query}
			oninput={search}
		/>
	</form>

	{#if error}
		<p class="text-danger text-sm">{error}</p>
	{:else if !data && loading}
		<p class="text-ink-lo text-sm">Loading…</p>
	{:else if data && data.items.length === 0}
		<p class="text-ink-faint py-10 text-center text-sm">No players match.</p>
	{:else if data}
		<div class="ra-panel-stone overflow-x-auto rounded-[var(--ra-radius-lg)] p-4">
			<table class="w-full text-left text-sm">
				<thead>
					<tr
						class="text-ink-faint font-display text-[11px] font-semibold tracking-wider uppercase"
					>
						<th class="px-2 py-2 font-semibold">Player</th>
						<th class="px-2 py-2 font-semibold">Level</th>
						<th class="px-2 py-2 font-semibold">Liens</th>
						<th class="px-2 py-2 font-semibold">Escrow</th>
						<th class="px-2 py-2 font-semibold">Dust</th>
						<th class="px-2 py-2 font-semibold">Cards</th>
						<th class="px-2 py-2 font-semibold">Joined</th>
					</tr>
				</thead>
				<tbody>
					{#each data.items as p (p.id)}
						<tr class="border-line border-t">
							<td class="px-2 py-2"><PlayerLink id={p.id} name={p.username} /></td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">{p.level}</td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">
								{fmtCompact.format(p.liens)}
							</td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">
								{fmtCompact.format(p.escrow)}
							</td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">{fmtCompact.format(p.dust)}</td>
							<td class="text-ink px-2 py-2 font-mono tabular-nums">
								{fmtCompact.format(p.cards)}
							</td>
							<td class="text-ink-lo px-2 py-2 whitespace-nowrap" title={fmtWhenFull(p.createdAt)}>
								{fmtWhen(p.createdAt)}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
			{#if nextCursor}
				<div class="mt-4 text-center">
					<button
						type="button"
						onclick={() => loadList(false)}
						disabled={loading}
						class="font-display border-line text-ink-lo hover:text-ink-hi rounded-[var(--ra-radius-md)] border px-4 py-1.5 text-xs font-semibold tracking-wider uppercase disabled:opacity-50"
					>
						{loading ? 'Loading…' : 'Load more'}
					</button>
				</div>
			{/if}
		</div>
	{/if}
{/if}
