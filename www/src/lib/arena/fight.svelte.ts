// The player's side of a live fight, shared by the arena and the dungeon:
// the connection's inputs, the prediction, the party and the effects each
// event starts. What the world looks like, and how it is drawn, stays with
// each mode's component.
//
// Only what the HUD shows is reactive. The rest is read by the canvas at 60
// fps, so it stays out of Svelte's reactivity.

import { palette } from '@rwby/design-core';
import { play } from '../sound';
import { NewIds, eventSound } from '../sound/combat';
import type { Coach } from './coach.svelte';
import { dodgeDir } from './dodge';
import type { FloatText, Fx } from './scene';
import type { InputController } from './input';
import type { Event, InputMsg, PlayerSnap, RosterEntry, Skill, Telegraph } from './net';
import { Prediction, type Collide, type Travel } from './predict';
import { DELAY, ServerClock, TICK, Track } from './timeline';

export type MeHud = {
	hp: number;
	mhp: number;
	au: number;
	mau: number;
	dn: number;
	cds: number[];
	rcd: number;
	ch: number;
};

export type PartyEntry = {
	id: number;
	me: boolean;
	name: string;
	card: string;
	hp: number;
	mhp: number;
	dl: number;
	down: boolean;
};

/** One player on the floor: where they are shown, and what the server last said. */
export type Body = { x: number; y: number; walk: number; s: PlayerSnap; track: Track };

/** What every mode's welcome says about the player. */
type FightWelcome = {
	id: number;
	r: number;
	speed: number;
	rollCd: number;
	semFull: number;
	skills: Skill[];
	roster: RosterEntry[];
	roll: Travel;
	dash: Travel;
};

/** What every mode's snapshot carries. */
export type FightSnapshot = {
	k: number;
	ph: string;
	p: PlayerSnap[];
	tg?: Telegraph[];
	ev?: Event[];
};

type Connection = { readonly open: boolean; send(o: InputMsg): void };

/** What only the mode knows about its world. */
export type FightWorld = {
	/** The direction from the player to the mouse. */
	aimAtMouse(): [number, number];
	/** The bodies a roll without a direction moves away from. */
	threats(): { x: number; y: number; r: number }[];
	/** What the player bumps into right now. */
	collide(): Collide;
};

export function hpFrac(hp: number, mhp: number): number {
	return mhp > 0 ? hp / mhp : 0;
}

export function norm(x: number, y: number): [number, number] {
	const l = Math.hypot(x, y) || 1;
	return [x / l, y / l];
}

/** The roll's key among the cooldowns, next to the skills' indexes. */
const ROLL = -1;
/** An action this recent may not be in the snapshot yet, in seconds. */
const UNSEEN = 0.06;

export class LiveFight<S extends FightSnapshot> {
	me = $state<MeHud | null>(null);
	party = $state<PartyEntry[]>([]);
	skills = $state<Skill[]>([]);
	rollCd = $state(2.5);
	semFull = $state(100);

	net: Connection | null = null;
	input: InputController | null = null;

	meId = 0;
	speed = 160;
	snap: S | null = null;
	facing: [number, number] = [0, -1];
	attackAnim = 0;
	shake = 0;
	/** The frame's clock, in seconds. */
	now = performance.now() / 1000;

	readonly pred = new Prediction();
	readonly clock = new ServerClock();
	readonly ents = new Map<number, Body>();
	readonly roster = new Map<number, RosterEntry>();
	readonly fx: Fx[] = [];
	readonly texts: FloatText[] = [];

	private readonly partyData = new Map<number, Omit<PartyEntry, 'id' | 'me'>>();
	// Each Grimm snarls once per telegraph id, however long it lasts.
	private readonly telegraphIds = new NewIds();
	private seq = 0;
	private lastSend = 0;
	private lastMove = '';
	private lastFace = '';
	private rollTravel: Travel = { dist: 0, time: 1 };
	private dashTravel: Travel = { dist: 0, time: 1 };
	// The cooldowns as the player lives them: they start on the press, not when
	// the server answers. used is when each began, on the prediction's clock;
	// the roll's is under ROLL.
	private readonly waits = new Map<number, number>();
	private readonly used = new Map<number, number>();

	constructor(
		private readonly coach: Pick<Coach, 'did'>,
		private readonly world: FightWorld
	) {}

	myState(): PlayerSnap | null {
		return this.snap?.p.find((p) => p.id === this.meId) ?? null;
	}

	/** The player is steering, by keys or by thumb. */
	get moving(): boolean {
		const [mx, my] = this.input?.moveDir() ?? [0, 0];
		return mx !== 0 || my !== 0;
	}

	/** Seconds until skill i is ready. */
	private wait(i: number): number {
		return this.waits.get(i) ?? 0;
	}

	private use(i: number, wait: number): void {
		this.waits.set(i, wait);
		this.used.set(i, this.pred.clock);
	}

	private get fighting(): boolean {
		return (this.snap?.ph ?? 'fight') === 'fight';
	}

