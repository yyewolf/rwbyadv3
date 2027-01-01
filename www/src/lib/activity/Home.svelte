<script lang="ts" module>
	export type HomeCard = { id: string; cardType: string; name: string; level: number };
	export type HomeArena = { id: string; boss: string; bossName: string; endsAt: number };
	export type HomeDuel = { id: string; names: [string, string]; turn: number };
	export type HomeExpedition = { title: string; name: string; endsAt: number };
	/** The getting started list of a new player: each step done or not. */
	export type HomeFirstSteps = { box: boolean; grimm: boolean; dungeon: boolean; mission: boolean };
	export type HomeTarget =
		| { kind: 'arena' | 'practice' | 'dungeon' | 'dungeon-practice' | 'dungeon-run' }
		| { kind: 'grimm' | 'grimm-start' }
		| { kind: 'duel'; id?: string }
		| { kind: 'collection' | 'shop' | 'missions' | 'trades' | 'boxes' | 'settings' };
</script>

<script lang="ts">
	import { Button } from '@rwby/design-core';
	import HuntPanel from '../hunt/HuntPanel.svelte';
	import Screen from './Screen.svelte';

	// The Activity's Home: every Back lands here. It shows what is live for the
	// player (their duel, their dungeon run, the guild's arena, the duels in
	// this channel) and opens every other screen.

	type Props = {
		name: string;
		card: HomeCard | null;
		/** False until the arena state answered; the live section waits on it. */
		loaded: boolean;
		arena: HomeArena | null;
		nextAt: number | null;
		/** The player's active dungeon run. */
		dungeon: { id: string } | null;
		/** The player's own open duel. */
		duel: { id: string } | null;
		/** The player's active solo Grimm fight. */
		grimm: { id: string } | null;
		/** Solo Grimm fights left today that still pay rewards. */
		grimmRewardsLeft: number;
		channelDuels: HomeDuel[];
		/** Unopened boxes, or null while unknown. */
		boxes: number | null;
		/** Real dungeon runs left. */
		dungeonsLeft: number;
		/** The player's cards out on missions and hunts. */
		expeditions: HomeExpedition[];
		/** A new player's getting started list; null once they are past it. */
		firstSteps?: HomeFirstSteps | null;
		/** Hides the getting started list for good; the list goes at once. */
		onHideSteps?: () => void;
		/** Why a start tap (a dungeon run, a Grimm fight) could not start, shown under Play. */
		startError?: string | null;
		onGo: (target: HomeTarget) => void;
	};
	let {
		name,
		card,
		loaded,
		arena,
		nextAt,
		dungeon,
		duel,
		grimm,
		grimmRewardsLeft,
		channelDuels,
		boxes,
		dungeonsLeft,
		expeditions,
		firstSteps = null,
		onHideSteps,
		startError = null,
		onGo
	}: Props = $props();

	// The relative times tick while Home stays open.
	let now = $state(Date.now());
	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 15_000);
		return () => clearInterval(t);
	});

	function relTime(unix: number): string {
		const s = Math.max(0, Math.round(unix - now / 1000));
		if (s < 60) return `${s} s`;
		const m = Math.ceil(s / 60);
		if (m < 60) return `${m} min`;
		const h = Math.floor(m / 60);
		const rem = m % 60;
		return rem ? `${h} h ${rem} min` : `${h} h`;
	}

	const live = $derived(
		!!duel || !!dungeon || !!grimm || !!arena || channelDuels.length > 0 || expeditions.length > 0
	);
	// The getting started list, in play order. Each step opens where it is
	// done; the first one not done yet is the one to do now.
	type Step = {
		key: keyof HomeFirstSteps;
		title: string;
		sub: string;
		target: HomeTarget;
		label: string;
	};
	const STEPS: Step[] = [
		{
			key: 'box',
			title: 'Open your starter box',
			sub: 'Your first card becomes your fighter.',
			target: { kind: 'boxes' },
			label: 'Open'
		},
		{
			key: 'grimm',
			title: 'Fight a Grimm',
			sub: 'A turn-based fight that pays XP and liens.',
			target: { kind: 'grimm-start' },
			label: 'Fight'
		},
		{
			key: 'dungeon',
			title: 'Run a dungeon',
			sub: 'Dungeon practice is free; a real run pays loot.',
			target: { kind: 'dungeon-run' },
			label: 'Enter'
		},
		{
			key: 'mission',
			title: 'Send a card on a mission',
			sub: 'It comes back an hour later with rewards.',
			target: { kind: 'missions' },
			label: 'Missions'
		}
	];
	// Hide takes the list away at once; the server keeps it hidden after.
	let stepsHidden = $state(false);
	const steps = $derived(stepsHidden ? null : firstSteps);
	const nextStep = $derived(steps ? STEPS.find((st) => !steps[st.key]) : undefined);
	const doneCount = $derived(steps ? STEPS.filter((st) => steps[st.key]).length : 0);
	// Every step past the box needs the fighter the box gives; a dungeon
	// run needs a use left too.
	function stepBlocked(st: Step): boolean {
		if (st.key === 'box') return false;
		if (!card) return true;
		return st.key === 'dungeon' && dungeonsLeft <= 0;
	}

	// Channel duels the player is not fighting in themselves.
	const watchable = $derived(channelDuels.filter((d) => d.id !== duel?.id));
