<script lang="ts">
	// The panel's first page: find a player, give, take back or fix something,
	// and see what admins did lately. The player rides the query string
	// (?player=), so a player is linkable; the links are relative, for the preview route.
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { Input, Tabs } from '@rwby/design-core';
	import { debounce } from '../../utils/debounce.js';
	import {
		fmtCompact,
		getEvents,
		getPlayer,
		getPlayers,
		type PlayerDetail,
		type PlayerSummary
	} from './api.js';
	import { fmtWhenFull, type EventItem } from './events.js';
	import {
		ADMIN_KINDS,
		getAccount,
		getGrantOptions,
		type Account,
		type GrantOptions
	} from './grants.js';
	import AccountForm from './AccountForm.svelte';
	import CardManager from './CardManager.svelte';
	import EventTable from './EventTable.svelte';
	import GrantForm from './GrantForm.svelte';
	import SalesList from './SalesList.svelte';
	import TakeForm from './TakeForm.svelte';

	const playerId = $derived(page.url.searchParams.get('player') ?? '');

	let options = $state<GrantOptions | null>(null);
	let optionsError = $state<string | null>(null);

	let query = $state('');
	let found = $state<PlayerSummary[] | null>(null);
	let searchError = $state<string | null>(null);

	let player = $state<PlayerDetail | null>(null);
	let account = $state<Account | null>(null);
	let playerError = $state<string | null>(null);

	let view = $state('give');

	let log = $state<EventItem[] | null>(null);
	let logError = $state<string | null>(null);

	// Only the newest answer of each kind is shown, so a slow one never
	// replaces what was asked after it.
	let searchSeq = 0;
	let playerSeq = 0;

	async function loadOptions() {
		const res = await getGrantOptions();
		if (res.meta?.success === true) options = res.data;
		else optionsError = res.error?.message ?? 'Could not load what can be given.';
	}

	async function search() {
		const seq = ++searchSeq;
		const res = await getPlayers(query.trim());
		if (seq !== searchSeq) return;
		if (res.meta?.success === true) {
			found = res.data.items.slice(0, 10);
			searchError = null;
		} else {
			searchError = res.error?.message ?? 'Could not search the players.';
		}
	}
	const searchSoon = debounce(search, 300);

	async function loadPlayer(id: string) {
		const seq = ++playerSeq;
		const [res, acc] = await Promise.all([getPlayer(id), getAccount(id)]);
		if (seq !== playerSeq) return;
		if (res.meta?.success === true && acc.meta?.success === true) {
			player = res.data;
			account = acc.data;
			playerError = null;
		} else {
			playerError = res.error?.message ?? acc.error?.message ?? 'Could not load the player.';
		}
	}

	async function loadLog() {
		const res = await getEvents({ kind: ADMIN_KINDS, limit: 20 });
		if (res.meta?.success === true) {
			log = res.data.items;
			logError = null;
		} else {
			logError = res.error?.message ?? 'Could not load the admin actions.';
		}
	}

	function refresh() {
		loadPlayer(playerId);
		loadLog();
	}

	$effect(() => {
		loadOptions();
		loadLog();
	});

	$effect(() => {
		const id = playerId;
		player = null;
		account = null;
		playerError = null;
		if (id) {
			loadPlayer(id);
		} else {
			// Whatever is still loading belongs to the player just left.
			playerSeq++;
			query = '';
			// Reading the query here must not make typing rerun this effect.
			untrack(search);
		}
	});
</script>

<header class="mb-4">
	<h1 class="font-display text-ink-hi text-xl font-bold">Manage players</h1>
	<p class="text-ink-faint text-sm">Every action is logged with your name.</p>
</header>

