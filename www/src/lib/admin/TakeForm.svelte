<script lang="ts">
	import { Button, Input, Select } from '@rwby/design-core';
	import { notifySuccess } from '../stores/notificationStore';
	import type { PlayerDetail } from './api.js';
	import {
		boxTie,
		describe,
		getShelf,
		parseWhole,
		takeBack,
		type Boxes,
		type GrantOptions,
		type Take
	} from './grants.js';

	interface Props {
		player: PlayerDetail;
		options: GrantOptions;
		/** Called once something was taken, to read the player again. */
		ondone: () => void;
	}

	let { player, options, ondone }: Props = $props();

	let what = $state<string>('liens');
	let amount = $state('');
	// The picked shelf row, by its place in the shelf.
	let kind = $state('');
	let badge = $state('');
	let reason = $state('');

	let shelf = $state<Boxes[] | null>(null);
	let sending = $state(false);
	let error = $state<string | null>(null);

	async function loadShelf() {
		const res = await getShelf(player.profile.id);
		if (res.meta?.success === true) shelf = res.data;
		else error = res.error?.message ?? 'Could not load the boxes.';
	}

	$effect(() => {
		if (what === 'boxes') loadShelf();
	});

	const row = $derived(kind === '' ? undefined : shelf?.[Number(kind)]);
	// Only badges an admin gives: earned ones come back by playing.
	const held = $derived(options.badges.filter((b) => player.badges.some((h) => h.id === b.id)));

	const max = $derived(
		what === 'boxes'
			? Math.min(row?.amount ?? options.maxBoxes, options.maxBoxes)
			: what === 'dust'
				? player.balances.dust
				: player.balances.liens
	);
	const parsed = $derived(parseWhole(amount, 1, max));
	const amountError = $derived(
		amount.trim() !== '' && parsed === null
			? max < 1
				? 'They have none left.'
				: `A whole number from 1 to ${max.toLocaleString('en-US')}.`
			: undefined
	);

	const take = $derived.by((): Take | null => {
		if (what === 'badges') return badge ? { what, badge } : null;
		if (parsed === null) return null;
		if (what === 'boxes') return row ? { what, ...row, amount: parsed } : null;
		return { what: what as 'liens' | 'dust', amount: parsed };
	});

	$effect(() => {
		void take;
		void what;
		error = null;
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!take || sending) return;
		sending = true;
		error = null;
		const res = await takeBack(player.profile.id, take, reason);
		sending = false;
		if (res.meta?.success !== true) {
			error = res.error?.message ?? 'Nothing was taken.';
			return;
		}
		notifySuccess(res.data.message);
		amount = '';
		kind = '';
		badge = '';
		reason = '';
		if (what === 'boxes') loadShelf();
		ondone();
	}
</script>

<form class="flex max-w-md flex-col gap-4" onsubmit={submit}>
	<Select
		label="What"
		bind:value={what}
		options={[
			{ value: 'liens', label: 'Liens' },
			{ value: 'dust', label: 'Dust' },
			{ value: 'boxes', label: 'Boxes' },
			{ value: 'badges', label: 'Badge' }
		]}
	/>

	{#if what === 'badges'}
		{#if held.length === 0}
			<p class="text-ink-lo text-sm">They have no badge that can be taken back.</p>
		{:else}
			<Select
				label="Badge"
				bind:value={badge}
				options={[
					{ value: '', label: 'Pick a badge' },
					...held.map((b) => ({ value: b.id, label: b.name }))
				]}
			/>
		{/if}
	{:else if what === 'boxes' && shelf?.length === 0}
		<p class="text-ink-lo text-sm">They have no unopened boxes.</p>
	{:else}
		{#if what === 'boxes'}
			<Select
				label="Box"
				bind:value={kind}
				options={[
					{ value: '', label: shelf ? 'Pick a box' : 'Loading…' },
					...(shelf ?? []).map((b, i) => {
						const tie = boxTie(b, options);
						return { value: String(i), label: `${b.amount} × ${b.type}${tie ? ` (${tie})` : ''}` };
					})
				]}
			/>
		{/if}
		<Input
			label={what === 'boxes' ? 'How many' : 'Amount'}
			inputmode="numeric"
			bind:value={amount}
			error={amountError}
		/>
	{/if}

	<Input label="Reason (optional)" placeholder="Given by mistake" bind:value={reason} />

	{#if error}
		<p class="text-danger text-sm" role="alert">{error}</p>
	{/if}

	<div>
		<Button type="submit" variant="danger" disabled={!take || sending}>
			{#if sending}
				Taking…
			{:else if take}
				Take {describe(take, options)} from {player.profile.username}
			{:else}
				Take from {player.profile.username}
			{/if}
		</Button>
	</div>
</form>
