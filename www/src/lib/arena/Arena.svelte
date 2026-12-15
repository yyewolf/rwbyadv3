<script lang="ts">
	import { palette, loadCanvasFonts } from '@rwby/design-core';
	import { onMount } from 'svelte';
	import type { ActivitySession } from '../activity/discord';
	import { load, play, unlock } from '../sound';
	import { NewIds, eventSound } from '../sound/combat';
	import MuteButton from '../sound/MuteButton.svelte';
	import {
		ArenaNet,
		type EndMsg,
		type Event as ArenaEvent,
		type PlayerSnap,
		type RosterEntry,
		type ServerMessage,
		type Skill,
		type Snapshot
	} from './net';
	import {
		DASH,
		Prediction,
		ROLL,
		arenaCollide,
		type CollideWorld,
		type DisplayEntity
	} from './predict';
	import { InputController } from './input';
	import { Renderer, type BossDisplay, type FloatText, type Fx, type RenderState } from './draw';

	let {
		session,
		mode,
		onLeave
	}: { session: ActivitySession; mode: 'arena' | 'practice'; onLeave: () => void } = $props();

	// ---------------------------------------------------------------- HUD
	type MeHud = {
		hp: number;
		mhp: number;
		au: number;
		mau: number;
		dn: number;
		cds: number[];
		rcd: number;
		ch: number;
	};
	type PartyEntry = {
		id: number;
		me: boolean;
		name: string;
		card: string;
		hp: number;
		mhp: number;
		dl: number;
		down: boolean;
	};
	type EndRow = { name: string; dl: number; liens: number | null; top: boolean };

	let hud = $state({
		joined: false,
		bossName: 'Grimm',
		bossHp: 0,
		bossMaxHp: 1,
		bossRage: false,
		timeLeft: 0,
		me: null as MeHud | null,
		party: [] as PartyEntry[],
		endTitle: '',
		endText: '',
		rows: [] as EndRow[]
	});
	let skills = $state<Skill[]>([]);
	let overlay = $state<{ title: string; body: string; back?: boolean } | null>({
		title: 'Joining the arena…',
		body: ''
	});
	// The arena's end screen: once the server's end message arrived its
	// banner and shares stay pinned, and 4010 (the arena is over) adds the
	// Back button that returns to the Activity's lobby.
	let ended = $state(false);
	let arenaOver = $state(false);
	let debug = $state('');

	const kindIcon: Record<string, string> = { melee: 'melee', ranged: 'shot', dash: 'dash' };

	function skillCd(i: number): number {
		const cd = hud.me?.cds[i] ?? 0;
		return cd > 0 ? cd / (skills[i]?.cd || 1) : 0;
	}
	function skillCdText(i: number): string {
		const cd = hud.me?.cds[i] ?? 0;
		return cd > 0.05 ? cd.toFixed(1) : '';
	}
	function rollCd(): number {
		return (hud.me?.rcd ?? 0) / ROLL_CD;
	}
	function rollCdText(): string {
		const r = hud.me?.rcd ?? 0;
		return r > 0.05 ? r.toFixed(1) : '';
	}
	function semCh(): number {
		return (hud.me?.ch ?? 0) / SEM_FULL;
	}
	function semReady(): boolean {
		return (hud.me?.ch ?? 0) >= SEM_FULL;
	}
	function semText(): string {
		const ch = hud.me?.ch ?? 0;
		return ch >= SEM_FULL ? '' : `${Math.floor(ch)}%`;
	}
	function hpFrac(hp: number, mhp: number): number {
		return mhp > 0 ? hp / mhp : 0;
	}
	const fmtTime = (s: number) =>
		`${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;

	// ---------------------------------------------------------------- game
	// World constants and the whole fight state are plain values: only the
	// canvas reads them, at 60 fps, so they stay out of Svelte's reactivity.
	let viewEl: HTMLCanvasElement | null = null;
	let renderer: Renderer | null = null;
	let input: InputController | null = null;
	let net: ArenaNet | null = null;
	let raf = 0;

	let W = 960;
	let H = 640;
	let WALL = 24;
	let PR = 12;
	let SPEED = 160;
	let ROLL_CD = 2.5;
	let SEM_FULL = 100;
	let PILLARS: { p: { X: number; Y: number }; r: number }[] = [];

	let meId = 0;
	let snap: Snapshot | null = null;
	let phase = 'fight';
	// Sound: each Grimm snarls once per telegraph id, and the boss enters once
	// per welcome — on the first snapshot after it, when the fight is visible.
	const telegraphIds = new NewIds();
	let bossEnter = false;
	const ents = new Map<number, DisplayEntity>();
	const roster = new Map<number, RosterEntry>();
	const partyData = new Map<number, Omit<PartyEntry, 'id' | 'me'>>();
	const boss: BossDisplay = {
		x: 480,
		y: 320,
		tx: 480,
		ty: 320,
		fx: 0,
		fy: 1,
		r: 30,
		body: 'beast',
		moving: false,
		data: null
	};
	const pred = new Prediction();
	const fx: Fx[] = [];
	const texts: FloatText[] = [];
	let facing: [number, number] = [0, -1];
	let attackAnim = 0;
	let shake = 0;
	let seq = 0;
	let lastSend = 0;
	let lastSent = '';
	let now = performance.now() / 1000;
	let fps = 0;
	let last = performance.now();
	let lastDebug = 0;

	function myState(): PlayerSnap | null {
		return snap?.p.find((p) => p.id === meId) ?? null;
	}

	function norm(x: number, y: number): [number, number] {
		const l = Math.hypot(x, y) || 1;
		return [x / l, y / l];
	}

	function world(): CollideWorld {
		return {
			w: W,
			h: H,
			wall: WALL,
			r: PR,
			pillars: PILLARS,
			boss: { x: boss.x, y: boss.y, r: boss.r }
		};
	}

	function aimDir(): [number, number] {
		if (!input) return [0, -1];
		if (input.touchMode || !input.mouse.inside) return norm(boss.x - pred.x, boss.y - pred.y);
		if (!renderer) return [0, -1];
		const [wx, wy] = renderer.screenToWorld(input.mouse.x, input.mouse.y);
		return norm(wx - pred.x, wy - pred.y);
	}

	function send(o: Parameters<ArenaNet['send']>[0]): void {
		net?.send(o);
	}

	function useSkill(i: number, [ax, ay]: [number, number]): void {
		const me = myState();
		const s = skills[i];
		if (!me || !s || me.dn || phase !== 'fight' || (me.cd[i] || 0) > 0.05 || pred.motion) return;
		send({ t: 'sk', i, fx: ax, fy: ay });
		facing = [ax, ay];
		attackAnim = 0.2;
		if (s.kind === 'melee') {
			fx.push({ k: 'slash', x: pred.x, y: pred.y, dx: ax, dy: ay, t: 0, d: 0.16 });
			play('slash');
		}
		if (s.kind === 'dash') {
			pred.startMotion([ax, ay], DASH);
			fx.push({ k: 'dust', x: pred.x, y: pred.y, t: 0, d: 0.3 });
		}
	}

	function roll(): void {
		const me = myState();
		if (!me || me.dn || phase !== 'fight' || me.rcd > 0.05 || pred.motion) return;
		send({ t: 'roll' });
		let [dx, dy] = input ? input.moveDir() : [0, 0];
		if (!dx && !dy) [dx, dy] = facing;
		[dx, dy] = norm(dx, dy);
		pred.startMotion([dx, dy], ROLL);
		fx.push({ k: 'dust', x: pred.x, y: pred.y, t: 0, d: 0.3 });
		play('roll');
	}

	function semblance(): void {
		const me = myState();
		if (!me || me.dn || me.ch < SEM_FULL || phase !== 'fight') return;
		send({ t: 'sem' });
	}

	function sendInput(t: number): void {
		if (!input || !net) return;
		const [mx, my] = input.moveDir();
		let f = facing;
		if (!input.touchMode && input.mouse.inside) f = aimDir();
		else if (mx || my) f = norm(mx, my);
		facing = f;
		const key = `${mx.toFixed(2)},${my.toFixed(2)},${f[0].toFixed(1)},${f[1].toFixed(1)}`;
		if (key === lastSent && t - lastSend < 0.1) return;
		if (t - lastSend < 0.045) return;
		seq++;
		send({ t: 'mv', x: mx, y: my, fx: f[0], fy: f[1], sq: seq });
		pred.history.push({ sq: seq, x: pred.x, y: pred.y });
		if (pred.history.length > 120) pred.history.shift();
		lastSend = t;
		lastSent = key;
	}

	// ---------------------------------------------------------------- messages
	function setRoster(list: RosterEntry[]): void {
		roster.clear();
		for (const r of list) {
			roster.set(r.id, r);
			if (!partyData.has(r.id)) {
				partyData.set(r.id, { name: r.name, card: r.card, hp: 1, mhp: 1, dl: 0, down: false });
			}
		}
		for (const id of [...partyData.keys()]) {
			if (!roster.has(id)) partyData.delete(id);
		}
		refreshParty();
	}

	function refreshParty(): void {
		hud.party = [...roster.keys()]
			.sort((a, b) => a - b)
			.map((id) => {
				const d = partyData.get(id)!;
				return { id, me: id === meId, ...d };
			});
	}

	function onMessage(m: ServerMessage): void {
		if (m.t === 'welcome') {
			// A protocol this client does not speak: take the freshly built page.
			if (m.v !== 1) {
				location.reload();
				return;
			}
			net?.connected();
			meId = m.id;
			W = m.w;
			H = m.h;
			WALL = m.wall;
			PILLARS = m.pillars;
			PR = m.r;
			SPEED = m.speed;
			ROLL_CD = m.rollCd;
			SEM_FULL = m.semFull;
			pred.r = m.r;
			skills = m.skills;
			setRoster(m.roster);
			renderer?.setWorld(W, H, WALL, PILLARS);
			pred.reset();
			bossEnter = true;
			ended = false;
			overlay = null;
			hud.joined = true;
			return;
		}
		if (m.t === 'roster') {
			setRoster(m.roster);
			return;
		}
		if (m.t === 'end') {
			onEnd(m);
			return;
		}
		if (m.t !== 's') return;
		snap = m;
		phase = m.ph;
		if (bossEnter) {
			bossEnter = false;
			play('boss-enter');
		}
		const b = m.b;
		boss.tx = b.x;
		boss.ty = b.y;
		boss.fx = b.fx;
		boss.fy = b.fy;
		boss.r = b.r;
		boss.body = b.body;
		boss.moving = b.st === 'idle' || b.st === 'charge';
		boss.data = b;
		const seen = new Set<number>();
		for (const p of m.p) {
			seen.add(p.id);
			const existing = ents.get(p.id);
			if (existing) {
				existing.tx = p.x;
				existing.ty = p.y;
				existing.s = p;
			} else {
				ents.set(p.id, { x: p.x, y: p.y, tx: p.x, ty: p.y, walk: 0, s: p });
			}
			if (p.id === meId) pred.reconcile(p);
		}
		for (const id of [...ents.keys()]) {
			if (!seen.has(id)) ents.delete(id);
		}
		for (const id of telegraphIds.fresh((m.tg ?? []).map((t) => t.id))) play('snarl');
		for (const ev of m.ev ?? []) onEvent(ev);
		updateHud();
	}

	function onEvent(ev: ArenaEvent): void {
		const mine = ev.id === meId;
		const snd = eventSound(ev.k, mine);
		if (snd) play(snd);
		switch (ev.k) {
			case 'hit':
				texts.push({
					x: ev.x,
					y: ev.y,
					n: ev.n ?? 0,
					col: mine ? palette.inkHi : palette.ink,
					size: mine ? 22 : 15,
					t: 0,
					d: 0.8,
					vx: (Math.random() - 0.5) * 30
				});
				fx.push({ k: 'spark', x: ev.x, y: ev.y + 10, t: 0, d: 0.18, dx: 0, dy: 0 });
				break;
			case 'hurt':
				texts.push({
					x: ev.x,
					y: ev.y,
					n: ev.n ?? 0,
					col: palette.danger,
					size: mine ? 22 : 15,
					t: 0,
					d: 0.9,
					vx: 0
				});
				if (mine) shake = 0.25;
				break;
			case 'heal':
				texts.push({
					x: ev.x,
					y: ev.y,
					n: `+${ev.n ?? 0}`,
					col: palette.success,
					size: 16,
					t: 0,
					d: 0.9,
					vx: 0
				});
				break;
			case 'slash':
				if (!mine)
					fx.push({ k: 'slash', x: ev.x, y: ev.y, dx: ev.dx ?? 0, dy: ev.dy ?? 0, t: 0, d: 0.16 });
				break;
			case 'roll':
				if (!mine) fx.push({ k: 'dust', x: ev.x, y: ev.y, t: 0, d: 0.3, dx: 0, dy: 0 });
				break;
			case 'sem':
				fx.push({ k: 'sem', x: ev.x, y: ev.y, t: 0, d: 0.5, dx: 0, dy: 0 });
				if (mine) shake = 0.2;
				break;
			case 'boom':
				fx.push({ k: 'boom', x: ev.x, y: ev.y, t: 0, d: 0.25, dx: 0, dy: 0 });
				break;
			case 'down':
				fx.push({ k: 'boom', x: ev.x, y: ev.y, t: 0, d: 0.4, dx: 0, dy: 0 });
				break;
		}
	}

	function onEnd(m: EndMsg): void {
		ended = true;
		play(m.won ? 'victory' : 'defeat');
		hud.endTitle = m.won ? 'Victory!' : 'The boss escaped.';
		hud.endText = m.won
			? `${snap?.b.name ?? 'The boss'} is down. Loot has been paid.`
			: 'Time ran out. Next fight soon…';
		hud.rows = m.shares
			.map((s) => ({ name: s.name, dl: s.damage, liens: s.liens, top: s.top }))
			.sort((a, b) => b.dl - a.dl);
	}

	function updateHud(): void {
		if (!snap) return;
		const b = snap.b;
		hud.bossName = `${b.name} (Lv 20)`;
		hud.timeLeft = snap.tl;
		hud.bossHp = b.hp;
		hud.bossMaxHp = b.mhp;
		hud.bossRage = !!b.rage;
		const me = myState();
		if (me) {
			hud.me = {
				hp: me.hp,
				mhp: me.mhp,
				au: me.au,
				mau: me.mau,
				dn: me.dn ?? 0,
				cds: me.cd,
				rcd: me.rcd,
				ch: me.ch
			};
		}
		for (const p of snap.p) {
			const d = partyData.get(p.id);
			if (d) {
				d.hp = p.hp;
				d.mhp = p.mhp;
				d.dl = p.dl;
				d.down = !!p.dn;
			}
		}
		refreshParty();
		if (ended) return; // the server's end message owns the banner from here on
		if (snap.ph === 'fight') {
			hud.endTitle = '';
			hud.endText = '';
			hud.rows = [];
		} else {
			hud.endTitle = snap.ph === 'won' ? 'Victory!' : 'The boss escaped';
			hud.endText =
				snap.ph === 'won'
					? `${b.name} is down. Next fight soon…`
					: 'Time ran out. Next fight soon…';
			hud.rows = [...snap.p]
				.sort((a, c) => c.dl - a.dl)
				.map((p) => ({
					name: roster.get(p.id)?.name ?? '?',
					dl: p.dl,
					liens: null,
					top: false
				}));
		}
	}

	// ---------------------------------------------------------------- loop
	function frame(t: number): void {
		const dt = Math.min(0.05, (t - last) / 1000);
		last = t;
		now = t / 1000;
		fps = fps * 0.95 + (1 / Math.max(dt, 1e-3)) * 0.05;
		if (net?.open && snap && input) {
			attackAnim -= dt;
			pred.step(dt, myState(), input.moveDir(), SPEED, arenaCollide(world()));
			sendInput(now);
		}
		if (renderer?.ready) {
			renderer.render(renderState(), dt);
		}
		if (Math.floor(now * 2) !== Math.floor((now - dt) * 2)) {
			debug = `${Math.round(fps)} fps, ${snap ? snap.p.length : 0} players`;
		}
		raf = requestAnimationFrame(frame);
	}

	function renderState(): RenderState {
		const meMoving = input ? input.moveDir()[0] !== 0 || input.moveDir()[1] !== 0 : false;
		return {
			snap,
			ents,
			roster,
			meId,
			boss,
			pred,
			facing,
			attackAnim,
			fx,
			texts,
			now,
			joy: input?.joy ?? { id: null, ox: 0, oy: 0, x: 0, y: 0 },
			meMoving,
			shake
		};
	}

	onMount(() => {
		void load('combat', 'ui');
		// Browsers only let a page make sound after a gesture.
		const wake = () => unlock();
		window.addEventListener('pointerdown', wake);
		window.addEventListener('keydown', wake);
		void loadCanvasFonts();
		if (!viewEl) return;
		renderer = new Renderer(viewEl);
		input = new InputController(viewEl, {
			connected: () => !!net?.open,
			aimDir,
			roll,
			semblance,
			useSkill
		});
		net = new ArenaNet({
			session: session.session,
			params:
				mode === 'arena'
					? { mode: 'arena', instance: session.instanceId }
					: { mode: 'practice', room: session.instanceId },
			onMessage,
			onClose: (reason) => {
				if (reason.kind === 'retry') {
					overlay = {
						title: 'Reconnecting…',
						body: 'The fight is still there; putting you back in.'
					};
				} else if (reason.kind === 'replaced') {
					overlay = {
						title: 'You opened the arena elsewhere',
						body: 'This window left the fight.'
					};
				} else if (reason.kind === 'noCard') {
					overlay = {
						title: 'No card selected',
						body: 'Select a card with /select, then reopen this Activity.'
					};
				} else if (reason.kind === 'badSession') {
					overlay = { title: 'Could not sign in', body: 'Reopen the Activity to log in again.' };
				} else if (reason.kind === 'noArena') {
					// Back to the Activity's no-arena panel (and its Practice button).
					onLeave();
				} else if (reason.kind === 'foreignInstance') {
					overlay = {
						title: 'This Activity session is not yours',
						body: 'Relaunch it from Discord.'
					};
				} else if (reason.kind === 'arenaOver') {
					// The end screen stays up; Back returns to the lobby. Before the
					// fight was even joined (the arena ended meanwhile), the same
					// Back shows on an overlay instead.
					if (hud.joined && hud.endTitle) {
						arenaOver = true;
					} else {
						overlay = { title: 'The arena is over.', body: '', back: true };
					}
				}
			}
		});
		last = performance.now();
		now = last / 1000;
		raf = requestAnimationFrame(frame);
		return () => {
			window.removeEventListener('pointerdown', wake);
			window.removeEventListener('keydown', wake);
			cancelAnimationFrame(raf);
			net?.stop();
			net = null;
			input?.destroy();
			input = null;
			renderer = null;
		};
	});
</script>

<canvas bind:this={viewEl} class="view" aria-label="arena"></canvas>

<svelte:window onresize={() => renderer?.resize()} />

{#if hud.joined}
	<div class="hud">
		<div class="bossbar" class:rage={hud.bossRage}>
			<div class="name"><span>{hud.bossName}</span><span>{fmtTime(hud.timeLeft)}</span></div>
			<div class="bar">
				<b style:transform={`scaleX(${hpFrac(hud.bossHp, hud.bossMaxHp)})`}></b>
				<i style:transform={`scaleX(${hpFrac(hud.bossHp, hud.bossMaxHp)})`}></i>
			</div>
		</div>

		<div class="sound">
			<MuteButton />
		</div>

		<div class="party">
			{#each hud.party as m (m.id)}
				<div class="m" class:me={m.me} class:down={m.down}>
					<img src="/cdn/cards/{m.card}/icon.webp" alt="" />
					<div><span class="dl">{m.dl}</span>{m.name}</div>
					<div class="bar"><i style:transform={`scaleX(${hpFrac(m.hp, m.mhp)})`}></i></div>
				</div>
			{/each}
		</div>

		{#if hud.me && hud.me.dn}
			<div class="downmsg">Knocked out, back in {Math.ceil(hud.me.dn)}…</div>
		{/if}

		{#if hud.endTitle}
			<div class="banner">
				<h2>{hud.endTitle}</h2>
				<div>{hud.endText}</div>
				{#if hud.rows.length > 0}
					<table>
						<tbody>
							{#each hud.rows as row, i (i)}
								<tr>
									<td>{row.name}</td>
									<td>{row.dl}</td>
									{#if row.liens !== null}
										<td class="liens">{row.liens} Liens</td>
										<td class="star">{row.top ? '★' : ''}</td>
									{/if}
								</tr>
							{/each}
						</tbody>
					</table>
				{/if}
				{#if arenaOver}
					<button type="button" class="back" onclick={onLeave}>Back</button>
				{/if}
			</div>
		{/if}

		<div class="me">
			<div class="bars">
				<div class="lbl">
					<span>Aura</span><span>{hud.me ? `${hud.me.au} / ${hud.me.mau}` : ''}</span>
				</div>
				<div class="bar aura">
					<i style:transform={`scaleX(${hud.me ? hpFrac(hud.me.au, hud.me.mau) : 0})`}></i>
				</div>
				<div class="lbl">
					<span>Health</span><span>{hud.me ? `${hud.me.hp} / ${hud.me.mhp}` : ''}</span>
				</div>
				<div class="bar hp">
					<i style:transform={`scaleX(${hud.me ? hpFrac(hud.me.hp, hud.me.mhp) : 0})`}></i>
				</div>
			</div>
			<div class="skills">
				{#each skills as s, i (i)}
					<button
						type="button"
						class="sk"
						style:--cd={skillCd(i)}
						onpointerdown={(e) => {
							e.preventDefault();
							useSkill(i, aimDir());
						}}
					>
						<span class="key">{i === 0 ? '1 LMB' : i + 1}</span>
						<span class="kind">{kindIcon[s.kind] ?? s.kind}</span>
						<span class="t">{skillCdText(i)}</span>
						{s.name}
					</button>
				{/each}
				<button
					type="button"
					class="sk"
					style:--cd={rollCd()}
					onpointerdown={(e) => {
						e.preventDefault();
						roll();
					}}
				>
					<span class="key">Space</span><span class="t">{rollCdText()}</span>Roll
				</button>
				<button
					type="button"
					class="sk sem"
					class:ready={semReady()}
					style:--ch={semCh()}
					onpointerdown={(e) => {
						e.preventDefault();
						semblance();
					}}
				>
					<span class="key">R</span><span class="t">{semText()}</span>Semblance
				</button>
			</div>
		</div>

		{#if debug}
			<div class="dbg">{debug}</div>
		{/if}
	</div>
{/if}

{#if overlay}
	<div class="overlay">
		<div class="box">
			<h2>{overlay.title}</h2>
			{#if overlay.body}<p>{overlay.body}</p>{/if}
			{#if overlay.back}
				<button type="button" class="back" onclick={onLeave}>Back</button>
			{/if}
		</div>
	</div>
{/if}

<style>
	canvas.view {
		position: fixed;
		inset: 0;
		width: 100%;
		height: 100%;
		image-rendering: pixelated;
		cursor: crosshair;
	}

	.overlay {
		position: fixed;
		inset: 0;
		z-index: 20;
		display: grid;
		place-items: center;
		padding: 16px;
	}

	.overlay .box {
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
		max-width: 420px;
	}

	.overlay h2 {
		margin: 0 0 6px;
		font-size: 30px;
	}

	.overlay p {
		margin: 0;
		color: var(--ra-ink-lo);
		line-height: 1.5;
	}

	/* HUD */
	.hud {
		position: fixed;
		inset: 0;
		pointer-events: none;
		z-index: 5;
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-display);
	}
	.bossbar {
		position: absolute;
		top: 10px;
		left: 50%;
		transform: translateX(-50%);
		width: min(560px, 70vw);
		text-align: center;
	}
	.bossbar .name {
		font-size: 18px;
		font-weight: 700;
		text-shadow: 0 2px 0 var(--ra-team-black);
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 8px;
	}
	.bossbar .name span:last-child {
		font-size: 14px;
		color: var(--ra-ink-lo);
	}
	.sound {
		position: absolute;
		top: 10px;
		right: 10px;
		pointer-events: auto;
	}
	.bar {
		height: 14px;
		background: var(--ra-canvas-1);
		border: 2px solid var(--ra-team-black);
		border-radius: 4px;
		overflow: hidden;
		position: relative;
	}
	.bar > i {
		position: absolute;
		inset: 0;
		transform-origin: left;
		background: var(--ra-danger);
		transition: transform 0.12s linear;
	}
	.bar > b {
		position: absolute;
		inset: 0;
		transform-origin: left;
		background: color-mix(in srgb, var(--ra-ink-hi) 53%, transparent);
		transition: transform 0.6s ease-out 0.15s;
	}
	.bossbar .bar {
		height: 18px;
	}
	.bossbar .bar > i {
		background: linear-gradient(var(--ra-danger), var(--ra-danger-dim));
	}
	.bossbar.rage .bar > i {
		background: linear-gradient(color-mix(in srgb, var(--ra-torch) 50%, var(--ra-danger)), var(--ra-danger-dim));
		animation: pulse 0.5s infinite alternate;
	}
	@keyframes pulse {
		to {
			filter: brightness(1.4);
		}
	}
	.party {
		position: absolute;
		top: 10px;
		left: 10px;
		display: flex;
		flex-direction: column;
		gap: 6px;
		width: 180px;
	}
	.party .m {
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		padding: 4px 6px;
		display: grid;
		grid-template-columns: 26px 1fr;
		gap: 2px 6px;
		align-items: center;
		font-size: 12px;
	}
	.party .m img {
		width: 26px;
		height: 26px;
		border-radius: 50%;
		grid-row: span 2;
		object-fit: cover;
	}
	.party .m .bar {
		height: 6px;
		border-width: 1px;
	}
	.party .m.down {
		opacity: 0.5;
	}
	.party .m.me {
		border-color: var(--ra-torch);
	}
	.party .m .dl {
		color: var(--ra-ink-lo);
		font-size: 10px;
		float: right;
	}
	.me {
		position: absolute;
		bottom: 12px;
		left: 50%;
		transform: translateX(-50%);
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		pointer-events: auto;
	}
	.me .bars {
		width: min(420px, 90vw);
		display: grid;
		gap: 3px;
	}
	.me .bars .bar.aura > i {
		background: linear-gradient(var(--ra-torch-bright), var(--ra-torch));
	}
	.me .bars .bar.hp > i {
		background: linear-gradient(var(--ra-danger-bright), var(--ra-danger-dim));
	}
	.me .bars .lbl {
		font-size: 11px;
		color: var(--ra-ink-lo);
		display: flex;
		justify-content: space-between;
	}
	.skills {
		display: flex;
		gap: 6px;
	}
	.sk {
		width: 64px;
		height: 64px;
		border-radius: var(--ra-radius-md);
		border: 2px solid var(--ra-canvas-4);
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		color: var(--ra-ink-hi);
		font: inherit;
		font-size: 10px;
		line-height: 1.05;
		position: relative;
		overflow: hidden;
		padding: 4px;
		display: flex;
		flex-direction: column;
		justify-content: flex-end;
		align-items: center;
		text-align: center;
		cursor: pointer;
		touch-action: none;
	}
	.sk .key {
		position: absolute;
		top: 3px;
		left: 5px;
		font-size: 12px;
		color: var(--ra-ink-lo);
	}
	.sk .kind {
		font-size: 9px;
		color: var(--ra-ink-lo);
		top: 4px;
		position: absolute;
		right: 4px;
	}
	.sk::after {
		content: '';
		position: absolute;
		inset: 0;
		background: conic-gradient(color-mix(in srgb, var(--ra-team-black) 70%, transparent) calc(var(--cd, 0) * 360deg), transparent 0);
	}
	.sk .t {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		font-size: 18px;
		font-weight: 700;
		z-index: 2;
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	.sk.sem {
		border-color: var(--ra-torch-dim);
	}
	.sk.sem.ready {
		border-color: var(--ra-team-yellow);
		box-shadow: 0 0 14px var(--ra-team-yellow);
		animation: pulse 0.6s infinite alternate;
	}
	.sk.sem::after {
		background: linear-gradient(
			to top,
			color-mix(in srgb, var(--ra-team-yellow) 35%, transparent) calc(var(--ch, 0) * 100%),
			color-mix(in srgb, var(--ra-team-black) 55%, transparent) 0
		);
	}
	.banner {
		position: absolute;
		top: 34%;
		left: 50%;
		transform: translate(-50%, -50%);
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
	}
	.banner h2 {
		margin: 0 0 6px;
		font-size: 34px;
	}
	.banner table {
		margin: 8px auto 0;
		border-collapse: collapse;
		font-size: 14px;
	}
	.banner td {
		padding: 2px 10px;
		text-align: left;
	}
	.banner td:last-child {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	.banner td.liens {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	.banner td.star {
		text-align: center;
		color: var(--ra-team-yellow);
	}
	.back {
		margin-top: 12px;
		font: inherit;
		font-size: 15px;
		padding: 8px 22px;
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-1);
		color: var(--ra-ink-hi);
		cursor: pointer;
	}
	.back:hover {
		border-color: var(--ra-torch);
	}
	.downmsg {
		position: absolute;
		top: 58%;
		left: 50%;
		transform: translateX(-50%);
		font-size: 22px;
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	.dbg {
		position: absolute;
		bottom: 6px;
		right: 8px;
		font-size: 11px;
		color: var(--ra-ink-lo);
		pointer-events: auto;
	}
	/* Phones and short screens: thumbs on the bottom corners. The joystick
	   takes the left, so the skills sit bottom-right in a grid. */
	@media (max-height: 520px), (pointer: coarse) {
		.party {
			width: 118px;
			gap: 3px;
			top: 6px;
			left: 6px;
		}
		.party .m {
			font-size: 10px;
			grid-template-columns: 18px 1fr;
			padding: 2px 4px;
		}
		.party .m img {
			width: 18px;
			height: 18px;
		}
		.bossbar {
			width: 44vw;
			top: 6px;
		}
		.bossbar .name {
			font-size: 13px;
		}
		.bossbar .bar {
			height: 10px;
		}
		.me {
			left: auto;
			right: 8px;
			bottom: 8px;
			transform: none;
			align-items: flex-end;
		}
		.me .bars {
			width: 180px;
			gap: 1px;
		}
		.me .bars .lbl {
			font-size: 9px;
		}
		.me .bars .bar {
			height: 6px;
			border-width: 1px;
		}
		.skills {
			display: grid;
			grid-template-columns: repeat(3, 52px);
			gap: 5px;
		}
		.sk {
			width: 52px;
			height: 52px;
			font-size: 9px;
		}
		.sk .key {
			display: none;
		}
		.banner {
			top: 40%;
			padding: 8px 14px;
		}
		.banner h2 {
			font-size: 24px;
		}
		.dbg {
			display: none;
		}
	}
</style>
