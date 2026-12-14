<script lang="ts" module>
	// "Skip animations" persists for the whole Activity session, across visits.
	let skipAnimations = false;
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, tierToken, Toaster, toasts } from '@rwby/design-core';
	import { getShelf, openBoxes } from './api';
	import { tierRarity } from './order';
	import ShelfScreen from './Shelf.svelte';
	import Reveal from './Reveal.svelte';
	import Batch from './Batch.svelte';
	import type { BadgeView } from '../badges';
	import type { Opened, OpenedCard, Shelf, ShelfRow } from './types';

	type Props = { instance: string; onLeave: () => void };
	let { instance, onLeave }: Props = $props();

	// shelf → reveal (one box) or batch (Open 10 / Open all) → shelf.
	type Screen =
		| { kind: 'shelf' }
		| { kind: 'reveal'; row: ShelfRow; card: OpenedCard; left: number; newBadges: BadgeView[] }
		| { kind: 'batch'; opened: Opened };

	// svelte-ignore state_referenced_locally
	let skip = $state(skipAnimations);
	let screen = $state<Screen>({ kind: 'shelf' });
	let shelf = $state<Shelf | null>(null);
	let opening = $state(false);
	// Bumps on every reveal so opening the same box again replays the animation.
	let seq = $state(0);

	async function toast(error: string): Promise<void> {
		toasts.add({ title: 'Loot boxes', body: error, flavor: 'danger' });
	}

	async function loadShelf(): Promise<void> {
		const res = await getShelf();
		if (res.ok) shelf = res.data;
		else toast(res.error);
	}

	function toggleSkip(): void {
		skip = !skip;
		skipAnimations = skip;
	}

	async function failThenShelf(error: string): Promise<void> {
		toast(error);
		screen = { kind: 'shelf' };
		await loadShelf();
	}

	/** Open one box of a row; left counts the boxes the row still has. */
	async function openOne(kind: string, row: ShelfRow, left: number): Promise<void> {
		if (opening) return;
		opening = true;
		try {
			const res = await openBoxes(kind, 1, instance);
			if (!res.ok) return await failThenShelf(res.error);
			seq += 1;
			screen = {
				kind: 'reveal',
				row,
				card: res.data.cards[0],
				left: Math.max(0, left),
				newBadges: res.data.newBadges ?? []
			};
		} finally {
			opening = false;
		}
	}

	/** Open 10 or all the bulk boxes (classic then rare). */
	async function openBulk(count: number): Promise<void> {
		if (opening) return;
		opening = true;
		try {
			const res = await openBoxes('', count, instance);
			if (!res.ok) return await failThenShelf(res.error);
			screen = { kind: 'batch', opened: res.data };
		} finally {
			opening = false;
		}
	}

	async function backToShelf(): Promise<void> {
		screen = { kind: 'shelf' };
		await loadShelf();
	}

	// The box color of the row a reveal came from.
	function boxToken(row: ShelfRow): string {
		const rarity = row.kind.startsWith('set:') ? 4 : tierRarity(row.tier);
		return `var(${tierToken(rarity)})`;
	}

	onMount(loadShelf);
</script>

<div class="boxes">
	<Toaster />
	{#if screen.kind === 'shelf'}
		<header>
			<h2>Loot boxes</h2>
			<Button variant="ghost" size="sm" onclick={onLeave}>Back</Button>
		</header>
		{#if !shelf}
			<p class="empty">Loading…</p>
		{:else}
			<ShelfScreen
				{shelf}
				onOpen={(row) => openOne(row.kind, row, row.count - 1)}
				onOpenBulk={openBulk}
			/>
		{/if}
	{:else if screen.kind === 'reveal'}
		{@const row = screen.row}
		{@const card = screen.card}
		{@const left = screen.left}
		{#key seq}
			<Reveal
				{card}
				boxToken={boxToken(row)}
				canNext={left > 0}
				{opening}
				{skip}
				newBadges={screen.newBadges}
				onToggleSkip={toggleSkip}
				onNext={() => openOne(row.kind, row, left - 1)}
				onBack={backToShelf}
			/>
		{/key}
	{:else}
		<Batch opened={screen.opened} {skip} onBack={backToShelf} />
	{/if}
</div>

<style>
	.boxes {
		width: min(560px, 100%);
		align-self: stretch;
		justify-self: center;
		display: flex;
		flex-direction: column;
		gap: 10px;
		justify-content: safe center;
		min-height: 0;
		overflow-y: auto;
		text-align: left;
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	h2 {
		margin: 0;
		font-size: 22px;
		color: var(--ra-ink-hi);
	}
	.empty {
		margin: 24px 0;
		text-align: center;
		color: var(--ra-ink-lo);
	}
</style>
