<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { Button, GameCard, Panel, ProgressBar } from '@rwby/design-core';
	import type { ActivitySession } from '../activity/discord';
	import { getCardIconUri } from '../card';
	import ClashGlyph from './ClashGlyph.svelte';
	import Finale from './Finale.svelte';
	import MoveCard from './MoveCard.svelte';
	import { netFeed } from './feed';
	import { load, play as sfx, unlock } from '../sound';
	import MuteButton from '../sound/MuteButton.svelte';
	import { IMPACT_MS, beats, pickAfterState, prettify, type Beat, type Impact } from './reveal';
	import { crownedSide, endLine, endTitle } from './result';
	import type {
		ClashType,
		DuelChoice,
		DuelEnd,
		DuelFeed,
		DuelMessage,
		DuelState,
		DuelTurn,
		FightKind,
		TurnEvent
	} from './types';

	type Props = {
		session: ActivitySession;
		/** Spectate this duel; without it the player fights their own. */
		duelId?: string;
		/** What the screen plays: a duel, or the player's own solo Grimm fight. */
		kind?: FightKind;
		onLeave: () => void;
		/** Where the messages come from: the arena socket unless a preview hands in its own. */
		source?: DuelFeed;
	};

	let { session, duelId, kind = 'duel', onLeave, source }: Props = $props();

	let feed: DuelFeed | null = null;
	let alive = true;

	let st = $state<DuelState | null>(null);
	let mySide = $state(-1);
	// What the bars show: the state's values, moved beat by beat during a reveal.
	let hp = $state<[number, number]>([0, 0]);
	let aura = $state<[number, number]>([0, 0]);
	let picked = $state<string | null>(null);
	let errMsg = $state('');
	let closed = $state<'duelOver' | 'noDuel' | 'replaced' | 'retry' | 'other' | null>(null);
	let ended = $state<DuelEnd | null>(null);
	// Grimm only: the flee button waits for a second tap before it acts.
	let fleeArmed = $state(false);
	// The end of the fight: the arena clears ('out'), then both cards take over the screen ('finale').
	let phase = $state<'fight' | 'out' | 'finale'>('fight');
	// Bound per index from the template, so the arrays are state: Svelte only
	// tracks bind:this into reactive containers.
	let finaleCards: HTMLElement[] = $state([]);
	let now = $state(Date.now());
	let narrow = $state(false);

	// The reveal in progress.
	let revealing = $state(false);
	let stage = $state<{
		picks: [string | null, string | null];
		stunned: [boolean, boolean];
		flipped: boolean;
	} | null>(null);
	let cur = $state<Beat | null>(null);
	let clash = $state<Beat | null>(null);
	let floats = $state<[Float | null, Float | null]>([null, null]);
	let lungers: HTMLElement[] = $state([]);
	let key = 0;
	const queue: DuelMessage[] = [];

	type Float = { key: number; kind: 'dmg' | 'heal' | 'word'; text: string; statuses: string[] };

	const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
	const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

	const fighterName = (side: number) => st?.fighters[side]?.name ?? `Fighter ${side + 1}`;
	// Attack ids are all the events carry; each fighter's moves know the names.
	const moveOf = (id: string, side: number) => st?.fighters[side]?.moves.find((m) => m.id === id);
	const attackName = (id: string, side: number) =>
		moveOf(id, side)?.name ?? (id === 'semblance' ? 'Semblance' : prettify(id));
	const bonus = $derived(st?.clashBonus ?? 0);

	// Sides in screen order: the viewer's own fighter first (left, or on top when stacked).
	let grimm = $derived(kind === 'grimm');
	let first = $derived(mySide === 1 ? 1 : 0);
	let order = $derived([first, 1 - first] as const);
	let mine = $derived(mySide >= 0);
	let crowned = $derived(ended ? crownedSide(ended, kind) : -1);
	let viewer = $derived({ kind, side: mySide, fighter: fighterName });

	let lockedMine = $derived(mine && (picked !== null || !!st?.locked[mySide]));
	let remaining = $derived(st ? Math.max(0, Math.ceil((st.deadline - now) / 1000)) : 0);
	let timer = $derived(`${Math.floor(remaining / 60)}:${String(remaining % 60).padStart(2, '0')}`);
	let canPick = $derived(
		mine && !!st && st.status === 'active' && !lockedMine && !revealing && !ended && !closed
	);
	// A Grimm fight that ended while the socket was away leaves a stale state
	// behind its notice: the header stops counting it.
	let gone = $derived(grimm && closed === 'noDuel');
	// Fleeing is refused while a reveal plays, once the fight is over or the socket is gone.
	let fleeDisabled = $derived(revealing || !!ended || !!closed);

	let logText = $derived.by(() => {
		if (cur) return cur.text;
		if (ended) return '';
		if (closed === 'retry') return 'Connection lost, reconnecting…';
		if (!st) return grimm ? 'Entering the fight…' : 'Entering the duel…';
		if (st.locked[0] && st.locked[1]) return 'Both cards are down';
		if (!mine) {
			if (!st.locked[0] && !st.locked[1]) return 'The fighters are choosing';
			return `Waiting for ${fighterName(st.locked[0] ? 1 : 0)}`;
		}
		// The Grimm fight never waits for an opponent: the server resolves a pick at once.
		if (lockedMine && !grimm) return `Waiting for ${fighterName(1 - mySide)}`;
		return 'Play a card';
	});

	// The numbers land on the fighters where a screen reader can't follow, so it gets them in words.
	let spoken = $derived.by(() => {
		if (!cur) return logText;
		const what = cur.kind === 'action' ? `${fighterName(cur.side)} uses ${cur.text}` : cur.text;
		const marks = cur.impacts.map((i, side) => {
			if (!i) return '';
			const parts = [
				i.damage > 0 && `takes ${i.damage}`,
				i.heal > 0 && `recovers ${i.heal}`,
				i.dodged && 'dodges',
				i.statuses.length > 0 && `gets ${i.statuses.join(', ')}`
			].filter(Boolean);
			return parts.length ? `${fighterName(side)} ${parts.join(', ')}` : '';
		});
		return [what, ...marks].filter(Boolean).join('. ');
	});

	function setState(s: DuelState): void {
		picked = pickAfterState(picked, s.side >= 0 && s.locked[s.side]);
		fleeArmed = false;
		st = s;
		mySide = s.side;
		hp = [s.fighters[0].hp, s.fighters[1].hp];
		aura = [s.fighters[0].aura, s.fighters[1].aura];
	}

	function handle(m: DuelMessage): void {
		switch (m.t) {
			case 'welcome':
				mySide = m.side;
				closed = null;
				// A reconnect: the state that follows says what the server has locked.
				picked = null;
				return;
			case 'err':
				errMsg = m.m;
				picked = null;
				return;
		}
		if (revealing || queue.length) queue.push(m);
		else apply(m);
	}

	function apply(m: DuelMessage): void {
		if (m.t === 'closed') {
			if (!ended) closed = m.why;
		} else if (m.t === 'duel') setState(m);
		else if (m.t === 'turn') void play(m);
		else if (m.t === 'end') finish(m);
	}

	function drain(): void {
		while (alive && !revealing && queue.length) apply(queue.shift()!);
	}

	function finish(e: DuelEnd): void {
		ended = e;
		cur = null;
		clash = null;
		const mineWon = e.winner >= 0 && (!mine || e.winner === mySide);
		sfx(mineWon ? 'victory' : 'defeat');
		if (reduced()) {
			phase = 'finale';
			return;
		}
		phase = 'out';
		setTimeout(() => void takeOver(), 480);
	}

	/** The arena has faded: both cards fly from their slots to the result (FLIP), the rest of the fight is gone. */
	async function takeOver(): Promise<void> {
		if (!alive || !ended) return;
		const from = new Map<number, DOMRect>();
		for (const i of order) {
			const r = lungers[i]?.getBoundingClientRect();
			if (r) from.set(i, r);
		}
		phase = 'finale';
		await tick();
		if (!alive) return;
		for (const i of order) {
			const a = from.get(i);
			const el = finaleCards[i];
			if (!a || !el) continue;
			const b = el.getBoundingClientRect();
			const dx = a.left - b.left;
			const dy = a.top - b.top;
			el.animate(
				[
					{
						transformOrigin: 'top left',
						transform: `translate(${dx}px, ${dy}px) scale(${a.width / b.width})`
					},
					{ transformOrigin: 'top left', transform: 'none' }
				],
				{ duration: 800, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' }
			);
		}
	}

	async function play(t: DuelTurn): Promise<void> {
		if (!st) return;
		revealing = true;
		const bs = beats(t.events, { attack: attackName, fighter: fighterName });
		const picks: [string | null, string | null] = [null, null];
		const stunned: [boolean, boolean] = [false, false];
		for (const e of t.events as TurnEvent[]) {
			if (e.k === 'action' && e.a >= 0 && e.a < 2) picks[e.a] = e.atk;
			// A stunned fighter never acts, but the clash still names the card it had played.
			if (e.k === 'clash' && (e.a === 0 || e.a === 1)) {
				picks[e.a] ??= e.atk;
				picks[1 - e.a] ??= e.txt || null;
			}
			if (e.k === 'stunned' && e.a >= 0 && e.a < 2) stunned[e.a] = true;
		}
		const calm = reduced();
		stage = { picks, stunned, flipped: false };
		await sleep(calm ? 0 : 250);
		stage.flipped = true;
		sfx('card-flip');
		await sleep(calm ? 300 : 650);
		for (const b of bs) {
			if (!alive) return;
			const shown = sleep(b.durationMs);
			await show(b);
			await shown;
		}
		if (!alive) return;
		await sleep(calm ? 200 : 350);
		cur = null;
		clash = null;
		stage = null;
		revealing = false;
		drain();
	}

	/** One beat on screen: the words, the lunge, then everything it did lands together. */
	async function show(b: Beat): Promise<void> {
		cur = b;
		// The clash is settled once somebody moves: both cards stand again.
		clash = b.kind === 'clash' ? b : null;
		if (b.kind === 'clash') sfx('clash');
		if (b.kind === 'knockout') {
			sfx('down');
			hitAt(b.side);
		}
		if (b.kind === 'action') {
			lungeAt(b.side);
			if (b.attack === 'semblance') sfx('sem');
			if (!reduced()) await sleep(IMPACT_MS);
			if (!alive) return;
		}
		if (b.impacts.some((i) => i && i.damage > 0)) sfx('hit');
		b.impacts.forEach((i, side) => i && land(i, side));
	}

	function land(i: Impact, side: number): void {
		const f = st?.fighters[side];
		if (i.damage > 0) hitAt(side);
		if (i.hp) hp = setAt(hp, side, clampTo(hp[side] + i.hp, f?.mhp ?? 0));
		if (i.aura) aura = setAt(aura, side, clampTo(aura[side] + i.aura, f?.maxa ?? 0));
		floats = setAt<Float | null>(floats, side, { key: ++key, ...floatOf(i) });
	}

	/** The attacker steps toward the other fighter and back. The Web Animations API restarts cleanly on the same element. */
	function lungeAt(side: number): void {
		if (reduced()) return;
		// Phones put the viewer's fighter at the bottom, next to the hand.
		const dir = (side === order[0]) !== narrow ? 1 : -1;
		const to = narrow
			? `translate(0, ${dir * 24}px) scale(1.04)`
			: `translate(${dir * 34}px, 0) scale(1.04)`;
		lungers[side]?.animate(
			[{ transform: 'none' }, { transform: to, offset: 0.4 }, { transform: 'none' }],
			{
				duration: 520,
				easing: 'cubic-bezier(0.22, 1, 0.36, 1)'
			}
		);
	}

	function hitAt(side: number): void {
		if (reduced()) return;
		lungers[side]?.animate(
			[
				{ transform: 'none', filter: 'none' },
				{ transform: 'translateX(-6px)', filter: 'brightness(1.6) saturate(1.4)', offset: 0.2 },
				{ transform: 'translateX(6px)', offset: 0.4 },
				{ transform: 'translateX(-4px)', offset: 0.6 },
				{ transform: 'none', filter: 'none' }
			],
			{ duration: 420, easing: 'cubic-bezier(0.22, 1, 0.36, 1)' }
		);
	}

	/** One number per hit, with any status it left under it. */
	function floatOf(i: Impact): Omit<Float, 'key'> {
		const { statuses } = i;
		if (i.damage > 0) return { kind: 'dmg', text: `-${i.damage}`, statuses };
		if (i.heal > 0) return { kind: 'heal', text: `+${i.heal}`, statuses };
		return { kind: 'word', text: i.dodged ? 'Dodged' : '', statuses };
	}

	function setAt<T>(a: [T, T], i: number, v: T): [T, T] {
		const out: [T, T] = [a[0], a[1]];
		out[i] = v;
		return out;
	}
	const clampTo = (v: number, max: number) => Math.max(0, max > 0 ? Math.min(max, v) : v);

	function pick(c: DuelChoice): void {
		if (!canPick || !c.legal) return;
		errMsg = '';
		unlock();
		sfx('click');
		picked = c.id;
		feed?.pick(c.id);
	}

	function armFlee(): void {
		fleeArmed = true;
	}

	function stayFlee(): void {
		fleeArmed = false;
	}

	function confirmFlee(): void {
		fleeArmed = false;
		feed?.flee?.();
	}

	function reason(c: DuelChoice): string {
		if (c.reason === 'cooldown') return `Cooldown ${c.cd}`;
		if (c.reason === 'aura') return `Needs ${c.cost} Aura`;
		return c.reason;
	}

	/** The card a side has on the table: its pick once played, or the viewer's own the moment they choose it. */
	function played(i: number): { name: string; clash: ClashType; semblance: boolean } | null {
		const id = stage ? stage.picks[i] : i === mySide ? picked : null;
		if (!id) return null;
		return {
			name: attackName(id, i),
			clash: moveOf(id, i)?.clash ?? 'none',
			semblance: id === 'semblance'
		};
	}

	/** A small whole number reads faster as pips. */
	const pips = (v: number) => (Number.isInteger(v) && v > 0 && v <= 6 ? v : 0);

	onMount(() => {
		void load('ui', 'combat');
		const mq = matchMedia('(max-width: 479px)');
		narrow = mq.matches;
		const onMq = () => (narrow = mq.matches);
		mq.addEventListener('change', onMq);
		const tick = setInterval(() => (now = Date.now()), 250);
		// Browsers only let a page make sound after a gesture.
		const wake = () => unlock();
		window.addEventListener('pointerdown', wake);
		window.addEventListener('keydown', wake);
		feed = source ?? netFeed(session, { mode: kind, duelId });
		const stop = feed.subscribe(handle);
		return () => {
			alive = false;
			clearInterval(tick);
			mq.removeEventListener('change', onMq);
			window.removeEventListener('pointerdown', wake);
			window.removeEventListener('keydown', wake);
			stop();
		};
	});
</script>

{#snippet icon(kind: string)}
	<svg class="icon" viewBox="0 0 16 16" aria-hidden="true">
		{#if kind === 'clock'}
			<circle cx="8" cy="8.5" r="5.5" /><path d="M8 5.5v3l2 1.5M6.5 1.5h3" />
		{:else if kind === 'eye'}
			<path d="M1 8s2.6-4.5 7-4.5S15 8 15 8s-2.6 4.5-7 4.5S1 8 1 8Z" /><circle
				cx="8"
				cy="8"
				r="1.8"
			/>
		{/if}
	</svg>
{/snippet}

<div class="ra-backdrop duel" aria-label={grimm ? 'Grimm fight' : 'Duel'}>
	<!-- While a turn plays only the fighters and the table matter: the rest steps back. -->
	<div class="wrap" class:playing={revealing}>
		<header class="top">
			<span class="turn">
				{st && !gone && phase !== 'finale' ? `Turn ${st.turn}` : grimm ? 'Grimm fight' : 'Duel'}
			</span>
			{#if st && !grimm}
				<span class="watching">{@render icon('eye')} {st.watching} watching</span>
			{/if}
			<MuteButton />
		</header>

		{#if st && ended && phase === 'finale'}
			<Finale
				{ended}
				fighters={st.fighters}
				{order}
				{crowned}
				{mySide}
				title={endTitle(ended, viewer)}
				line={endLine(ended, viewer)}
				biggest={attackName(ended.recap.biggest.attack, ended.recap.biggest.side)}
				{narrow}
				bind:cards={finaleCards}
				{onLeave}
			/>
		{:else if st && !(grimm && closed === 'noDuel')}
			<section class="arena" class:clearing={phase === 'out'}>
				{#each order as i, pos (i)}
					{@const f = st.fighters[i]}
					{@const won = ended?.winner === i}
					<div
						class="slot"
						class:far={pos === 1}
						class:loser={!!ended && ended.winner >= 0 && !won}
					>
						<div class="mover">
							<div class="lunger" bind:this={lungers[i]}>
								<GameCard
									icon={getCardIconUri(f.card)}
									cutout
									name={f.name}
									rarity={f.rarity}
									level={f.level}
									size={narrow ? 'sm' : 'md'}
									style={narrow ? 'width: 6rem' : undefined}
								/>
							</div>
							{#if floats[i]}
								{#key floats[i].key}
									<span class="float {floats[i].kind}" aria-hidden="true">
										{floats[i].text}
										{#if floats[i].statuses.length}
											<small>{floats[i].statuses.join(', ')}</small>
										{/if}
									</span>
								{/key}
							{/if}
						</div>
						<div class="info">
							<div class="bar">
								<span class="label">HP</span>
								<ProgressBar value={hp[i]} max={f.mhp} variant="health" ariaLabel="{f.name} HP" />
								<span class="num">{hp[i]}<small>/{f.mhp}</small></span>
							</div>
							<div class="bar">
								<span class="label">Aura</span>
								<ProgressBar value={aura[i]} max={f.maxa} variant="xp" ariaLabel="{f.name} Aura" />
								<span class="num">{aura[i]}<small>/{f.maxa}</small></span>
							</div>
							{#if f.statuses.length}
								<div class="chips">
									{#each f.statuses as s (s.name)}
										<span class="chip" title={s.stat}>
											<i class="dot"></i>{prettify(s.name)}
											{s.strength > 0 ? s.strength : ''}
											<small>{s.turns}t</small>
										</span>
									{/each}
								</div>
							{/if}
							{#if Object.keys(f.resources).length}
								<div class="res">
									{#each Object.entries(f.resources) as [name, v] (name)}
										<span class="resource">
											{prettify(name)}
											{#if pips(v)}
												<span class="sr-only">{v}</span>
												<span class="pips" aria-hidden="true">
													{#each { length: pips(v) } as _, n (n)}<i></i>{/each}
												</span>
											{:else}
												<b>{v}</b>
											{/if}
										</span>
									{/each}
								</div>
							{/if}
						</div>
					</div>

					{#if pos === 0}
						<div class="table">
							{#if st.status === 'active' && !ended}
								<span class="clock" class:urgent={remaining <= 5} aria-label="Time left">
									{@render icon('clock')}
									{timer}
								</span>
							{/if}
							{#if !ended}
								<div class="picks">
									{#each order as j (j)}
										{@const card = played(j)}
										{@const down = !card && !stage && st.locked[j]}
										<div
											class="pick"
											class:near={j === order[0]}
											class:won={clash?.side === j}
											class:lost={!!clash && clash.side !== j}
											class:acting={cur?.kind === 'action' && cur.side === j}
											class:waiting={cur?.kind === 'action' && cur.side !== j}
											class:up={!!card && (!stage || stage.flipped || j === mySide)}
											class:held={down || !!card || !!stage}
										>
											<div class="spot">
												{#if down || card || stage}
													<div class="side ra-card-back" aria-hidden="true">
														<span class="emblem">◆</span>
													</div>
													{#if card}
														<div class="side front"><MoveCard {...card} played /></div>
													{:else if stage}
														<div class="side none" class:shown={stage.flipped}>
															{stage.stunned[j] ? 'Stunned' : 'No move'}
														</div>
													{/if}
												{/if}
											</div>
											<span class="who">
												{j === mySide ? 'You' : fighterName(j)}{#if down}<span class="sr-only">
														, locked in
													</span>{/if}
											</span>
										</div>
									{/each}
								</div>
								<p class="log" class:beat={!!cur} aria-hidden="true">
									{#key cur}<span class="words">{logText}</span>{/key}
									{#if cur?.kind === 'clash'}<small>+{bonus}% damage</small>{/if}
								</p>
								<p class="sr-only" aria-live="polite">{spoken}</p>
							{/if}
						</div>
					{/if}
				{/each}
			</section>

			{#if mine}
				<section class="moves" class:clearing={phase === 'out'} aria-label="Your moves">
					{#if errMsg}<p class="err" role="alert">{errMsg}</p>{/if}
					{#each st.choices as c (c.id)}
						<button
							type="button"
							class="move"
							class:semblance={c.id === 'semblance'}
							class:chosen={picked === c.id}
							disabled={!canPick || !c.legal}
							onclick={() => pick(c)}
						>
							<MoveCard
								name={c.name}
								clash={c.clash}
								semblance={c.id === 'semblance'}
								power={c.power}
								cost={c.cost}
								blocked={c.legal ? '' : reason(c)}
								charge={c.cost > 0 ? Math.min(1, aura[mySide] / c.cost) : 1}
							/>
						</button>
					{/each}
					{#if grimm}
						<div class="flee">
							{#if fleeArmed}
								<Button variant="ghost" disabled={fleeDisabled} onclick={confirmFlee}>
									Flee for real?
								</Button>
								<Button variant="ghost" disabled={fleeDisabled} onclick={stayFlee}>Stay</Button>
							{:else}
								<Button variant="ghost" disabled={fleeDisabled} onclick={armFlee}>Flee</Button>
							{/if}
						</div>
					{/if}
				</section>
			{:else}
				<p class="spectate" class:clearing={phase === 'out'}>
					Moves stay face down until both fighters have played.
				</p>
			{/if}

			<!-- A fighter reads what beats what on the cards; a spectator has no hand to read. -->
			<p class="legend" class:clearing={phase === 'out'}>
				{#if !mine}
					<span class="rel"><ClashGlyph kind="dash" /> Dash beats Ranged</span>
					<span class="rel"><ClashGlyph kind="ranged" /> Ranged beats Melee</span>
					<span class="rel"><ClashGlyph kind="melee" /> Melee beats Dash</span>
				{/if}
				<span class="rel">Winning a clash: +{bonus}% damage</span>
			</p>
		{:else if closed === 'noDuel'}
			<Panel class="notice">
				{#if grimm}
					<h2>No fight here</h2>
					<p>This fight has ended.</p>
				{:else}
					<h2>No duel here</h2>
					<p>This duel is not running anymore.</p>
				{/if}
				<Button onclick={onLeave}>Back</Button>
			</Panel>
		{:else if closed === 'replaced'}
			<Panel class="notice">
				<h2>Opened somewhere else</h2>
				<p>This duel is on another screen of yours now.</p>
				<Button onclick={onLeave}>Back</Button>
			</Panel>
		{:else}
			<Panel class="notice">
				<p>
					{closed === 'retry'
						? 'Reconnecting…'
						: grimm
							? 'Entering the fight…'
							: 'Entering the duel…'}
				</p>
			</Panel>
		{/if}

		{#if closed === 'retry' && st}
			<p class="err" role="status">Connection lost, reconnecting…</p>
		{:else if closed && closed !== 'noDuel' && closed !== 'replaced' && !ended && st}
			<p class="err"><Button variant="ghost" size="sm" onclick={onLeave}>Back</Button></p>
		{/if}
	</div>
</div>

<style>
	.duel {
		position: fixed;
		inset: 0;
		overflow-y: auto;
		/* At least 16px of air on every side, more under a notch or a home bar. */
		padding: max(16px, env(safe-area-inset-top)) max(16px, env(safe-area-inset-right))
			max(16px, env(safe-area-inset-bottom)) max(16px, env(safe-area-inset-left));
		box-sizing: border-box;
		font-family: var(--ra-font-body);
	}
	/* Discord's own bar lies over the top of the Activity on phones. */
	@media (max-height: 520px), (pointer: coarse) {
		.duel {
			padding-top: max(100px, calc(env(safe-area-inset-top) + 8px));
		}
	}
	.wrap {
		max-width: 920px;
		min-height: 100%;
		margin: 0 auto;
		display: flex;
		flex-direction: column;
		gap: 12px;
	}

	.top {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 16px;
		font-family: var(--ra-font-display);
		font-weight: 700;
		letter-spacing: 0.04em;
	}
	.turn {
		font-size: 1.25rem;
		color: var(--ra-ink-hi);
		margin-right: auto;
	}
	.clock {
		font: 700 1.75rem/1 var(--ra-font-display);
		font-variant-numeric: tabular-nums;
		color: var(--ra-ink-hi);
	}
	.clock .icon {
		font-size: 0.7em;
		vertical-align: 0;
		color: var(--ra-ink-lo);
	}
	.clock.urgent {
		color: var(--ra-team-red);
	}
	.watching {
		font-size: 0.85rem;
		color: var(--ra-ink-lo);
	}

	/* The fight is over: everything but the two cards fades before the takeover. */
	.arena.clearing .info,
	.arena.clearing .table,
	.moves.clearing,
	.spectate.clearing,
	.legend.clearing {
		opacity: 0;
		transition: opacity var(--ra-duration-slow) var(--ra-ease-out);
	}
	.arena.clearing .loser {
		filter: saturate(0.25) brightness(0.8);
	}

	/* Two fighters with the table between them; stacked on phones. */
	.arena {
		display: grid;
		grid-template-columns: 1fr minmax(260px, 320px) 1fr;
		align-items: start;
		gap: 12px;
		/* Whatever height is left goes around the fight, not under it. */
		margin-top: auto;
	}
	.slot {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 10px;
		min-width: 0;
	}
	.mover {
		position: relative;
	}
	.info {
		width: 100%;
		max-width: 260px;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.bar {
		display: grid;
		grid-template-columns: 2.4rem 1fr auto;
		align-items: center;
		gap: 8px;
	}
	.label {
		font-family: var(--ra-font-display);
		font-size: 0.7rem;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		color: var(--ra-ink-lo);
	}
	.num {
		font-family: var(--ra-font-mono);
		font-size: 0.85rem;
		color: var(--ra-ink-hi);
		/* Room for 999/999, so the bars of a fighter end together. */
		min-width: 6.5ch;
		text-align: right;
	}
	.num small {
		color: var(--ra-ink-faint);
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
	}
	.chip {
		font-size: 0.75rem;
		padding: 2px 8px;
		border-radius: 999px;
		background: var(--ra-canvas-3);
		border: 1px solid var(--ra-line);
		color: var(--ra-ink-hi);
	}
	.dot {
		display: inline-block;
		width: 0.5em;
		height: 0.5em;
		margin-right: 0.4em;
		border-radius: 50%;
		background: var(--ra-torch);
	}
	.res {
		display: flex;
		flex-wrap: wrap;
		gap: 4px 16px;
	}
	.resource {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		font-size: 0.8rem;
		color: var(--ra-ink);
	}
	.pips {
		display: inline-flex;
		gap: 5px;
	}
	.pips i {
		width: 8px;
		height: 8px;
		rotate: 45deg;
		background: var(--ra-rarity-rare);
	}
	.chip small {
		color: var(--ra-ink-lo);
	}
	.loser {
		transition: filter 450ms var(--ra-ease-out);
	}

	.float {
		position: absolute;
		left: 50%;
		top: 38%;
		z-index: 3;
		transform: translateX(-50%);
		font-family: var(--ra-font-display);
		font-weight: 700;
		font-size: 2rem;
		letter-spacing: 0.04em;
		/* Outlined, so it reads over any art. */
		-webkit-text-stroke: 5px var(--ra-canvas-0);
		paint-order: stroke fill;
		pointer-events: none;
		animation: float 1400ms var(--ra-ease-out) forwards;
		text-align: center;
		line-height: 1.1;
	}
	.float.dmg {
		color: var(--ra-team-red);
		font-size: 2.6rem;
	}
	.float.heal {
		color: var(--ra-success);
	}
	.float.word {
		color: var(--ra-team-white);
		font-size: 1.6rem;
	}
	.float small {
		display: block;
		font-size: 1.1rem;
		color: var(--ra-torch-bright);
	}

	/* The table: the clock, the two played cards and what is happening to them. */
	.table {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 14px;
		padding-top: 8px;
		text-align: center;
	}
	.picks {
		display: flex;
		justify-content: center;
		gap: 16px;
		width: 100%;
	}
	.pick {
		flex: 0 1 124px;
		min-width: 0;
		/* Toward the other card: the near one moves right, the far one left. */
		--toward: -1;
	}
	.pick.near {
		--toward: 1;
	}
	.spot {
		position: relative;
		height: 164px;
		border-radius: var(--ra-radius-md);
		perspective: 700px;
		transition:
			transform 320ms var(--ra-ease-out),
			filter 320ms var(--ra-ease-out);
	}
	.pick:not(.held) .spot {
		background: color-mix(in oklab, var(--ra-canvas-0) 55%, transparent);
		border: 2px dashed var(--ra-canvas-5);
		box-sizing: border-box;
	}
	.side {
		position: absolute;
		inset: 0;
		border-radius: var(--ra-radius-md);
		backface-visibility: hidden;
		transition: transform 380ms var(--ra-ease-out);
	}
	.emblem {
		font-size: 1.75rem;
		color: var(--ra-torch);
	}
	.front {
		transform: rotateY(180deg);
	}
	.pick.up .ra-card-back {
		transform: rotateY(180deg);
	}
	.pick.up .front {
		transform: none;
	}
	.none {
		display: grid;
		place-items: center;
		background: var(--ra-canvas-1);
		border: 2px solid var(--ra-line);
		font: 700 0.9rem var(--ra-font-display);
		opacity: 0;
	}
	.none.shown {
		opacity: 1;
	}
	/* The clash: the winner lands on the loser and shoves it back. */
	.pick.won {
		position: relative;
		z-index: 1;
	}
	.pick.won .spot {
		transform: translateX(calc(var(--toward) * 22px)) scale(1.1);
		transition-timing-function: var(--ra-ease-spring);
	}
	.pick.lost .spot {
		transform: translate(calc(var(--toward) * -10px), 8px) rotate(calc(var(--toward) * -6deg));
		filter: saturate(0.2) brightness(0.75);
	}
	/* Whose move this is: that card steps up, the other waits. */
	.pick.acting .spot {
		transform: scale(1.08);
	}
	.pick.waiting .spot {
		filter: brightness(0.5);
	}
	.who {
		display: block;
		margin-top: 14px;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font-size: 0.8rem;
		color: var(--ra-ink-lo);
	}
	.log {
		margin: 0;
		/* Height kept for the longest beat, so none moves the hand. */
		height: 3.4rem;
		line-height: 1.4;
		color: var(--ra-ink);
		text-wrap: balance;
	}
	.log.beat {
		font: 700 1.35rem/1.2 var(--ra-font-display);
		color: var(--ra-ink-hi);
	}
	.words {
		display: inline-block;
	}
	.log.beat .words {
		animation: words var(--ra-duration-base) var(--ra-ease-out);
	}
	.log small {
		display: block;
		font: 400 0.85rem/1.3 var(--ra-font-body);
		color: var(--ra-ink-lo);
	}

	.moves,
	.legend,
	.spectate,
	.clock {
		transition: opacity var(--ra-duration-slow) var(--ra-ease-out);
	}
	.playing .moves,
	.playing .legend,
	.playing .spectate {
		opacity: 0.25;
	}
	/* The deadline on screen belongs to the turn that just closed. */
	.playing .clock {
		opacity: 0;
	}

	/* The hand: every card has four attacks and a Semblance. */
	.moves {
		display: grid;
		grid-template-columns: repeat(5, minmax(0, 156px));
		justify-content: center;
		gap: 10px;
		padding-top: 6px;
	}
	.move {
		height: 176px;
		padding: 0;
		border: 0;
		border-radius: var(--ra-radius-md);
		background: none;
		cursor: pointer;
		transition:
			translate var(--ra-duration-fast) var(--ra-ease-out),
			opacity var(--ra-duration-base) var(--ra-ease-out);
	}
	.move:enabled:hover,
	.move:focus-visible {
		translate: 0 -8px;
	}
	.move:disabled {
		cursor: default;
	}
	/* The played card has left the hand for the table. */
	.move.chosen {
		opacity: 0.15;
	}
	/* The way out of a Grimm fight sits under the moves, quiet until tapped. */
	.flee {
		grid-column: 1 / -1;
		display: flex;
		justify-content: center;
		gap: 8px;
		margin-top: 10px;
	}
	.icon {
		display: inline-block;
		width: 1em;
		height: 1em;
		vertical-align: -0.12em;
		fill: none;
		stroke: currentColor;
		stroke-width: 1.6;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.err {
		grid-column: 1 / -1;
		margin: 0;
		text-align: center;
		color: var(--ra-team-red);
	}
	.spectate {
		margin: 0;
		text-align: center;
		color: var(--ra-ink-lo);
	}
	.legend {
		margin: 0 0 auto;
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 4px 18px;
		font-size: 0.8rem;
		color: var(--ra-ink-lo);
	}
	.rel {
		white-space: nowrap;
	}

	:global(.notice) {
		text-align: center;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 10px;
	}

	@keyframes float {
		0% {
			opacity: 0;
			translate: 0 10px;
			scale: 0.7;
		}
		12% {
			opacity: 1;
			translate: 0 0;
			scale: 1.12;
		}
		20%,
		75% {
			opacity: 1;
			translate: 0 0;
			scale: 1;
		}
		100% {
			opacity: 0;
			translate: 0 -24px;
		}
	}
	@keyframes words {
		from {
			opacity: 0;
			translate: 0 6px;
		}
	}
	/* On phones the opponent is across the table and the viewer's fighter sits by the hand. */
	@media (max-width: 479px) {
		.wrap,
		.arena {
			gap: 8px;
		}
		.arena {
			grid-template-columns: minmax(0, 1fr);
		}
		.slot {
			order: 3;
			flex-direction: row;
			gap: 12px;
		}
		.slot.far {
			order: 1;
		}
		.info {
			max-width: none;
			flex: 1;
			gap: 4px;
		}
		/* The portrait is small here: the number stays on it, clear of the name. */
		.float {
			top: 6%;
			font-size: 1.4rem;
		}
		.float.dmg {
			font-size: 1.8rem;
		}
		.float small {
			font-size: 0.95rem;
		}
		.table {
			order: 2;
			gap: 6px;
			padding-top: 0;
		}
		.clock {
			font-size: 1.25rem;
		}
		.picks {
			gap: 10px;
		}
		.pick {
			flex: 1 1 0;
		}
		.spot {
			height: 56px;
		}
		.who {
			margin-top: 6px;
			font-size: 0.75rem;
		}
		.log {
			height: 2.4rem;
			font-size: 0.85rem;
		}
		.log.beat {
			font-size: 1.05rem;
		}
		.log small {
			font-size: 0.75rem;
		}
		.moves {
			grid-template-columns: 1fr 1fr;
			gap: 8px;
			padding-top: 0;
		}
		.move {
			height: 60px;
		}
		.move.semblance {
			grid-column: 1 / -1;
		}
		.top {
			gap: 6px 12px;
		}
	}

	/* Reduced motion: numbers and bars only, no lunges, flips or slams. */
	@media (prefers-reduced-motion: reduce) {
		.log.beat .words {
			animation: none;
		}
		.float {
			animation: float-still 1400ms linear forwards;
		}
		.side,
		.spot,
		.move {
			transition: none;
		}
		.loser,
		.arena.clearing .info,
		.arena.clearing .table,
		.moves.clearing {
			transition: none;
		}
	}
	@keyframes float-still {
		0%,
		70% {
			opacity: 1;
		}
		100% {
			opacity: 0;
		}
	}
</style>
