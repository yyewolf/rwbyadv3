<script lang="ts">
	import { GameCard } from '@rwby/design-core';
	import { getCardIconUri, formatIv } from '../card';
	import { cardName } from './offer';
	import type { PickerCard } from './types';

	type Props = {
		title: string;
		cards: PickerCard[];
		selected: string[];
		onToggle: (id: string) => void;
	};
	let { title, cards, selected, onToggle }: Props = $props();

	const RARITIES = ['All', 'Common', 'Uncommon', 'Rare', 'Very rare', 'Legendary', 'Collector'];

	let query = $state('');
	let rarity = $state(-1);

	let shown = $derived(
		cards.filter(
			(c) =>
				(rarity < 0 || (c.rarity ?? 0) === rarity) &&
				cardName(c).toLowerCase().includes(query.trim().toLowerCase())
		)
	);
</script>

<section class="picker" aria-label={title}>
	<header>
		<h3>{title}</h3>
		<input
			type="search"
			placeholder="Search by name"
			aria-label="Search by name"
			bind:value={query}
		/>
		<select aria-label="Rarity" bind:value={rarity}>
			{#each RARITIES as label, i (label)}
				<option value={i - 1}>{label}</option>
			{/each}
		</select>
	</header>
	{#if shown.length === 0}
		<p class="empty">{cards.length === 0 ? 'No cards to show.' : 'No card matches.'}</p>
	{:else}
		<ul>
			{#each shown as c (c.id)}
				{@const on = selected.includes(c.id)}
				<li>
					<button
						type="button"
						class="pick"
						class:on
						disabled={!c.available && !on}
						aria-pressed={on}
						onclick={() => onToggle(c.id)}
					>
						<GameCard
							size="sm"
							icon={getCardIconUri(c.card_type)}
							cutout
							name={cardName(c)}
							rarity={c.rarity ?? 0}
							level={c.level ?? 0}
							iv={formatIv(c.individual_value ?? 0)}
							ev={c.effort_value ?? 0}
						/>
						{#if on}
							<span class="tag chosen">Added</span>
						{:else if !c.available}
							<span class="tag busy">Unavailable</span>
						{:else if c.inOtherOffer}
							<span class="tag other">In another offer</span>
						{/if}
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	.picker {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	h3 {
		margin: 0;
		flex: 1 1 100%;
		font-size: 15px;
		color: var(--ra-ink-hi);
	}
	input,
	select {
		min-height: 36px;
		padding: 4px 10px;
		font: inherit;
		font-size: 14px;
		color: var(--ra-ink-hi);
		background: var(--ra-canvas-0);
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-md);
	}
	input {
		flex: 1 1 140px;
		min-width: 0;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(144px, 1fr));
		gap: 10px;
		justify-items: center;
	}
	/* A card with EV is a line taller: the row's other cards match it. */
	li,
	.pick {
		display: flex;
	}
	.pick {
		position: relative;
		padding: 0;
		border: 0;
		background: none;
		cursor: pointer;
		border-radius: var(--ra-radius-lg);
		font: inherit;
	}
	.pick:disabled {
		cursor: not-allowed;
		opacity: 0.45;
		filter: saturate(0.5);
	}
	.pick.on {
		outline: 3px solid var(--ra-torch);
		outline-offset: 2px;
	}
	.tag {
		position: absolute;
		top: 6px;
		left: 6px;
		padding: 1px 8px;
		font-size: 11px;
		border-radius: 999px;
		color: var(--ra-canvas-0);
		background: var(--ra-ink-lo);
	}
	.tag.chosen {
		background: var(--ra-torch);
	}
	.tag.other {
		background: var(--ra-team-yellow);
	}
	.empty {
		margin: 0;
		color: var(--ra-ink-lo);
		font-size: 14px;
	}
</style>
