<script lang="ts">
	import { Button, Input, Modal, tierName } from '@rwby/design-core';
	import { rarityToColor } from '../card';
	import { notifySuccess } from '../stores/notificationStore';
	import CardFields from './CardFields.svelte';
	import {
		NEW_CARD,
		cardChanges,
		cardText,
		editCard,
		getPlayerCards,
		removeCard,
		type Done,
		type GrantOptions,
		type PlayerCard
	} from './grants.js';

	interface Props {
		playerId: string;
		username: string;
		options: GrantOptions;
		/** Called once a card changed, to read the player again. */
		ondone: () => void;
	}

	let { playerId, username, options, ondone }: Props = $props();

	// How many cards show at once; the search narrows the rest.
	const SHOWN = 30;

	let cards = $state<PlayerCard[] | null>(null);
	let loadError = $state<string | null>(null);
	let query = $state('');

	let editing = $state<PlayerCard | null>(null);
	let text = $state({ ...NEW_CARD });
	let xp = $state('0');
	let reason = $state('');
	let removing = $state(false);
	let sending = $state(false);
	let error = $state<string | null>(null);

	async function load() {
		const res = await getPlayerCards(playerId);
		if (res.meta?.success === true) cards = res.data;
		else loadError = res.error?.message ?? 'Could not load the cards.';
	}

	$effect(() => {
		load();
	});

	const matches = $derived.by(() => {
		const q = query.trim().toLowerCase();
		return (cards ?? []).filter((c) =>
			`${c.name} ${c.type} ${tierName(c.rarity, c.grimm)}`.toLowerCase().includes(q)
		);
	});

	const changes = $derived(editing ? cardChanges(editing, text, xp, options) : null);
	const changed = $derived(changes !== null && Object.keys(changes).length > 0);

	$effect(() => {
		void changes;
		error = null;
	});

	function edit(card: PlayerCard) {
		editing = card;
		text = cardText(card);
		xp = String(card.xp);
		reason = '';
	}

	async function run(action: Promise<Done>) {
		sending = true;
		error = null;
		const res = await action;
		sending = false;
		removing = false;
		if (res.meta?.success !== true) {
			error = res.error?.message ?? 'Nothing was changed.';
			return;
		}
		notifySuccess(res.data.message);
		editing = null;
		load();
		ondone();
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		if (!editing || !changes || !changed || sending) return;
		run(editCard(playerId, editing.id, changes, reason));
	}
</script>

{#if loadError}
	<p class="text-danger text-sm" role="alert">{loadError}</p>
{:else if !cards}
	<p class="text-ink-lo text-sm">Loading…</p>
{:else if editing}
	<form class="flex max-w-md flex-col gap-4" onsubmit={save}>
		<div class="flex items-baseline justify-between gap-4">
			<h3 class="font-display text-ink-hi min-w-0 truncate text-base font-bold">{editing.name}</h3>
			<button
				type="button"
				class="text-torch-bright shrink-0 cursor-pointer text-sm hover:underline"
				onclick={() => (editing = null)}
			>
				All cards
			</button>
		</div>

		<CardFields type={editing.type} grimm={editing.grimm} bind:text {options} />
		<Input label="XP" inputmode="numeric" bind:value={xp} />
		{#if text.level.trim() !== String(editing.level)}
			<p class="text-ink-lo text-xs">A new level starts at 0 XP unless you change the XP too.</p>
		{/if}
		<Input label="Reason (optional)" placeholder="Lost to a bug" bind:value={reason} />

		{#if error}
			<p class="text-danger text-sm" role="alert">{error}</p>
		{/if}

		<div class="flex flex-wrap gap-3">
			<Button type="submit" disabled={!changed || sending}>
				{sending ? 'Saving…' : 'Save changes'}
			</Button>
			<Button variant="danger" disabled={sending} onclick={() => (removing = true)}>
				Remove card
			</Button>
		</div>
	</form>

	<Modal open={removing} title="Remove this card?" onclose={() => (removing = false)}>
		{#if editing}
			<p class="text-ink text-sm">
				This deletes {editing.name} ({tierName(editing.rarity, editing.grimm)}, level {editing.level})
				from {username}. They get nothing for it.
			</p>
			<div class="mt-4 flex flex-wrap gap-3">
				<Button
					variant="danger"
					disabled={sending}
					onclick={() => run(removeCard(playerId, editing!.id, reason))}
				>
					{sending ? 'Removing…' : 'Remove card'}
				</Button>
				<Button variant="ghost" onclick={() => (removing = false)}>Keep it</Button>
			</div>
		{/if}
	</Modal>
{:else if cards.length === 0}
	<p class="text-ink-lo text-sm">They have no cards.</p>
{:else}
	<Input
		class="max-w-md"
		label="Find a card"
		type="search"
		placeholder="Name or rarity"
		bind:value={query}
	/>
	<ul class="mt-3 max-w-2xl">
		{#each matches.slice(0, SHOWN) as c (c.id)}
			<li class="border-line border-t first:border-t-0">
				<button
					type="button"
					disabled={!c.available}
					onclick={() => edit(c)}
					class="enabled:hover:bg-surface-raised flex w-full cursor-pointer flex-wrap items-baseline justify-between gap-x-3 rounded-[var(--ra-radius-md)] px-2 py-2.5 text-left disabled:cursor-not-allowed"
				>
					<span class="min-w-0 truncate text-sm">
						<span class={c.available ? 'text-torch-bright' : 'text-ink-lo'}>{c.name}</span>
						<span class="text-xs" style="color: {rarityToColor(c.rarity)}">
							{tierName(c.rarity, c.grimm)}{'+'.repeat(c.buffs)}
						</span>
						{#if !c.available}
							<span class="text-ink-lo text-xs">(listed or away)</span>
						{/if}
					</span>
					<span class="text-ink-lo shrink-0 font-mono text-xs tabular-nums">
						lvl {c.level} · IV {c.iv.toFixed(1)}{c.ev > 0 ? ` · EV +${c.ev}` : ''}
					</span>
				</button>
			</li>
		{/each}
	</ul>
	{#if matches.length === 0}
		<p class="text-ink-lo mt-3 text-sm">No cards match.</p>
	{:else if matches.length > SHOWN}
		<p class="text-ink-lo mt-3 text-sm">
			Showing {SHOWN} of {matches.length}. Search to narrow them down.
		</p>
	{/if}
{/if}