</script>

<Screen title="Hello {name}">
	{#snippet subtitle()}
		{#if card}
			Fighting with <strong>{card.name}</strong> <span class="act-lvl">Lv {card.level}</span>
		{:else}
			<span class="warn">
				No card selected.
				<button type="button" class="act-link" onclick={() => onGo({ kind: 'collection' })}>
					Pick one
				</button>
				to fight.
			</span>
		{/if}
	{/snippet}

	{#if steps && nextStep}
		<section class="act-section" aria-label="Getting started">
			<div class="steps-head">
				<h3 class="act-label">Getting started {doneCount}/{STEPS.length}</h3>
				<button
					type="button"
					class="act-link hide"
					onclick={() => {
						stepsHidden = true;
						onHideSteps?.();
					}}
				>
					Hide
				</button>
			</div>
			<ol class="act-list">
				{#each STEPS as st (st.key)}
					{@const done = steps[st.key]}
					<li class="act-row step" class:hot={st === nextStep} class:done>
						<span class="check" aria-hidden="true">{done ? '✓' : STEPS.indexOf(st) + 1}</span>
						<span class="act-text">
							<span class="act-title">{st.title}</span>
							{#if !done}<span class="act-sub">{st.sub}</span>{/if}
						</span>
						{#if st === nextStep}
							<Button class="act-action" disabled={stepBlocked(st)} onclick={() => onGo(st.target)}>
								{st.label}
							</Button>
						{:else if done}
							<span class="act-sub">Done</span>
						{/if}
					</li>
				{/each}
			</ol>
		</section>
	{/if}

	<HuntPanel />

	{#if loaded && live}
		<section class="act-section" aria-label="Happening now">
			<h3 class="act-label">Happening now</h3>
			<ul class="act-list">
				{#if arena}
					<li class="act-row hot">
						<span class="act-text">
							<span class="act-title">{arena.bossName} is attacking</span>
							<span class="act-sub">Ends in {relTime(arena.endsAt)}</span>
						</span>
						<Button class="act-action" disabled={!card} onclick={() => onGo({ kind: 'arena' })}>
							Join
						</Button>
					</li>
				{/if}
				{#if dungeon}
					<li class="act-row gold">
						<span class="act-text">
							<span class="act-title">Your dungeon run</span>
						</span>
						<Button class="act-action" onclick={() => onGo({ kind: 'dungeon' })}>Continue</Button>
					</li>
				{/if}
				{#if grimm}
					<li class="act-row hot">
						<span class="act-text">
							<span class="act-title">Your Grimm fight</span>
						</span>
						<Button class="act-action" onclick={() => onGo({ kind: 'grimm' })}>Resume</Button>
					</li>
				{/if}
				{#if duel}
					<li class="act-row hot">
						<span class="act-text">
							<span class="act-title">Your duel is waiting</span>
						</span>
						<Button class="act-action" onclick={() => onGo({ kind: 'duel' })}>Resume</Button>
					</li>
				{/if}
				{#each watchable as d (d.id)}
					<li class="act-row">
						<span class="act-text">
							<span class="act-title">{d.names[0]} vs {d.names[1]}</span>
							<span class="act-sub">Turn {d.turn}</span>
						</span>
						<Button
							class="act-action"
							variant="ghost"
							onclick={() => onGo({ kind: 'duel', id: d.id })}
						>
							Watch
						</Button>
					</li>
				{/each}
				{#each expeditions as e (e.title + e.name)}
					<li class="act-row">
						<span class="act-text">
							<span class="act-title">{e.name}</span>
							<span class="act-sub">{e.title}, back in {relTime(e.endsAt)}</span>
						</span>
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	<section class="act-section" aria-label="Play">
		<h3 class="act-label">Play</h3>
		<div class="act-grid">
			<button
				type="button"
				class="act-tile"
				disabled={!card}
				onclick={() => onGo({ kind: 'practice' })}
			>
				<span class="act-title">Arena practice</span>
			</button>
			<button
				type="button"
				class="act-tile"
				disabled={!card}
				onclick={() => onGo({ kind: 'dungeon-practice' })}
			>
				<span class="act-title">Dungeon practice</span>
			</button>
			{#if loaded && !dungeon}
				<button
					type="button"
					class="act-tile"
					disabled={!card || dungeonsLeft <= 0}
					onclick={() => onGo({ kind: 'dungeon-run' })}
				>
					<span class="act-title">
						Dungeon run
						<span class="act-badge gold">{dungeonsLeft}</span>
					</span>
				</button>
			{/if}
			{#if loaded && !grimm}
				<button
					type="button"
					class="act-tile"
					disabled={!card}
					onclick={() => onGo({ kind: 'grimm-start' })}
				>
					<span class="act-title">
						Fight a Grimm
						<span class="act-badge">{grimmRewardsLeft}</span>
					</span>
					{#if grimmRewardsLeft <= 0}<span class="act-sub">No rewards left today</span>{/if}
				</button>
			{/if}
		</div>
		{#if startError}<p class="act-note warn">{startError}</p>{/if}
		{#if loaded && !arena && nextAt !== null}
			<p class="act-note">The next arena can appear in {relTime(nextAt)}.</p>
		{/if}
	</section>

	<section class="act-section" aria-label="Your things">
		<h3 class="act-label">Your things</h3>
		<div class="act-grid">
			<button type="button" class="act-tile" onclick={() => onGo({ kind: 'collection' })}>
				<span class="act-title">Collection</span>
				<span class="act-sub">Your cards</span>
			</button>
			<button type="button" class="act-tile" onclick={() => onGo({ kind: 'boxes' })}>
				<span class="act-title">
					Boxes
					{#if boxes}<span class="act-badge">{boxes}</span>{/if}
				</span>
				<span class="act-sub">{boxes ? 'Ready to open' : 'Loot boxes'}</span>
			</button>
			<button type="button" class="act-tile" onclick={() => onGo({ kind: 'trades' })}>
				<span class="act-title">Trades</span>
				<span class="act-sub">Offers, inbox</span>
			</button>
			<button type="button" class="act-tile" onclick={() => onGo({ kind: 'shop' })}>
				<span class="act-title">Shop</span>
				<span class="act-sub">Boxes, boosts</span>
			</button>
			<button type="button" class="act-tile" onclick={() => onGo({ kind: 'missions' })}>
				<span class="act-title">Missions</span>
				<span class="act-sub">Send cards out</span>
			</button>
			<button type="button" class="act-tile" onclick={() => onGo({ kind: 'settings' })}>
				<span class="act-title">Settings</span>
				<span class="act-sub">Sound, server</span>
			</button>
		</div>
	</section>
</Screen>

<style>
	strong {
		color: var(--ra-ink-hi);
	}
	.warn {
		color: var(--ra-team-yellow);
	}

	.steps-head {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
	}
	.hide {
		font-size: 13px;
	}
	.step {
		min-height: 52px;
	}
	.step.done {
		opacity: 0.6;
	}
	.check {
		width: 28px;
		height: 28px;
		flex-shrink: 0;
		display: grid;
		place-items: center;
		border-radius: 999px;
		border: 2px solid var(--ra-canvas-4);
		font-family: var(--ra-font-display);
		font-size: 14px;
		color: var(--ra-ink-lo);
	}
	.step.hot .check {
		border-color: var(--ra-torch);
		color: var(--ra-ink-hi);
	}
	.step.done .check {
		border-color: var(--ra-team-yellow);
		color: var(--ra-team-yellow);
	}
</style>
