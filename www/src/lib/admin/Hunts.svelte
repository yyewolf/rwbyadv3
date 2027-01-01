<script lang="ts">
	// Plans a community hunt and follows it. Once planned it runs by itself:
	// the actions here are only for when the plan was off.
	import { Button, Input, Modal } from '@rwby/design-core';
	import { parseGoals } from '../hunt/hunt.js';
	import { notifySuccess } from '../stores/notificationStore';
	import { fmtWhen } from './events.js';
	import { parseWhole, type Done } from './grants.js';
	import {
		createHunt,
		endHunt,
		getHunts,
		setHuntGoals,
		type HuntItem,
		type HuntPlan,
		type HuntsPage
	} from './hunts.js';

	let page = $state<HuntsPage | null>(null);
	let loadError = $state<string | null>(null);

	let name = $state('');
	let home = $state('');
	let picked = $state<string[]>([]);
	let goals = $state('10, 25, 50');
	let starts = $state('');
	let voteDays = $state('3');
	let huntDays = $state('7');

	let newGoals = $state('');
	let asking = $state<'create' | 'skip' | 'cancel' | null>(null);
	let sending = $state(false);
	let error = $state<string | null>(null);

	async function load() {
		const res = await getHunts();
		if (res.meta?.success !== true) {
			loadError = res.error?.message ?? 'Could not load the hunts.';
			return;
		}
		page = res.data;
		// The next hunt is most likely at the same place.
		if (home === '') home = res.data.hunts[0]?.homeGuildId ?? '';
		const open = res.data.hunts.find(isOpen);
		if (open) newGoals = open.goals.join(', ');
	}
	$effect(() => {
		load();
	});

	const isOpen = (h: HuntItem) => h.status !== 'finished' && h.status !== 'canceled';
	const current = $derived(page?.hunts.find(isOpen));
	const past = $derived(page?.hunts.filter((h) => !isOpen(h)) ?? []);

	const parsedGoals = $derived(parseGoals(goals));
	const votes = $derived(parseWhole(voteDays, 1, 30));
	const hunts = $derived(parseWhole(huntDays, 1, 30));
	const homeError = $derived(
		home.trim() !== '' && !/^\d{17,20}$/.test(home.trim()) ? 'A Discord server id.' : undefined
	);
	const plan = $derived.by((): HuntPlan | null => {
		if (!name.trim() || !home.trim() || homeError || !parsedGoals || !votes || !hunts) return null;
		if (picked.length < parsedGoals.length) return null;
		return {
			name: name.trim(),
			homeGuildId: home.trim(),
			teams: picked,
			goals: parsedGoals,
			startsAt: starts ? new Date(starts).toISOString() : undefined,
			voteHours: votes * 24,
			huntHours: hunts * 24
		};
	});

	function toggle(team: string) {
		picked = picked.includes(team) ? picked.filter((t) => t !== team) : [...picked, team];
	}

	function ask(what: typeof asking) {
		error = null;
		asking = what;
	}

	async function send(action: Promise<Done>) {
		if (sending) return;
		sending = true;
		error = null;
		const res = await action;
		sending = false;
		if (res.meta?.success !== true) {
			error = res.error?.message ?? 'Nothing was changed.';
			return;
		}
		asking = null;
		notifySuccess(res.data.message);
		await load();
	}

	function confirm() {
		if (asking === 'create' && plan) send(createHunt(plan));
		else if (current && (asking === 'skip' || asking === 'cancel')) {
			send(endHunt(current.id, asking));
		}
	}

	const PHASE = {
		scheduled: 'Planned',
		voting: 'Voting',
		hunting: 'Hunting',
		finished: 'Over',
		canceled: 'Cancelled'
	};
</script>

<header class="mb-4">
	<h1 class="font-display text-ink-hi text-xl font-bold">Community hunts</h1>
	<p class="text-ink-lo text-sm">
		Players vote for held back teams, then win arenas together to release them. Each goal releases
		one team.
	</p>
</header>

