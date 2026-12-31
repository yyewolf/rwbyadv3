<script lang="ts">
	// The same gift for every player, behind a confirmation that says how
	// many get it.
	import { Button, Input, Modal, Select } from '@rwby/design-core';
	import { notifySuccess } from '../stores/notificationStore';
	import BoxFields from './BoxFields.svelte';
	import {
		describe,
		getGrantOptions,
		getRecipients,
		giveEveryone,
		parseWhole,
		type BoxKind,
		type Gift,
		type GrantOptions,
		type Recipients
	} from './grants.js';

	let options = $state<GrantOptions | null>(null);
	let loadError = $state<string | null>(null);

	let who = $state('0');
	let what = $state<string>('liens');
	let amount = $state('');
	let box = $state<BoxKind | null>(null);
	let reason = $state('');

	let to = $state<Recipients | null>(null);
	let confirming = $state(false);
	let sending = $state(false);
	let error = $state<string | null>(null);

	let seq = 0;
	async function count(activeDays: number) {
		const mine = ++seq;
		to = null;
		const res = await getRecipients(activeDays);
		if (mine !== seq) return;
		if (res.meta?.success === true) to = res.data;
		else loadError = res.error?.message ?? 'Could not count the players.';
	}

	$effect(() => {
		getGrantOptions().then((res) => {
			if (res.meta?.success === true) options = res.data;
			else loadError = res.error?.message ?? 'Could not load what can be given.';
		});
	});
	$effect(() => {
		count(Number(who));
	});

	const max = $derived((what === 'boxes' ? options?.maxGiftBoxes : options?.maxGiftAmount) ?? 0);
	const parsed = $derived(parseWhole(amount, 1, max));
	const amountError = $derived(
		amount.trim() !== '' && parsed === null
			? `A whole number from 1 to ${max.toLocaleString('en-US')}.`
			: undefined
	);
	const gift = $derived.by((): Gift | null => {
		if (parsed === null) return null;
		if (what === 'boxes') return box ? { what, ...box, amount: parsed } : null;
		return { what: what as 'liens' | 'dust', amount: parsed };
	});
	const players = $derived(
		to ? `${to.players.toLocaleString('en-US')} player${to.players === 1 ? '' : 's'}` : ''
	);

	function ask(e: SubmitEvent) {
		e.preventDefault();
		if (!gift || !to?.players) return;
		error = null;
		confirming = true;
	}

	async function give() {
		if (!gift || !to || sending) return;
		sending = true;
		error = null;
		const res = await giveEveryone(to.id, Number(who), gift, reason);
		sending = false;
		if (res.meta?.success !== true) {
			error = res.error?.message ?? 'Nothing was given.';
			return;
		}
		notifySuccess(res.data.message);
		confirming = false;
		amount = '';
		reason = '';
		// A new count comes with a new id: the next gift is another one.
		count(Number(who));
	}
</script>

<header class="mb-4">
	<h1 class="font-display text-ink-hi text-xl font-bold">Give to everyone</h1>
	<p class="text-ink-lo text-sm">
		Each player gets the full amount. It cannot be taken back in one go.
	</p>
</header>

<section class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4" aria-label="Gift">
	{#if loadError}
		<p class="text-danger text-sm" role="alert">{loadError}</p>
	{:else if !options}
		<p class="text-ink-lo text-sm">Loading…</p>
	{:else}
		<form class="flex max-w-md flex-col gap-4" onsubmit={ask}>
			<Select
				label="Who"
				bind:value={who}
				options={[
					{ value: '0', label: 'Everyone' },
					{ value: '7', label: 'Played in the last 7 days' },
					{ value: '30', label: 'Played in the last 30 days' }
				]}
			/>
			<Select
				label="What"
				bind:value={what}
				options={[
					{ value: 'liens', label: 'Liens' },
					{ value: 'dust', label: 'Dust' },
					{ value: 'boxes', label: 'Boxes' }
				]}
			/>
			{#if what === 'boxes'}
				<BoxFields {options} bind:box />
			{/if}
			<Input
				label={what === 'boxes' ? 'How many each' : 'Amount each'}
				inputmode="numeric"
				bind:value={amount}
				error={amountError}
			/>
			<Input label="Reason (optional)" placeholder="Sorry for the outage" bind:value={reason} />
			<p class="text-ink-lo text-xs">Players see it in their balance; the bot sends no message.</p>
			<div>
				<Button type="submit" disabled={!gift || !to?.players}>
					{#if !to}
						Counting players…
					{:else if gift}
						Give {describe(gift, options)} to {players}
					{:else}
						Give to {players}
					{/if}
				</Button>
			</div>
		</form>

		<Modal open={confirming} title="Give to everyone?" onclose={() => (confirming = false)}>
			{#if gift}
				<p class="text-ink text-sm">
					{players} get {describe(gift, options)} each{what === 'boxes' || !to
						? '.'
						: `, ${(gift.amount * to.players).toLocaleString('en-US')} ${what} in total.`} It cannot be
					taken back in one go.
				</p>
			{/if}
			{#if error}
				<p class="text-danger mt-3 text-sm" role="alert">{error}</p>
			{/if}
			<div class="mt-4 flex flex-wrap gap-3">
				<Button disabled={sending} onclick={give}>{sending ? 'Giving…' : 'Give it'}</Button>
				<Button variant="ghost" onclick={() => (confirming = false)}>Not now</Button>
			</div>
		</Modal>
	{/if}
</section>
