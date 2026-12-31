<script lang="ts">
	// Fixes to a player's account, and their suspension.
	import { Button, Input, Select } from '@rwby/design-core';
	import { notifySuccess } from '../stores/notificationStore';
	import { fmtWhen } from './events.js';
	import { fixAccount, parseWhole, type Account, type Fix, type GrantOptions } from './grants.js';

	interface Props {
		playerId: string;
		username: string;
		account: Account;
		options: GrantOptions;
		/** Called once something changed, to read the player again. */
		ondone: () => void;
	}

	let { playerId, username, account, options, ondone }: Props = $props();

	let what = $state<string>('limits/reset');
	let level = $state('');
	let hours = $state('24');
	let days = $state('7');
	let length = $state('days');
	let reason = $state('');
	let sending = $state(false);
	let error = $state<string | null>(null);

	const whole = (text: string, min: number, max: number) =>
		text.trim() !== '' && parseWhole(text, min, max) === null
			? `A whole number from ${min} to ${max.toLocaleString('en-US')}.`
			: undefined;

	// What the form asks for and the words on its button, or null while
	// something is missing.
	const fix = $derived.by((): { fix: Fix; label: string } | null => {
		switch (what) {
			case 'limits/reset':
				return { fix: { what }, label: `Reset the daily limits of ${username}` };
			case 'dungeons/refill':
				return account.dungeonsLeft < account.maxDungeons
					? { fix: { what }, label: `Refill the dungeon runs of ${username}` }
					: null;
			case 'backpack': {
				const n = parseWhole(level, 1, options.maxBackpack);
				return n === null || n === account.backpackLevel
					? null
					: { fix: { what, level: n }, label: `Set the backpack of ${username} to level ${n}` };
			}
			case 'boost': {
				const n = parseWhole(hours, 1, options.maxBoostHours);
				return n === null
					? null
					: { fix: { what, hours: n }, label: `Give ${n} h of XP boost to ${username}` };
			}
			case 'boost/end':
				return account.xpBoostUntil
					? { fix: { what: 'boost', hours: 0 }, label: `End the XP boost of ${username}` }
					: null;
			case 'suspend': {
				if (length === 'good')
					return { fix: { what, days: 0 }, label: `Suspend ${username} for good` };
				const n = parseWhole(days, 1, options.maxSuspendDays);
				return n === null
					? null
					: {
							fix: { what, days: n },
							label: `Suspend ${username} for ${n} day${n > 1 ? 's' : ''}`
						};
			}
			case 'unsuspend':
				return account.suspended ? { fix: { what }, label: `Let ${username} play again` } : null;
			default:
				return null;
		}
	});

	$effect(() => {
		void fix;
		error = null;
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (!fix || sending) return;
		sending = true;
		error = null;
		const res = await fixAccount(playerId, fix.fix, reason);
		sending = false;
		if (res.meta?.success !== true) {
			error = res.error?.message ?? 'Nothing was changed.';
			return;
		}
		notifySuccess(res.data.message);
		level = '';
		reason = '';
		ondone();
	}

	const facts = $derived([
		['Dungeon runs', `${account.dungeonsLeft} of ${account.maxDungeons}`],
		['Backpack', `level ${account.backpackLevel}`],
		['XP boost', account.xpBoostUntil ? `until ${fmtWhen(account.xpBoostUntil)}` : 'none'],
		[
			'Rewarded today',
			`${account.today.duels} duels, ${account.today.grimm} Grimm, ${account.today.arenas} arenas, ${account.today.chat} chat, ${account.today.drops} box drops`
		]
	]);
</script>

<dl class="mb-5 grid max-w-2xl gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
	{#each facts as [label, value] (label)}
		<dt class="text-ink-lo text-xs sm:pt-0.5">{label}</dt>
		<dd class="text-ink-hi">{value}</dd>
	{/each}
</dl>

<form class="flex max-w-md flex-col gap-4" onsubmit={submit}>
	<Select
		label="What"
		bind:value={what}
		options={[
			{ value: 'limits/reset', label: 'Reset daily reward limits' },
			{ value: 'dungeons/refill', label: 'Refill dungeon runs' },
			{ value: 'backpack', label: 'Set backpack level' },
			{ value: 'boost', label: 'Give XP boost' },
			{ value: 'boost/end', label: 'End XP boost' },
			{ value: 'suspend', label: 'Suspend' },
			{ value: 'unsuspend', label: 'End suspension' }
		]}
	/>

	{#if what === 'limits/reset'}
		<p class="text-ink-lo text-xs">
			Duels, Grimm fights, arenas, chat XP and box drops reward them again today.
		</p>
	{:else if what === 'dungeons/refill' && account.dungeonsLeft >= account.maxDungeons}
		<p class="text-ink-lo text-xs">They already have all their runs.</p>
	{:else if what === 'backpack'}
		<Input
			label="Level"
			inputmode="numeric"
			placeholder={String(account.backpackLevel)}
			bind:value={level}
			error={whole(level, 1, options.maxBackpack)}
		/>
	{:else if what === 'boost'}
		<Input
			label="Hours"
			inputmode="numeric"
			bind:value={hours}
			error={whole(hours, 1, options.maxBoostHours)}
		/>
		{#if account.xpBoostUntil}
			<p class="text-ink-lo text-xs">Added after the boost already running.</p>
		{/if}
	{:else if what === 'boost/end' && !account.xpBoostUntil}
		<p class="text-ink-lo text-xs">They have no boost running.</p>
	{:else if what === 'suspend'}
		<Select
			label="How long"
			bind:value={length}
			options={[
				{ value: 'days', label: 'A number of days' },
				{ value: 'good', label: 'For good' }
			]}
		/>
		{#if length === 'days'}
			<Input
				label="Days"
				inputmode="numeric"
				bind:value={days}
				error={whole(days, 1, options.maxSuspendDays)}
			/>
		{/if}
		<p class="text-ink-lo text-xs">
			They can use no command, no logged in page and no Activity, and earn nothing. They see until
			when, not the reason. Their sales stay on the market.
		</p>
	{:else if what === 'unsuspend' && !account.suspended}
		<p class="text-ink-lo text-xs">They are not suspended.</p>
	{/if}

	<Input label="Reason (optional)" placeholder="Lost to a bug" bind:value={reason} />

	{#if error}
		<p class="text-danger text-sm" role="alert">{error}</p>
	{/if}

	<div>
		<Button
			type="submit"
			variant={what === 'suspend' ? 'danger' : 'primary'}
			disabled={!fix || sending}
		>
			{sending ? 'Saving…' : (fix?.label ?? 'Nothing to do')}
		</Button>
	</div>
</form>