	// -------------------------------------------------------------- actions
	useSkill(i: number, [ax, ay]: [number, number]): void {
		const me = this.myState();
		const s = this.skills[i];
		if (!me || !s || me.dn || !this.fighting || this.wait(i) > 0 || this.pred.motion) return;
		// A dash goes where the player steers, not at the target: it is as
		// much a way out as a way in.
		const [mx, my] = this.input ? this.input.moveDir() : [0, 0];
		if (s.kind === 'dash' && (mx || my)) [ax, ay] = norm(mx, my);
		this.coach.did('attack');
		this.net?.send({ t: 'sk', i, fx: ax, fy: ay });
		this.use(i, s.cd);
		this.facing = [ax, ay];
		this.attackAnim = 0.2;
		const { x, y } = this.pred;
		if (s.kind === 'melee') {
			this.fx.push({ k: 'slash', x, y, dx: ax, dy: ay, s: s.shape, t: 0, d: 0.16 });
			play('slash');
		}
		if (s.kind === 'dash') {
			this.pred.startMotion([ax, ay], this.dashTravel);
			this.fx.push({ k: 'dust', x, y, t: 0, d: 0.3 });
		}
	}

	roll(): void {
		const me = this.myState();
		if (!me || me.dn || !this.fighting || this.wait(ROLL) > 0 || this.pred.motion) return;
		let [dx, dy] = this.input ? this.input.moveDir() : [0, 0];
		if (!dx && !dy) {
			// No direction held: the mouse aims the roll, or else the game
			// rolls out of danger. The server rolls along the facing, so the
			// new facing goes out first.
			if (this.input?.autoAim) {
				this.facing = dodgeDir(
					this.pred,
					this.pred.r,
					this.snap?.tg ?? [],
					this.world.threats(),
					this.facing
				);
			}
			this.sendInput(true);
			[dx, dy] = this.facing;
		}
		// The server rolls where the last input steers: it must be this one.
		this.sendInput();
		this.net?.send({ t: 'roll' });
		this.use(ROLL, this.rollCd);
		this.coach.did('roll');
		this.pred.startMotion(norm(dx, dy), this.rollTravel);
		this.fx.push({ k: 'dust', x: this.pred.x, y: this.pred.y, t: 0, d: 0.3 });
		play('roll');
	}

	semblance(): void {
		const me = this.myState();
		if (!me || me.dn || me.ch < this.semFull || !this.fighting) return;
		this.net?.send({ t: 'sem' });
		this.coach.did('semblance');
	}

	/**
	 * Send where the player steers and faces: a new direction at once, so the
	 * server turns where the prediction did, a new facing a few times a second.
	 */
	sendInput(force = false): void {
		if (!this.input || !this.net) return;
		const [mx, my] = this.input.moveDir();
		if (!this.input.autoAim) this.facing = this.world.aimAtMouse();
		else if (mx || my) this.facing = norm(mx, my);
		const [fx, fy] = this.facing;
		if (mx || my) this.coach.did('move');
		const move = `${mx.toFixed(2)},${my.toFixed(2)}`;
		const face = `${fx.toFixed(1)},${fy.toFixed(1)}`;
		const since = this.now - this.lastSend;
		if (!force && move === this.lastMove && since < (face === this.lastFace ? 0.1 : 0.045)) return;
		this.seq++;
		this.net.send({ t: 'mv', x: mx, y: my, fx, fy, sq: this.seq });
		this.pred.sending(this.seq);
		this.lastSend = this.now;
		this.lastMove = move;
		this.lastFace = face;
	}

	/** One frame of the player's own side: inputs, prediction, clocks. */
	frame(dt: number): void {
		const me = this.myState();
		if (!me || !this.input) return;
		this.attackAnim -= dt;
		for (const [i, wait] of this.waits) this.waits.set(i, Math.max(0, wait - dt));
		// The input goes first: it covers the frame about to be played.
		this.sendInput();
		const still = !!me.dn || !this.fighting;
		if (still) this.pred.motion = null;
		this.pred.step(dt, still ? [0, 0] : this.input.moveDir(), this.speed, this.world.collide());
	}

	/** Everyone where they are shown this frame, the lower ones last. */
	bodies(): [number, Body][] {
		const t = this.clock.time(this.now) - DELAY;
		for (const [id, b] of this.ents) {
			({ x: b.x, y: b.y } = id === this.meId ? this.pred : b.track.at(t));
		}
		return [...this.ents].sort((a, b) => a[1].y - b[1].y);
	}

	// ------------------------------------------------------------- messages
	welcome(m: FightWelcome): void {
		this.meId = m.id;
		this.speed = m.speed;
		this.rollCd = m.rollCd;
		this.semFull = m.semFull;
		this.skills = m.skills;
		this.pred.r = m.r;
		this.setRoster(m.roster);
		this.pred.reset();
		this.clock.reset();
		this.ents.clear();
		this.waits.clear();
		this.used.clear();
		this.rollTravel = m.roll;
		this.dashTravel = m.dash;
	}

