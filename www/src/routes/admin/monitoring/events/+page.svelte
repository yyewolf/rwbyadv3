<script lang="ts">
	import { onMount } from 'svelte';
	import { getEvents, KNOWN_SOURCES } from '#lib/admin/api.js';
	import { EVENT_KINDS, type EventItem } from '#lib/admin/events.js';
	import EventTable from '#lib/admin/EventTable.svelte';

	let items = $state<EventItem[]>([]);
	let nextCursor = $state('');
	let loading = $state(false);
	let error = $state<string | null>(null);

	// The filters start from the query string, so links like
	// /events/?player=…&other=… land with the right slice already selected —
	// and every change is written back, so a copied URL replays it.
	let player = $state('');
	let other = $state('');
	let kind = $state('');
	let source = $state('');
	let card = $state('');
	let from = $state('');
	let to = $state('');

	// The in-flight load's sequence number: only the newest load may apply
	// its answer, so fast filter changes never race.
	let requestSeq = 0;

	function readUrl() {
		const p = new URL(window.location.href).searchParams;
		player = p.get('player') ?? '';
		other = p.get('other') ?? '';
		kind = p.get('kind') ?? '';
		source = p.get('source') ?? '';
		card = p.get('card') ?? '';
		from = p.get('from') ?? '';
		to = p.get('to') ?? '';
	}

	function writeUrl() {
		const u = new URL(window.location.href);
		u.search = '';
		for (const [k, v] of Object.entries({ player, other, kind, source, card, from, to })) {
			if (v) u.searchParams.set(k, v);
		}
		history.replaceState(history.state, '', u);
	}

	async function load() {
		const seq = ++requestSeq;
		loading = true;
		error = null;
		const res = await getEvents({ player, other, kind, source, card, from, to });
		if (seq !== requestSeq) return;
		loading = false;
		if (res.meta?.success === true) {
			items = res.data.items;
			nextCursor = res.data.nextCursor;
		} else {
			error = res.error?.message ?? 'Could not load the events.';
		}
	}

	async function loadMore() {
		if (!nextCursor || loading) return;
		const seq = ++requestSeq;
		loading = true;
		const res = await getEvents({
			player,
			other,
			kind,
			source,
			card,
			from,
			to,
			cursor: nextCursor
		});
		if (seq !== requestSeq) return;
		loading = false;
		if (res.meta?.success === true) {
			items = [...items, ...res.data.items];
			nextCursor = res.data.nextCursor;
		} else {
			error = res.error?.message ?? 'Could not load the events.';
		}
	}

	onMount(() => {
		readUrl();
		load();
	});

	function apply() {
		writeUrl();
		load();
	}

	function clear() {
		player = other = kind = source = card = from = to = '';
		writeUrl();
		load();
	}

	const inputClass =
		'font-body bg-canvas-1 text-ink border-line focus:border-torch rounded-[var(--ra-radius-md)] border px-2.5 py-1.5 text-sm outline-none';
</script>

<header class="mb-4">
	<h1 class="font-display text-ink-hi text-xl font-bold">Events</h1>
	<p class="text-ink-faint text-sm">
		Everything the ledger recorded, newest first. The filters live in the URL, so any slice is
		shareable.
	</p>
</header>

<form
	class="mb-4 flex flex-wrap items-end gap-2"
	aria-label="Event filters"
	onsubmit={(e) => {
		e.preventDefault();
		apply();
	}}
>
	<label class="text-ink-faint flex flex-col gap-1 text-xs">
		Player
		<input class={inputClass} bind:value={player} placeholder="player id" />
	</label>
	<label class="text-ink-faint flex flex-col gap-1 text-xs">
		Other
		<input class={inputClass} bind:value={other} placeholder="other player id" />
	</label>
	<label class="text-ink-faint flex flex-col gap-1 text-xs">
		Kind
		<select class={inputClass} bind:value={kind}>
			<option value="">All kinds</option>
			{#each EVENT_KINDS as k (k)}
				<option value={k}>{k}</option>
			{/each}
		</select>
	</label>
	<label class="text-ink-faint flex flex-col gap-1 text-xs">
		Source
		<select class={inputClass} bind:value={source}>
			<option value="">All sources</option>
			{#each KNOWN_SOURCES as s (s)}
				<option value={s}>{s}</option>
			{/each}
		</select>
	</label>
	<label class="text-ink-faint flex flex-col gap-1 text-xs">
		Card
		<input class={inputClass} bind:value={card} placeholder="card id" />
	</label>
	<label class="text-ink-faint flex flex-col gap-1 text-xs">
		From
		<input type="date" class={inputClass} bind:value={from} />
	</label>
	<label class="text-ink-faint flex flex-col gap-1 text-xs">
		To
		<input type="date" class={inputClass} bind:value={to} />
	</label>
	<button
		type="submit"
		class="font-display border-torch text-torch-bright hover:border-torch-bright rounded-[var(--ra-radius-md)] border bg-[color-mix(in_oklab,var(--ra-torch)_14%,transparent)] px-3 py-1.5 text-xs font-semibold tracking-wider uppercase"
	>
		Apply
	</button>
	<button
		type="button"
		onclick={clear}
		class="font-display border-line text-ink-lo hover:text-ink-hi rounded-[var(--ra-radius-md)] border px-3 py-1.5 text-xs font-semibold tracking-wider uppercase"
	>
		Clear
	</button>
</form>

{#if error}
	<p class="text-danger text-sm">{error}</p>
{:else if loading && items.length === 0}
	<p class="text-ink-lo text-sm">Loading…</p>
{:else if items.length === 0}
	<p class="text-ink-faint py-10 text-center text-sm">No events match these filters.</p>
{:else}
	<div class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4">
		<EventTable events={items} empty="No events match these filters." />
		{#if nextCursor}
			<div class="mt-4 text-center">
				<button
					type="button"
					onclick={loadMore}
					disabled={loading}
					class="font-display border-line text-ink-lo hover:text-ink-hi rounded-[var(--ra-radius-md)] border px-4 py-1.5 text-xs font-semibold tracking-wider uppercase disabled:opacity-50"
				>
					{loading ? 'Loading…' : 'Load more'}
				</button>
			</div>
		{/if}
	</div>
{/if}
