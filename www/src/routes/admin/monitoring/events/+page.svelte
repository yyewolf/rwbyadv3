<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { getEvents, KNOWN_SOURCES, type EventsFilter } from '#lib/admin/api.js';
	import { EVENT_KINDS, type EventItem } from '#lib/admin/events.js';
	import EventTable from '#lib/admin/EventTable.svelte';

	let items = $state<EventItem[]>([]);
	let nextCursor = $state('');
	let loading = $state(false);
	let error = $state<string | null>(null);

	// The filters the current rows were fetched with, kept apart from the
	// form's inputs: Load more extends the applied query with its cursor, so
	// a half-edited form never rewrites the slice the rows came from.
	let applied = $state<EventsFilter>({});

	// The form's inputs. They follow the URL and feed Apply; they never
	// trigger a load themselves.
	let player = $state('');
	let other = $state('');
	let kind = $state('');
	let source = $state('');
	let card = $state('');
	let ref = $state('');
	let from = $state('');
	let to = $state('');

	// The in-flight load's sequence number: only the newest load may apply
	// its answer, so fast filter changes never race.
	let requestSeq = 0;

	// The query the last load was made with, as a plain (untracked) string:
	// a navigation with the same query — clicking the current filter's link
	// again — must not reload.
	let lastQuery = '';

	async function load(filter: EventsFilter) {
		const seq = ++requestSeq;
		loading = true;
		const res = await getEvents(filter);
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
		const res = await getEvents({ ...applied, cursor: nextCursor });
		if (seq !== requestSeq) return;
		loading = false;
		if (res.meta?.success === true) {
			items = [...items, ...res.data.items];
			nextCursor = res.data.nextCursor;
		} else {
			error = res.error?.message ?? 'Could not load the events.';
		}
	}

	// The URL is the single source of truth: every navigation to this page —
	// a shared link, a card or ref link, the nav — lands here and reloads
	// page 1 with those filters, so the same-route clicks that reuse this
	// component still show the slice their URL names.
	$effect(() => {
		const p = page.url.searchParams;
		const next: EventsFilter = {
			player: p.get('player') ?? '',
			other: p.get('other') ?? '',
			kind: p.get('kind') ?? '',
			source: p.get('source') ?? '',
			card: p.get('card') ?? '',
			ref: p.get('ref') ?? '',
			from: p.get('from') ?? '',
			to: p.get('to') ?? ''
		};
		player = next.player ?? '';
		other = next.other ?? '';
		kind = next.kind ?? '';
		source = next.source ?? '';
		card = next.card ?? '';
		ref = next.ref ?? '';
		from = next.from ?? '';
		to = next.to ?? '';
		applied = next;
		const sig = JSON.stringify(next);
		if (sig === lastQuery) return;
		lastQuery = sig;
		error = null;
		load(next);
	});

	// Apply navigates through the router, so page.url and the effect above
	// stay in step — and the effect's fresh load resets the cursor.
	function apply() {
		const u = new URL(page.url.href);
		u.search = '';
		for (const [k, v] of Object.entries({ player, other, kind, source, card, ref, from, to })) {
			if (v) u.searchParams.set(k, v);
		}
		goto(`${u.pathname}${u.search}`, { replace: true, reset: false });
	}

	function clear() {
		goto('/admin/monitoring/events/', { replace: true, reset: false });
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
		Ref
		<input class={inputClass} bind:value={ref} placeholder="trade, listing or run id" />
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
	<p class="text-danger text-sm" role="alert">{error}</p>
{/if}

{#if loading && items.length === 0}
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
