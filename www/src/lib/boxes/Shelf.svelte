<script lang="ts">
	import { Button, tierToken } from '@rwby/design-core';
	import { tierRarity } from './order';
	import type { Shelf, ShelfRow } from './types';

	type Props = {
		shelf: Shelf;
		onOpen: (row: ShelfRow) => void;
		onOpenBulk: (count: number) => void;
	};
	let { shelf, onOpen, onOpenBulk }: Props = $props();

	const TIER_META: Record<string, string> = {
		classic: 'Any card · base odds',
		rare: 'Any card · better odds & IV',
		special: 'Best odds'
	};

	// A row's title: the tier's, or Special with the set's name next to it.
	function nameOf(row: ShelfRow): string {
		if (row.kind.startsWith('set:')) return 'Special';
		if (row.kind === 'card') return 'Card box';
		return row.label.charAt(0).toUpperCase() + row.label.slice(1);
	}

	function metaOf(row: ShelfRow): string {
		if (row.kind.startsWith('set:')) return 'Only cards from this set';
		if (row.kind === 'card') return 'One exact card';
		return TIER_META[row.kind] ?? '';
	}

	// The box color of a row: its tier's, or Legendary for a set box.
	function boxToken(row: ShelfRow): string {
		const rarity = row.kind.startsWith('set:') ? 4 : tierRarity(row.tier);
		return `var(${tierToken(rarity)})`;
	}
</script>

<div class="shelf">
	<!-- One row however many: a hunt releases whole teams at once. -->
	{#if shelf.banners.length === 1}
		<p class="banner">New: {shelf.banners[0].name}, harder to pull for now</p>
	{:else if shelf.banners.length > 1}
		<details class="banner">
			<summary>{shelf.banners.length} new cards, harder to pull for now</summary>
			<p class="names">{shelf.banners.map((b) => b.name).join(', ')}</p>
		</details>
	{/if}
	{#if shelf.rows.length === 0}
		<p class="empty">No loot boxes. Run /open in Discord to get some.</p>
	{/if}
	{#each shelf.rows as row (row.kind)}
		<button type="button" class="tier" style={`--tc:${boxToken(row)}`} onclick={() => onOpen(row)}>
			<span class="box" aria-hidden="true"></span>
			<span class="who">
				<span class="name">
					{nameOf(row)}{#if row.kind.startsWith('set:')}<span class="set">{row.label}</span>{/if}
				</span>
				<span class="meta">{metaOf(row)}</span>
			</span>
			<span class="count">×{row.count}</span>
			<span class="go" aria-hidden="true">Open 1 ›</span>
		</button>
	{/each}
	<div class="actions">
		<Button
			variant="ghost"
			size="sm"
			disabled={shelf.bulkCount === 0}
			onclick={() => onOpenBulk(10)}
		>
			Open 10
		</Button>
		<Button size="sm" disabled={shelf.bulkCount === 0} onclick={() => onOpenBulk(-1)}>
			Open all ({shelf.bulkCount})
		</Button>
	</div>
	<p class="slots">Backpack · {shelf.freeSlots} free slots</p>
</div>

<style>
	.shelf {
		display: flex;
		flex-direction: column;
		gap: 10px;
		width: 100%;
	}
	.banner {
		margin: 0;
		padding: 8px 12px;
		font-size: 13px;
		color: var(--ra-torch);
		border: 1px solid color-mix(in oklab, var(--ra-torch) 45%, transparent);
		border-radius: var(--ra-radius-md);
		background: color-mix(in oklab, var(--ra-torch) 10%, var(--ra-canvas-2));
	}
	.banner summary {
		cursor: pointer;
	}
	.banner summary:focus-visible {
		outline: 2px solid var(--ra-torch);
		outline-offset: 4px;
		border-radius: var(--ra-radius-md);
	}
	.names {
		margin: 6px 0 0;
		max-height: 8em;
		overflow-y: auto;
		color: var(--ra-ink);
	}
	.empty {
		margin: 18px 0;
		text-align: center;
		color: var(--ra-ink-lo);
	}
	.tier {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px;
		font: inherit;
		text-align: left;
		color: inherit;
		border: 1px solid var(--ra-canvas-4);
		border-radius: 10px;
		background: var(--ra-canvas-2);
		cursor: pointer;
		transition:
			transform 0.12s,
			border-color 0.12s,
			box-shadow 0.12s;
	}
	.tier:hover {
		border-color: var(--tc);
		transform: translateX(3px);
		box-shadow: 0 0 16px -8px var(--tc);
	}
	.box {
		width: 52px;
		height: 52px;
		border-radius: 8px;
		position: relative;
		flex: none;
		background: linear-gradient(
			145deg,
			var(--tc),
			color-mix(in oklab, var(--tc) 35%, var(--ra-canvas-0))
		);
		box-shadow:
			0 0 18px -4px var(--tc),
			inset 0 0 0 2px color-mix(in oklab, var(--tc) 60%, white);
	}
	.box::after {
		content: '';
		position: absolute;
		left: 0;
		right: 0;
		top: 44%;
		height: 7px;
		background: color-mix(in oklab, var(--tc) 40%, var(--ra-canvas-0));
	}
	.tier:hover .box {
		animation: wiggle 0.5s ease-in-out infinite;
	}
	.who {
		display: flex;
		flex-direction: column;
		gap: 1px;
		min-width: 0;
	}
	.name {
		font-family: var(--ra-font-display);
		color: var(--ra-ink-hi);
		font-weight: 700;
	}
	.set {
		font-size: 11px;
		font-family: var(--ra-font-mono);
		color: var(--ra-rarity-legendary);
		border: 1px solid color-mix(in oklab, var(--ra-rarity-legendary) 50%, transparent);
		padding: 1px 6px;
		border-radius: 99px;
		margin-left: 6px;
	}
	.meta {
		font-size: 12px;
		color: var(--ra-ink-lo);
	}
	.count {
		margin-left: auto;
		font-family: var(--ra-font-mono);
		color: var(--ra-ink-hi);
		font-size: 18px;
	}
	.go {
		font-family: var(--ra-font-display);
		font-size: 12px;
		color: var(--tc);
		opacity: 0;
		width: 0;
		overflow: hidden;
		white-space: nowrap;
		transition: all 0.12s;
	}
	.tier:hover .go {
		opacity: 1;
		width: 56px;
	}
	.actions {
		display: flex;
		gap: 8px;
		margin-top: 4px;
	}
	.slots {
		margin: 0;
		font-size: 12px;
		color: var(--ra-ink-lo);
		font-family: var(--ra-font-mono);
	}
	@keyframes wiggle {
		0%,
		100% {
			transform: rotate(0);
		}
		25% {
			transform: rotate(-5deg);
		}
		75% {
			transform: rotate(5deg);
		}
	}
</style>