	setRoster(list: RosterEntry[]): void {
		this.roster.clear();
		for (const r of list) {
			this.roster.set(r.id, r);
			if (!this.partyData.has(r.id)) {
				this.partyData.set(r.id, {
					name: r.name,
					card: r.card,
					hp: 1,
					mhp: 1,
					dl: 0,
					down: false
				});
			}
		}
		for (const id of [...this.partyData.keys()]) {
			if (!this.roster.has(id)) this.partyData.delete(id);
		}
		this.refreshParty();
	}

	/** Take a snapshot in: everyone's position, the prediction, the cooldowns. */
	receive(m: S, now = performance.now() / 1000): void {
		this.snap = m;
		this.clock.sync(m.k, now);
		for (const p of m.p) {
			let b = this.ents.get(p.id);
			if (!b) {
				b = { x: p.x, y: p.y, walk: 0, s: p, track: new Track() };
				this.ents.set(p.id, b);
			}
			b.s = p;
			b.track.push(m.k * TICK, p.x, p.y);
			if (p.id === this.meId) this.settle(p);
		}
		// A big fight leaves far players out of some snapshots: only the
		// roster says who left.
		for (const id of [...this.ents.keys()]) {
			if (!this.roster.has(id)) this.ents.delete(id);
		}
	}

	private settle(me: PlayerSnap): void {
		this.pred.reconcile(me, this.world.collide());
		const { clock, seen } = this.pred;
		const set = (i: number, wait: number) => {
			if ((this.used.get(i) ?? -Infinity) <= seen - UNSEEN) {
				this.waits.set(i, Math.max(0, wait - (clock - seen)));
			}
		};
		me.cd.forEach((wait, i) => set(i, wait));
		set(ROLL, me.rcd);
	}

	/** Play what happened since the last snapshot: snarls, hits, effects. */
	happenings(m: FightSnapshot): void {
		for (const _ of this.telegraphIds.fresh((m.tg ?? []).map((t) => t.id))) play('snarl');
		for (const ev of m.ev ?? []) this.event(ev);
	}

	/** The player's own bars and the party's, from the last snapshot. */
	updateHud(): void {
		if (!this.snap) return;
		const me = this.myState();
		if (me) {
			this.me = {
				hp: me.hp,
				mhp: me.mhp,
				au: me.au,
				mau: me.mau,
				dn: me.dn ?? 0,
				cds: this.skills.map((_, i) => this.wait(i)),
				rcd: this.wait(ROLL),
				ch: me.ch
			};
		}
		for (const p of this.snap.p) {
			const d = this.partyData.get(p.id);
			if (d) {
				d.hp = p.hp;
				d.mhp = p.mhp;
				d.dl = p.dl;
				d.down = !!p.dn;
			}
		}
		this.refreshParty();
	}

	private refreshParty(): void {
		this.party = [...this.roster.keys()]
			.sort((a, b) => a - b)
			.map((id) => ({ id, me: id === this.meId, ...this.partyData.get(id)! }));
	}

	private event(ev: Event): void {
		const mine = ev.id === this.meId;
		const snd = eventSound(ev.k, mine);
		if (snd) play(snd);
		const { x, y } = ev;
		const text = (n: string | number, col: string, size: number, d: number, vx = 0) =>
			this.texts.push({ x, y, n, col, size, t: 0, d, vx });
		const effect = (k: string, d: number) => this.fx.push({ k, x, y, t: 0, d, dx: 0, dy: 0 });
		switch (ev.k) {
			case 'hit':
				text(
					ev.n ?? 0,
					mine ? palette.inkHi : palette.ink,
					mine ? 22 : 15,
					0.8,
					(Math.random() - 0.5) * 30
				);
				this.fx.push({ k: 'spark', x, y: y + 10, t: 0, d: 0.18, dx: 0, dy: 0 });
				break;
			case 'hurt':
				text(ev.n ?? 0, palette.danger, mine ? 22 : 15, 0.9);
				if (mine) this.shake = 0.25;
				break;
			case 'heal':
				text(`+${ev.n ?? 0}`, palette.success, 16, 0.9);
				break;
			case 'pick':
				text(`+${ev.n ?? 0}`, palette.teamYellow, 16, 0.9);
				break;
			case 'slash':
				if (!mine)
					this.fx.push({
						k: 'slash',
						x,
						y,
						dx: ev.dx ?? 0,
						dy: ev.dy ?? 0,
						s: ev.s,
						t: 0,
						d: 0.16
					});
				break;
			case 'roll':
				if (!mine) effect('dust', 0.3);
				break;
			case 'sem':
				effect('sem', 0.5);
				if (mine) this.shake = 0.2;
				break;
			case 'clear':
				effect('sem', 0.6);
				break;
			case 'boom':
				effect('boom', 0.25);
				break;
			case 'stagger':
				text('Staggered', palette.torchBright, 14, 0.8);
				break;
			case 'rage':
				effect('rage', 0.6);
				this.shake = 0.25;
				break;
			case 'down':
				effect('boom', 0.4);
				break;
		}
	}
}
