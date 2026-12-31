<script lang="ts">
	// Which box: its type and, for a special one, what it yields.
	import { Select } from '@rwby/design-core';
	import type { BoxKind, BoxType, GrantOptions } from './grants.js';

	interface Props {
		options: GrantOptions;
		/** The picked kind, null while something is missing. */
		box: BoxKind | null;
	}

	let { options, box = $bindable() }: Props = $props();

	let type = $state<string>('classic');
	// What a special box is tied to, and the card or set picked for it.
	let tie = $state('any');
	let card = $state('');
	let set = $state('');

	$effect(() => {
		const plain: BoxKind = { type: type as BoxType };
		if (type !== 'special' || tie === 'any') box = plain;
		else if (tie === 'card') box = card ? { ...plain, card } : null;
		else box = set ? { ...plain, set } : null;
	});
</script>

<Select
	label="Box"
	bind:value={type}
	options={[
		{ value: 'classic', label: 'Classic' },
		{ value: 'rare', label: 'Rare' },
		{ value: 'special', label: 'Special' }
	]}
/>
{#if type === 'special'}
	<Select
		label="Yields"
		bind:value={tie}
		options={[
			{ value: 'any', label: 'Any card' },
			{ value: 'card', label: 'One card' },
			{ value: 'set', label: 'A card of a set' }
		]}
	/>
	{#if tie === 'card'}
		<Select
			label="Card"
			bind:value={card}
			options={[
				{ value: '', label: 'Pick a card' },
				...options.cards.map((c) => ({ value: c.id, label: `${c.name} (${c.id})` }))
			]}
		/>
	{:else if tie === 'set'}
		<Select
			label="Set"
			bind:value={set}
			options={[
				{ value: '', label: 'Pick a set' },
				...options.sets.map((s) => ({ value: s, label: s }))
			]}
		/>
	{/if}
{/if}
