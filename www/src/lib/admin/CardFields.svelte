<script lang="ts">
	// The values a card is made of, with the stats they add up to. The stats
	// come from the server, which owns the formula.
	import { Input, Select, tierName } from '@rwby/design-core';
	import { debounce } from '../../utils/debounce.js';
	import {
		cardValues,
		getCardStats,
		parseCard,
		type CardStats,
		type CardText,
		type CardValues,
		type GrantOptions
	} from './grants.js';

	interface Props {
		/** The card type id; "" before one is picked, which shows no stats. */
		type: string;
		grimm: boolean;
		text: CardText;
		options: GrantOptions;
	}

	let { type, grimm, text = $bindable(), options }: Props = $props();

	const parsed = $derived(parseCard(text, options));
	const values = $derived(cardValues(text, options));
	const wrong = (value: number | null, rule: string) => (value === null ? rule : undefined);

	let stats = $state<CardStats | null>(null);
	let seq = 0;
	const preview = debounce(async (type: string, values: CardValues) => {
		const mine = ++seq;
		const res = await getCardStats(type, values);
		if (mine === seq) stats = res.meta?.success === true ? res.data : null;
	}, 200);

	$effect(() => {
		if (type && values) preview(type, values);
	});

	const shown: [keyof CardStats, string][] = [
		['health', 'Health'],
		['aura', 'Aura'],
		['armor', 'Armor'],
		['damage', 'Damage'],
		['healing', 'Healing'],
		['speed', 'Speed']
	];
</script>

<Select
	label="Rarity"
	bind:value={text.rarity}
	options={[0, 1, 2, 3, 4, 5].map((r) => ({ value: String(r), label: tierName(r, grimm) }))}
/>
<div class="grid grid-cols-2 gap-4">
	<Input
		label="Level"
		inputmode="numeric"
		bind:value={text.level}
		error={wrong(parsed.level, `1 to ${options.maxLevel}`)}
	/>
	<Input
		label="IV (%)"
		inputmode="decimal"
		bind:value={text.iv}
		error={wrong(parsed.iv, '0 to 100')}
	/>
	<Input
		label="EV"
		inputmode="decimal"
		bind:value={text.ev}
		error={wrong(parsed.ev, `0 to ${options.maxEv}`)}
	/>
	<Select
		label="Buffs"
		bind:value={text.buffs}
		options={Array.from({ length: options.maxBuffs + 1 }, (_, n) => ({
			value: String(n),
			label: String(n)
		}))}
	/>
</div>

{#if type && stats && values}
	<dl
		class="border-line grid grid-cols-3 gap-x-4 gap-y-1 rounded-[var(--ra-radius-md)] border px-3 py-2 text-sm"
		aria-label="Resulting stats"
	>
		{#each shown as [key, label] (key)}
			<div>
				<dt class="text-ink-lo text-xs">{label}</dt>
				<dd class="text-ink-hi font-mono tabular-nums">{stats[key].toLocaleString('en-US')}</dd>
			</div>
		{/each}
	</dl>
{/if}