{#if playerId}
	<section class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4" aria-label="Player">
		<div class="mb-4 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
			<div class="min-w-0">
				<h2 class="font-display text-ink-hi truncate text-lg font-bold">
					{player?.profile.username ?? 'Player'}
				</h2>
				<p class="text-ink-lo font-mono text-xs">{playerId}</p>
			</div>
			<div class="flex gap-4 text-sm">
				{#if player}
					<a
						class="text-torch-bright hover:underline"
						href="/admin/monitoring/players/?id={playerId}"
					>
						Profile
					</a>
				{/if}
				<a class="text-torch-bright hover:underline" href="?">Change player</a>
			</div>
		</div>

		{#if playerError}
			<p class="text-danger text-sm" role="alert">{playerError}</p>
		{:else if optionsError}
			<p class="text-danger text-sm" role="alert">{optionsError}</p>
		{:else if !player || !account || !options}
			<p class="text-ink-lo text-sm">Loading…</p>
		{:else}
			{#if account.suspended}
				<p class="text-danger mb-3 text-sm">
					Suspended {account.suspendedUntil
						? `until ${fmtWhenFull(account.suspendedUntil)}`
						: 'for good'}
				</p>
			{/if}
			<dl class="mb-5 flex flex-wrap gap-x-6 gap-y-2 text-sm">
				{#each [['Level', String(player.profile.level)], ['Liens', player.balances.liens.toLocaleString('en-US')], ['Dust', player.balances.dust.toLocaleString('en-US')], ['Badges', String(player.badges.length)]] as [label, value] (label)}
					<div class="flex items-baseline gap-2">
						<dt class="text-ink-faint text-xs">{label}</dt>
						<dd class="text-ink-hi font-mono tabular-nums">{value}</dd>
					</div>
				{/each}
			</dl>
			{#key playerId}
				<Tabs
					items={[
						{ id: 'give', label: 'Give' },
						{ id: 'take', label: 'Take back' },
						{ id: 'cards', label: 'Cards' },
						{ id: 'account', label: 'Account' },
						{ id: 'market', label: 'Market' }
					]}
					bind:value={view}
					aria-label="What to do"
				>
					{#snippet children(item)}
						<div class="mt-4">
							{#if !player || !account || !options}
								<!-- Narrowed again: a snippet may run later. -->
							{:else if item.id === 'give'}
								<GrantForm
									{playerId}
									username={player.profile.username}
									{options}
									ondone={refresh}
								/>
							{:else if item.id === 'take'}
								<TakeForm {player} {options} ondone={refresh} />
							{:else if item.id === 'account'}
								<AccountForm
									{playerId}
									username={player.profile.username}
									{account}
									{options}
									ondone={refresh}
								/>
							{:else if item.id === 'market'}
								<SalesList
									{playerId}
									username={player.profile.username}
									{account}
									ondone={refresh}
								/>
							{:else}
								<CardManager
									{playerId}
									username={player.profile.username}
									{options}
									ondone={refresh}
								/>
							{/if}
						</div>
					{/snippet}
				</Tabs>
			{/key}
		{/if}
	</section>
{:else}
	<section class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4" aria-label="Pick a player">
		<Input
			class="max-w-md"
			label="Player"
			type="search"
			placeholder="Name or Discord id"
			bind:value={query}
			oninput={searchSoon}
		/>
		{#if searchError}
			<p class="text-danger mt-3 text-sm" role="alert">{searchError}</p>
		{:else if !found}
			<p class="text-ink-lo mt-3 text-sm">Loading…</p>
		{:else if found.length === 0}
			<p class="text-ink-faint mt-3 text-sm">No players match.</p>
		{:else}
			<ul class="mt-3 max-w-md">
				{#each found as p (p.id)}
					<li class="border-line border-t first:border-t-0">
						<a
							href="?player={p.id}"
							class="hover:bg-surface-raised flex items-baseline justify-between gap-3 rounded-[var(--ra-radius-md)] px-2 py-2.5"
						>
							<span class="text-torch-bright min-w-0 truncate text-sm">{p.username}</span>
							<span class="text-ink-lo shrink-0 font-mono text-xs tabular-nums">
								lvl {p.level} · {fmtCompact.format(p.liens)} Ⱡ
							</span>
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/if}

<section class="ra-panel-stone mt-4 rounded-[var(--ra-radius-lg)] p-4">
	<h2 class="font-display text-ink-hi text-sm font-bold tracking-wide">Latest admin actions</h2>
	<div class="mt-3">
		{#if logError}
			<p class="text-danger text-sm" role="alert">{logError}</p>
		{:else if !log}
			<p class="text-ink-lo text-sm">Loading…</p>
		{:else}
			<EventTable events={log} empty="No admin has done anything yet." />
		{/if}
	</div>
</section>
