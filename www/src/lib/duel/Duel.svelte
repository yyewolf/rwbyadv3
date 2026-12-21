<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { Button, GameCard, Panel, ProgressBar, StatBlock } from '@rwby/design-core';
	import type { ActivitySession } from '../activity/discord';
	import { getCardArtUri, getCardIconUri } from '../card';
	import { netFeed } from './feed';
	import { load, play as sfx, unlock } from '../sound';
	import MuteButton from '../sound/MuteButton.svelte';
	import { beats, pickAfterState, prettify, type Beat } from './reveal';
	import type {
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
	// The end of the fight: the arena clears ('out'), then the winner takes over the screen ('finale').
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

	type Float = { key: number; text: string; kind: string };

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
	// Who the finale crowns: a Grimm flee or timeout crowns nobody, both fighters stand like a draw.
	let crowned = $derived.by(() => {
		if (!ended) return -1;
		if (grimm && (ended.reason === 'fled' || ended.reason === 'timeout')) return -1;
		return ended.winner;
	});
	// Who stands in the finale: the winner alone, or both on a draw.
	let standing = $derived(ended ? (crowned >= 0 ? [crowned] : [...order]) : []);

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
		if (cur) return cur.kind === 'clash' ? `${fighterName(cur.side)} wins the clash` : cur.text;
		if (ended) return '';
		if (closed === 'retry') return 'Connection lost, reconnecting…';
		if (!st) return grimm ? 'Entering the fight…' : 'Entering the duel…';
		if (!mine) return `Turn ${st.turn}: the fighters are choosing`;
		// The Grimm fight never waits for an opponent: the server resolves a pick at once.
		if (lockedMine && !grimm) return 'Locked in, waiting for your opponent';
		return `Turn ${st.turn}: choose your move`;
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

	/** The arena has faded: the standing card flies from its slot to the middle and grows (FLIP), the rest of the fight is gone. */
	async function takeOver(): Promise<void> {
		if (!alive || !ended) return;
		const from = new Map<number, DOMRect>();
		for (const i of standing) {
			const r = lungers[i]?.getBoundingClientRect();
			if (r) from.set(i, r);
		}
		phase = 'finale';
		await tick();
		if (!alive) return;
		for (const i of standing) {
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
			show(b);
			await sleep(b.durationMs);
		}
		if (!alive) return;
		await sleep(calm ? 200 : 350);
		cur = null;
		clash = null;
		stage = null;
		revealing = false;
		drain();
	}

	/** One beat on screen: the bars move, the number floats, the attacker lunges. */
	function show(b: Beat): void {
		cur = b;
		key++;
		if (b.kind === 'clash') {
			clash = b;
			sfx('clash');
		}
		if (b.kind === 'action') {
			lungeAt(b.side);
			if (b.attack === 'semblance') sfx('sem');
		}
		if (b.kind === 'damage') sfx('hit');
		if (b.kind === 'knockout') sfx('down');
		if (b.kind === 'damage' || b.kind === 'knockout') hitAt(b.side);
		if (b.hp) hp = setAt(hp, b.side, clampTo(hp[b.side] + b.hp, st?.fighters[b.side].mhp ?? 0));
		if (b.aura)
			aura = setAt(aura, b.side, clampTo(aura[b.side] + b.aura, st?.fighters[b.side].maxa ?? 0));
		const f = floatOf(b);
		if (f) floats = setAt(floats, b.side, { key, ...f }) as [Float | null, Float | null];
	}

	/** The attacker steps toward the other fighter and back. The Web Animations API restarts cleanly on the same element. */
	function lungeAt(side: number): void {
		if (reduced()) return;
		const dir = side === order[0] ? 1 : -1;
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

	function floatOf(b: Beat): { text: string; kind: string } | null {
		switch (b.kind) {
			case 'damage':
				return { text: `-${b.amount ?? 0}`, kind: 'dmg' };
			case 'heal':
				return { text: `+${b.amount ?? 0}`, kind: 'heal' };
			case 'dodge':
				return { text: 'DODGE', kind: 'dodge' };
			case 'stun':
				return { text: 'STUNNED', kind: 'stun' };
			case 'status':
				return { text: b.text.replace(/^.* (?:by|off) |\s.*$/g, '') || 'status', kind: 'status' };
			case 'knockout':
				return { text: 'K.O.', kind: 'dmg' };
			default:
				return null;
		}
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

	function pickLabel(i: number): string {
		const id = stage?.picks[i];
		if (id) return attackName(id, i);
		return stage?.stunned[i] ? 'Stunned' : 'No move';
	}

	function pickClash(i: number): string {
		const id = stage?.picks[i];
		return (id && moveOf(id, i)?.clash) || '';
	}

	function endTitle(e: DuelEnd): string {
		// A Grimm fight names its end from the reason; the winner only says win or loss.
		if (grimm) {
			if (e.reason === 'win') return 'Victory';
			if (e.reason === 'loss') return 'Defeat';
			if (e.reason === 'draw') return 'Draw';
			if (e.reason === 'fled') return 'Fled';
			if (e.reason === 'timeout') return 'Timed out';
		}
		if (e.winner < 0) return 'Draw';
		if (!mine) return `${fighterName(e.winner)} wins`;
		return e.winner === mySide ? 'Victory' : 'Defeat';
	}

	let recapRows = $derived.by(() => {
		if (!ended) return [];
		const r = ended.recap;
		// Short labels so every cell is one line; the pairs read in screen order, your fighter first.
		const rows: { label: string; value: string | number }[] = [
			{ label: 'Turns', value: r.turns },
			{ label: 'Clashes won', value: `${r.clashes[order[0]]} to ${r.clashes[order[1]]}` },
			{ label: 'Damage dealt', value: `${r.damage[order[0]]} to ${r.damage[order[1]]}` },
			{
				label: 'Biggest hit',
				value:
					r.biggest.amount > 0
						? `${r.biggest.amount}, ${attackName(r.biggest.attack, r.biggest.side)}`
						: 'No hit landed'
			}
		];
		return rows;
	});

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

<!-- The glyphs are drawn: ⚔ and ➶ are missing from too many fonts. -->
{#snippet icon(kind: string)}
	<svg class="icon" viewBox="0 0 16 16" aria-hidden="true">
		{#if kind === 'melee'}
			<path d="M3 13 12 4M10 3.5h2.5V6M4.5 9.5l2 2M2.5 13.5l1.5-1.5" />
		{:else if kind === 'ranged'}
			<path d="M2 14 12 4M13.5 2.5 8.5 3.5 12.5 7.5Z" />
		{:else if kind === 'dash'}
			<path d="m3 3 5 5-5 5M9 3l5 5-5 5" />
		{:else if kind === 'semblance'}
			<path d="M8 1.5 9.6 6.4 14.5 8 9.6 9.6 8 14.5 6.4 9.6 1.5 8 6.4 6.4Z" />
		{:else if kind === 'clock'}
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
	<div class="wrap">
		<header class="top">
			<span class="turn">{st && !gone ? `Turn ${st.turn}` : grimm ? 'Grimm fight' : 'Duel'}</span>
			{#if st && st.status === 'active' && !ended && !gone}
				<span class="clock" class:urgent={remaining <= 5} aria-label="Time left">
					{@render icon('clock')}
					{timer}
				</span>
			{/if}
			{#if st && !grimm}
				<span class="watching">{@render icon('eye')} {st.watching} watching</span>
			{/if}
			<MuteButton />
		</header>

		{#if st && ended && phase === 'finale'}
			<section class="finale" class:draw={crowned < 0} aria-label="Result">
				<div class="stage">
					{#each standing as i (i)}
						{@const f = st.fighters[i]}
						<div class="fcard" class:glow={crowned >= 0} bind:this={finaleCards[i]}>
							<!-- The result screen is the duel's showcase moment: full art, like the pack reveal. -->
							<GameCard
								icon={getCardArtUri(f.card)}
								cutout
								name={f.name}
								rarity={f.rarity}
								level={f.level}
								size={crowned < 0 ? (narrow ? 'sm' : 'md') : narrow ? 'md' : 'lg'}
							/>
						</div>
					{/each}
				</div>
				<Panel
					variant="stone"
					rarity={crowned >= 0 && crowned === mySide ? 4 : undefined}
					class="endpanel"
				>
					<h2 class="endtitle" class:win={crowned === mySide}>{endTitle(ended)}</h2>
					{#if mine && crowned >= 0}<p class="winner">{fighterName(crowned)} wins</p>{/if}
					<!-- A Grimm fight's reason is the title itself, so the line would only repeat it. -->
					{#if ended.reason && !grimm}<p class="reason">{prettify(ended.reason)}</p>{/if}
					{#if ended.notes.length}
						<ul class="notes">
							{#each ended.notes as n (n)}<li>{n}</li>{/each}
						</ul>
					{/if}
					<div class="recap">
						{#each recapRows as r (r.label)}
							<StatBlock label={r.label} value={r.value} />
						{/each}
					</div>
					<Button onclick={onLeave}>Back</Button>
				</Panel>
			</section>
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
									style={narrow ? 'width: 7.25rem' : undefined}
								/>
							</div>
							{#if floats[i]}
								{#key floats[i].key}
									<span class="float {floats[i].kind}" aria-hidden="true">{floats[i].text}</span>
								{/key}
							{/if}
							<!-- The Grimm never locks in, so it never wears the marker. -->
							{#if st.locked[i] && i !== mySide && !ended && !stage && !grimm}
								<span class="lockedtag">◆ Locked in</span>
							{/if}
							{#if i === mySide}
								<span class="youtag">You</span>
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
										<StatBlock label={prettify(name)} value={v} />
									{/each}
								</div>
							{/if}
						</div>
					</div>

					{#if pos === 0}
						<div class="center" class:idle={narrow && !stage && !clash}>
							{#if clash}
								{#key clash.text}
									<div class="clash" aria-hidden="true">
										<strong>CLASH!</strong>
										<span>{clash.text}</span>
										<small>+{bonus}% damage to the winner</small>
									</div>
								{/key}
							{:else}
								<span class="vs" aria-hidden="true">VS</span>
							{/if}
							{#if !ended}
								<div class="picks">
									{#each order as j (j)}
										<div
											class="pick"
											class:flipped={stage?.flipped}
											class:locked={st.locked[j] || !!stage}
											class:empty={!st.locked[j] && !stage}
										>
											<div class="face back">{st.locked[j] || stage ? '◆' : '…'}</div>
											<div class="face front" class:stunned={stage?.stunned[j]}>
												{#if pickClash(j)}{@render icon(pickClash(j))}{/if}{pickLabel(j)}
											</div>
										</div>
									{/each}
								</div>
							{/if}
						</div>
					{/if}
				{/each}
			</section>

			{#if !ended && (!narrow || revealing)}
				<Panel variant="void" class="logpanel" aria-live="polite">
					<p class="log" class:beat={!!cur}>{logText}</p>
				</Panel>
			{/if}

			{#if mine}
				<section class="moves" class:clearing={phase === 'out'} aria-label="Your moves">
					{#if lockedMine && !grimm && !revealing && !ended}
						<p class="locked">Locked in, waiting</p>
					{/if}
					{#if errMsg}<p class="err" role="alert">{errMsg}</p>{/if}
					{#each st.choices as c (c.id)}
						<Button
							variant={c.id === 'semblance' ? 'primary' : 'ghost'}
							disabled={!canPick || !c.legal}
							class="move {picked === c.id ? 'chosen' : ''}"
							onclick={() => pick(c)}
						>
							<span class="mname">
								<span class="mico">
									{@render icon(c.id === 'semblance' ? 'semblance' : c.clash)}
								</span>
								{c.name}
							</span>
							<span class="mmeta">
								{#if !c.legal}
									<em>{reason(c)}</em>
								{:else}
									{#if c.power > 0}<span>Power {c.power}</span>{/if}
									{#if c.cost > 0}<span>{c.cost} Aura</span>{/if}
									{#if c.cd > 0}<span>CD {c.cd}</span>{/if}
								{/if}
							</span>
						</Button>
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
					Spectating. Moves are hidden until both fighters lock in.
				</p>
			{/if}

			<div class="legend" class:clearing={phase === 'out'}>
				<div class="rels">
					<span class="rel">{@render icon('dash')} Dash &gt; {@render icon('ranged')} Ranged</span>
					<span class="rel">
						{@render icon('ranged')} Ranged &gt; {@render icon('melee')} Melee
					</span>
					<span class="rel">{@render icon('melee')} Melee &gt; {@render icon('dash')} Dash</span>
				</div>
				<small>The winner of a clash deals +{bonus}%.</small>
			</div>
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
		font-family: var(--ra-font-mono);
		color: var(--ra-torch);
	}
	.clock.urgent {
		color: var(--ra-team-red);
	}
	.watching {
		font-size: 0.85rem;
		color: var(--ra-ink-lo);
	}

	/* The fight is over: everything but the standing card fades before the takeover. */
	.arena.clearing .info,
	.arena.clearing .center,
	.arena.clearing .youtag,
	.moves.clearing,
	.spectate.clearing,
	.legend.clearing {
		opacity: 0;
		transition: opacity var(--ra-duration-slow) var(--ra-ease-out);
	}
	.arena.clearing .loser {
		opacity: 0;
		filter: saturate(0) brightness(0.7);
	}

	/* Two fighters facing each other, the clash between them; stacked on phones. */
	.arena {
		display: grid;
		grid-template-columns: 1fr minmax(150px, 220px) 1fr;
		align-items: start;
		gap: 12px;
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
		min-width: 4.2ch;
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
		gap: 16px;
	}
	.chip small {
		color: var(--ra-ink-lo);
	}
	.youtag,
	.lockedtag {
		position: absolute;
		top: 8px;
		left: 8px;
		z-index: 2;
		padding: 2px 8px;
		border-radius: 999px;
		font-family: var(--ra-font-display);
		font-size: 0.7rem;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		background: color-mix(in oklab, var(--ra-canvas-0) 80%, transparent);
		border: 1px solid var(--ra-line);
		color: var(--ra-ink-hi);
	}
	.youtag {
		border-color: var(--ra-torch-dim);
		color: var(--ra-torch-bright);
	}
	.lockedtag {
		left: auto;
		right: 8px;
		border-color: var(--ra-torch);
		color: var(--ra-torch);
	}
	.loser {
		transition:
			opacity 450ms var(--ra-ease-out),
			filter 450ms var(--ra-ease-out);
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
		text-shadow:
			0 2px 0 var(--ra-canvas-0),
			0 0 12px var(--ra-canvas-0);
		pointer-events: none;
		animation: float 900ms var(--ra-ease-out) forwards;
	}
	.float.dmg {
		color: var(--ra-team-red);
		font-size: 2.6rem;
	}
	.float.heal {
		color: var(--ra-success);
	}
	.float.dodge {
		color: var(--ra-team-white);
	}
	.float.stun,
	.float.status {
		color: var(--ra-torch-bright);
		font-size: 1.4rem;
	}

	.center {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: flex-start;
		gap: 10px;
		padding-top: 24px;
		min-height: 160px;
		text-align: center;
	}
	.vs {
		font-family: var(--ra-font-display);
		font-size: 1.6rem;
		font-weight: 700;
		color: var(--ra-ink-faint);
		letter-spacing: 0.2em;
	}
	.clash {
		display: flex;
		flex-direction: column;
		gap: 2px;
		animation: slam 420ms var(--ra-ease-spring);
	}
	.clash strong {
		font-family: var(--ra-font-display);
		font-size: 1.8rem;
		letter-spacing: 0.08em;
		color: var(--ra-torch-bright);
		text-shadow: 0 0 18px color-mix(in oklab, var(--ra-torch) 60%, transparent);
	}
	.clash span {
		color: var(--ra-ink-hi);
		font-weight: 600;
	}
	.clash small {
		color: var(--ra-torch);
	}
	.picks {
		display: flex;
		gap: 8px;
		width: 100%;
		justify-content: center;
	}
	.pick {
		position: relative;
		flex: 1;
		max-width: 112px;
		height: 52px;
		perspective: 500px;
	}
	.face {
		position: absolute;
		inset: 0;
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 4px;
		padding: 2px 6px;
		border-radius: var(--ra-radius-md);
		border: 1px solid var(--ra-line);
		font-size: 0.78rem;
		line-height: 1.15;
		font-weight: 600;
		backface-visibility: hidden;
		transition: transform 380ms var(--ra-ease-out);
	}
	.face.back {
		background: repeating-linear-gradient(
			135deg,
			var(--ra-canvas-3) 0 6px,
			var(--ra-canvas-2) 6px 12px
		);
		color: var(--ra-torch);
		font-size: 1.2rem;
	}
	.pick.empty .face.back {
		background: transparent;
		border-style: dashed;
		color: var(--ra-ink-faint);
	}
	.face.front {
		background: var(--ra-canvas-3);
		color: var(--ra-ink-hi);
		transform: rotateY(180deg);
	}
	.face.front.stunned {
		color: var(--ra-torch-bright);
	}
	.pick.flipped .face.back {
		transform: rotateY(180deg);
	}
	.pick.flipped .face.front {
		transform: rotateY(0);
	}

	:global(.logpanel) {
		padding: 10px 14px;
	}
	.log {
		margin: 0;
		min-height: 1.5em;
		text-align: center;
		color: var(--ra-ink);
	}
	.log.beat {
		color: var(--ra-ink-hi);
		font-weight: 600;
	}

	.moves {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
		gap: 8px;
	}
	.moves :global(.move) {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 2px;
		text-align: left;
		padding-block: 10px;
		height: auto;
		min-height: 3.4rem;
	}
	.moves :global(.move.chosen) {
		outline: 2px solid var(--ra-torch);
	}
	/* The way out of a Grimm fight sits under the moves, quiet until tapped. */
	.flee {
		grid-column: 1 / -1;
		display: flex;
		justify-content: center;
		gap: 8px;
	}
	.mname {
		font-family: var(--ra-font-display);
		font-weight: 700;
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
	.legend .icon,
	.top .icon {
		color: var(--ra-torch);
	}
	.mico {
		display: inline-block;
		width: 1.2em;
		text-align: center;
	}
	.mmeta {
		display: flex;
		flex-wrap: wrap;
		gap: 4px 10px;
		font-size: 0.75rem;
		font-weight: 500;
		opacity: 0.85;
	}
	.mmeta em {
		font-style: normal;
		color: var(--ra-ink-lo);
	}
	.locked {
		grid-column: 1 / -1;
		margin: 0;
		text-align: center;
		color: var(--ra-torch);
		font-family: var(--ra-font-display);
		font-weight: 700;
		letter-spacing: 0.04em;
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
		margin: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 4px;
		font-size: 0.78rem;
		color: var(--ra-ink-lo);
	}
	.rels {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 4px 12px;
	}
	/* Each relation wraps as a whole, never mid-chain. */
	.rel {
		white-space: nowrap;
	}
	.legend small {
		text-align: center;
	}

	.finale {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 20px;
		padding-block: 8px;
	}
	.stage {
		display: flex;
		justify-content: center;
		gap: 16px;
	}
	.fcard {
		position: relative;
		border-radius: var(--ra-radius-lg);
	}
	.fcard.glow {
		box-shadow:
			0 0 0 1px var(--ra-torch-dim),
			0 0 48px color-mix(in oklab, var(--ra-torch) 45%, transparent);
		animation: glow 2.4s ease-in-out infinite alternate;
	}
	.finale.draw .fcard {
		filter: saturate(0.6);
	}
	.finale :global(.endpanel) {
		width: 100%;
		max-width: 520px;
		box-sizing: border-box;
	}
	.winner {
		margin: 0;
		font-family: var(--ra-font-display);
		font-weight: 700;
		letter-spacing: 0.04em;
		color: var(--ra-ink-hi);
	}
	:global(.endpanel) {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 10px;
		text-align: center;
	}
	.endtitle {
		margin: 0;
		font-family: var(--ra-font-display);
		font-size: 2rem;
		letter-spacing: 0.06em;
		color: var(--ra-ink-hi);
	}
	.endtitle.win {
		color: var(--ra-torch-bright);
		animation: slam 600ms var(--ra-ease-spring);
	}
	.reason {
		margin: 0;
		color: var(--ra-ink-lo);
	}
	.notes {
		margin: 0;
		padding: 0;
		list-style: none;
		color: var(--ra-torch);
	}
	.recap {
		display: grid;
		grid-template-columns: 1fr 1fr;
		align-items: start;
		gap: 12px 16px;
		width: 100%;
		text-align: left;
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
		20% {
			opacity: 1;
			scale: 1.15;
		}
		100% {
			opacity: 0;
			translate: 0 -48px;
		}
	}
	@keyframes glow {
		to {
			box-shadow:
				0 0 0 1px var(--ra-torch),
				0 0 72px color-mix(in oklab, var(--ra-torch) 60%, transparent);
		}
	}
	@keyframes slam {
		0% {
			transform: scale(1.7);
			opacity: 0;
		}
		100% {
			transform: scale(1);
			opacity: 1;
		}
	}

	/* On phones each fighter is a row, the viewer's on top. */
	@media (max-width: 479px) {
		.center.idle {
			display: none;
		}
		.arena {
			grid-template-columns: 1fr;
			gap: 8px;
		}
		.slot {
			flex-direction: row;
			align-items: center;
			gap: 12px;
		}
		.info {
			max-width: none;
			flex: 1;
		}
		.center {
			padding-top: 0;
			min-height: 0;
			flex-direction: row;
			justify-content: center;
			flex-wrap: wrap;
			gap: 12px;
		}
		.arena .center {
			order: 0;
		}
		.moves {
			grid-template-columns: 1fr 1fr;
			gap: 8px;
		}
		/* An odd last move takes the full row so no button is a stray half. */
		.moves :global(button:last-of-type:nth-of-type(odd)) {
			grid-column: 1 / -1;
		}
		.top {
			gap: 6px 12px;
		}
		.moves :global(.move) {
			padding-block: 6px;
			min-height: 2.9rem;
		}
		.info {
			gap: 4px;
		}
		.wrap {
			gap: 8px;
		}
	}

	/* Reduced motion: numbers and bars only, no lunges, flips or slams. */
	@media (prefers-reduced-motion: reduce) {
		.clash,
		.endtitle.win,
		.fcard.glow {
			animation: none;
		}
		.float {
			animation: float-still 900ms linear forwards;
		}
		.face {
			transition: none;
		}
		.loser,
		.arena.clearing .info,
		.arena.clearing .center,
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