{#if loadError}
	<p class="text-danger text-sm" role="alert">{loadError}</p>
{:else if !page}
	<p class="text-ink-lo text-sm">Loading…</p>
{:else}
	{#if current}
		<section class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4" aria-label="Open hunt">
			<h2 class="font-display text-ink-hi text-lg font-semibold">
				{current.name}
				<span class="text-torch text-sm">{PHASE[current.status]}</span>
			</h2>
			<p class="text-ink-lo mt-1 text-sm">
				Vote {fmtWhen(current.startsAt)} to {fmtWhen(current.voteEndsAt)}, hunt until {fmtWhen(
					current.huntEndsAt
				)}. {current.voters} voters, {current.wins} wins.
			</p>
			<ul class="text-ink mt-3 flex flex-col gap-1 text-sm">
				{#each current.teams as team (team.name)}
					<li>
						{team.name}: {team.goal
							? team.released
								? 'released'
								: `at ${team.goal} wins`
							: `${team.share}% of voters`}
					</li>
				{/each}
			</ul>
			<form
				class="mt-4 flex max-w-md flex-wrap items-end gap-3"
				onsubmit={(e) => {
					e.preventDefault();
					const parsed = parseGoals(newGoals);
					if (parsed) send(setHuntGoals(current.id, parsed));
				}}
			>
				<Input
					label="Wins for each goal"
					bind:value={newGoals}
					error={parseGoals(newGoals) ? undefined : 'Rising numbers, like 10, 25, 50.'}
				/>
				<Button type="submit" variant="ghost" disabled={sending || !parseGoals(newGoals)}>
					Change goals
				</Button>
			</form>
			{#if error && !asking}
				<p class="text-danger mt-3 text-sm" role="alert">{error}</p>
			{/if}
			<div class="mt-4 flex flex-wrap gap-3">
				<Button variant="ghost" onclick={() => ask('skip')}>End this phase now</Button>
				<Button variant="ghost" onclick={() => ask('cancel')}>Cancel the hunt</Button>
			</div>
		</section>
	{:else}
		<section class="ra-panel-stone rounded-[var(--ra-radius-lg)] p-4" aria-label="New hunt">
			<form
				class="flex max-w-2xl flex-col gap-4 [color-scheme:dark]"
				onsubmit={(e) => {
					e.preventDefault();
					if (plan) ask('create');
				}}
			>
				<Input label="Name" placeholder="The Winter Hunt" bind:value={name} />
				<Input
					label="Home server id"
					placeholder="123456789012345678"
					inputmode="numeric"
					bind:value={home}
					error={homeError}
				/>
				<p class="text-ink-lo -mt-2 text-xs">
					It gets a boss when the hunt opens and every day after. Set its channel with /config
					channel first.
				</p>
				<fieldset>
					<legend
						class="font-display text-ink-lo mb-2 text-xs font-semibold tracking-wider uppercase"
					>
						Teams in the vote ({picked.length})
					</legend>
					<div class="grid gap-2 sm:grid-cols-2">
						{#each page.teams as team (team.name)}
							<label
								class="border-line flex cursor-pointer gap-3 rounded-[var(--ra-radius-md)] border p-3"
							>
								<input
									type="checkbox"
									class="text-torch focus:ring-torch mt-1"
									checked={picked.includes(team.name)}
									onchange={() => toggle(team.name)}
								/>
								<span class="text-sm">
									<span class="text-ink-hi block">{team.name}</span>
									<span class="text-ink-lo block text-xs">{team.cards.join(', ')}</span>
								</span>
							</label>
						{/each}
					</div>
				</fieldset>
				<Input
					label="Wins for each goal"
					bind:value={goals}
					error={parsedGoals ? undefined : 'Rising numbers, like 10, 25, 50.'}
				/>
				<div class="grid gap-4 sm:grid-cols-3">
					<Input label="Starts (now if empty)" type="datetime-local" bind:value={starts} />
					<Input
						label="Days of vote"
						inputmode="numeric"
						bind:value={voteDays}
						error={votes ? undefined : '1 to 30.'}
					/>
					<Input
						label="Days of hunt"
						inputmode="numeric"
						bind:value={huntDays}
						error={hunts ? undefined : '1 to 30.'}
					/>
				</div>
				<div>
					<Button type="submit" disabled={!plan}>Plan the hunt</Button>
				</div>
			</form>
		</section>
	{/if}

	{#if past.length > 0}
		<section class="mt-6" aria-label="Past hunts">
			<h2 class="font-display text-ink-hi mb-2 text-lg font-semibold">Past hunts</h2>
			<ul class="text-ink flex flex-col gap-1 text-sm">
				{#each past as h (h.id)}
					<li>
						{h.name}, {fmtWhen(h.startsAt)}: {PHASE[h.status].toLowerCase()}, {h.voters} voters, {h.wins}
						wins, {h.reached}/{h.goals.length} teams released
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	<Modal
		open={asking !== null}
		title={asking === 'create'
			? 'Plan this hunt?'
			: asking === 'skip'
				? 'End this phase now?'
				: 'Cancel the hunt?'}
		onclose={() => (asking = null)}
	>
		<p class="text-ink text-sm">
			{#if asking === 'create' && plan}
				{plan.teams.length} teams in the vote, {plan.goals.length} to release. It is announced in {page.servers}
				server{page.servers === 1 ? '' : 's'}{starts ? ' when it starts' : ' within a minute'}.
			{:else if asking === 'skip'}
				The next phase opens within a minute and keeps its length. Ending the hunt leaves the locked
				teams locked.
			{:else}
				Nothing more is released or announced. Teams already out stay out.
			{/if}
		</p>
		{#if error}
			<p class="text-danger mt-3 text-sm" role="alert">{error}</p>
		{/if}
		<div class="mt-4 flex flex-wrap gap-3">
			<Button disabled={sending} onclick={confirm}>{sending ? 'Sending…' : 'Yes'}</Button>
			<Button variant="ghost" onclick={() => (asking = null)}>Not now</Button>
		</div>
	</Modal>
{/if}
