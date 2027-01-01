<script lang="ts">
	import { Button, Input, Select } from '@rwby/design-core';
	import { notifySuccess } from '../stores/notificationStore';
	import BoxFields from './BoxFields.svelte';
	import CardFields from './CardFields.svelte';
	import {
		NEW_CARD,
		cardValues,
		describe,
		giveGrant,
		parseWhole,
		type BoxKind,
		type Grant,
		type GrantOptions
	} from './grants.js';

	interface Props {
		playerId: string;
		username: string;
		options: GrantOptions;
		/** Called once something was given, to read the player again. */
		ondone: () => void;
	}

	let { playerId, username, options, ondone }: Props = $props();

	const kinds: { value: Grant['what']; label: string }[] = [
		{ value: 'liens', label: 'Liens' },
		{ value: 'dust', label: 'Dust' },
		{ value: 'xp', label: 'Player XP' },
		{ value: 'boxes', label: 'Boxes' },
		{ value: 'cards', label: 'Card' },
		{ value: 'badges', label: 'Badge' },
		{ value: 'veteran-pack', label: 'Veteran pack' }
	];

	let what = $state<string>('liens');
	let amount = $state('');
	let boxes = $state('1');
	let box = $state<BoxKind | null>(null);
	let badge = $state('');
	let card = $state('');
	let values = $state({ ...NEW_CARD });
	let packSet = $state('');
	let again = $state('no');
	let reason = $state('');
	let tell = $state(false);
	let note = $state('');

	let sending = $state(false);
	let error = $state<string | null>(null);

	const cardOptions = $derived([
		{ value: '', label: 'Pick a card' },
		...options.cards.map((c) => ({ value: c.id, label: `${c.name} (${c.id})` }))
	]);

	const max = $derived(what === 'boxes' ? options.maxBoxes : options.maxAmount);
	const typed = $derived(what === 'boxes' ? boxes : amount);
	const parsed = $derived(parseWhole(typed, 1, max));
	const amountError = $derived(
		typed.trim() !== '' && parsed === null
			? `A whole number from 1 to ${max.toLocaleString('en-US')}.`
			: undefined
	);

	// The veteran pack always sends its own message.
	const telling = $derived(tell && what !== 'veteran-pack');
	const noteError = $derived(
		telling && [...note.trim()].length > options.maxNote
			? `At most ${options.maxNote} characters.`
			: undefined
	);

	// What the form describes, or null while something is missing.
	const grant = $derived.by((): Grant | null => {
		switch (what) {
			case 'veteran-pack':
				return { what, set: packSet, again: again === 'yes' };
			case 'badges':
				return badge ? { what, badge } : null;
			case 'cards': {
				const v = cardValues(values, options);
				return card && v ? { what, type: card, ...v } : null;
			}
			case 'boxes':
				return parsed !== null && box ? { what, ...box, amount: parsed } : null;
			default:
				return parsed === null ? null : { what: what as 'liens' | 'dust' | 'xp', amount: parsed };
		}
	});

	// An error is about the last try: any change to the form clears it.
	$effect(() => {
		void grant;
		void what;
		void tell;
		void note;
		error = null;
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!grant || noteError || sending) return;
		sending = true;
		error = null;
		const res = await giveGrant(
			playerId,
			grant,
			reason,
			telling ? { tell: true, note } : undefined
		);
		sending = false;
		if (res.meta?.success !== true) {
			error = res.error?.message ?? 'Nothing was given.';
			return;
		}
		notifySuccess(res.data.message);
		// An empty form cannot give the same thing twice by accident.
		amount = '';
		boxes = '1';
		badge = '';
		card = '';
		again = 'no';
		reason = '';
		tell = false;
		note = '';
		ondone();
	}
</script>

<form class="flex max-w-md flex-col gap-4" onsubmit={submit}>
	<Select label="What" bind:value={what} options={kinds} />

	{#if what === 'boxes'}
		<BoxFields {options} bind:box />
		<Input label="How many" inputmode="numeric" bind:value={boxes} error={amountError} />
	{:else if what === 'cards'}
		<Select label="Card" bind:value={card} options={cardOptions} />
		<CardFields
			type={card}
			grimm={options.cards.find((c) => c.id === card)?.grimm ?? false}
			bind:text={values}
			{options}
		/>
	{:else if what === 'badges'}
		<Select
			label="Badge"
			bind:value={badge}
			options={[
				{ value: '', label: 'Pick a badge' },
				...options.badges.map((b) => ({ value: b.id, label: b.name }))
			]}
		/>
		{#if badge === 'veteran'}
			<p class="text-ink-lo text-xs">
				This is the badge alone. The veteran pack gives the badge with its boxes and liens.
			</p>
		{/if}
	{:else if what === 'veteran-pack'}
		<p class="text-ink-lo text-xs">
			The veteran badge, 1 special box, 5 rare boxes, 10 classic boxes and 10,000 liens. The player
			gets the welcome back message.
		</p>
		<Select
			label="Team of the special box"
			bind:value={packSet}
			options={[
				{ value: '', label: 'Their v1 team, or RWBY when unknown' },
				...options.packSets.map((s) => ({ value: s, label: s }))
			]}
		/>
		<Select
			label="If they already had the pack"
			bind:value={again}
			options={[
				{ value: 'no', label: 'Do nothing' },
				{ value: 'yes', label: 'Give another one' }
			]}
		/>
	{:else}
		<Input
			label="Amount"
			inputmode="numeric"
			placeholder="500"
			bind:value={amount}
			error={amountError}
		/>
		{#if what === 'xp'}
			<p class="text-ink-lo text-xs">Levels gained this way pay their usual rewards.</p>
		{/if}
	{/if}

	<Input label="Reason (optional)" placeholder="Refund for a bug" bind:value={reason} />

	{#if what !== 'veteran-pack'}
		<label class="flex cursor-pointer items-start gap-3">
			<input type="checkbox" class="text-torch focus:ring-torch mt-1" bind:checked={tell} />
			<span class="text-sm">
				<span class="text-ink-hi block">Tell the player</span>
				<span class="text-ink-lo block text-xs">
					The bot sends them a DM saying what they got. The reason stays private.
				</span>
			</span>
		</label>
		{#if tell}
			<Input
				label="Message (optional)"
				placeholder="Thanks for playing!"
				bind:value={note}
				error={noteError}
			/>
		{/if}
	{/if}

	{#if error}
		<p class="text-danger text-sm" role="alert">{error}</p>
	{/if}

	<div>
		<Button type="submit" disabled={!grant || !!noteError || sending}>
			{#if sending}
				Giving…
			{:else if grant}
				Give {describe(grant, options)} to {username}
			{:else}
				Give to {username}
			{/if}
		</Button>
	</div>
</form>
