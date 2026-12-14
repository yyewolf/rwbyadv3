// Turns the events of a resolved turn into the beats the screen plays one
// by one. Pure: the screen owns the timers and the bars.

import type { TurnEvent } from './types';

export type BeatKind =
	'clash' | 'action' | 'damage' | 'dodge' | 'stun' | 'heal' | 'status' | 'log' | 'knockout';

export type Beat = {
	kind: BeatKind;
	/** The side the beat is about: who hits, who is hurt, who dodges. */
	side: number;
	text: string;
	/** Damage dealt or health healed. */
	amount?: number;
	/** Health and Aura the beat moves, signed: damage is negative. */
	hp?: number;
	aura?: number;
	/** The side that hits, on a damage beat. */
	from?: number;
	/** The attack id, on an action beat. */
	attack?: string;
	durationMs: number;
};

/** Names for the text of the beats. */
export type Names = {
	/** The name of an attack of the given side's card. */
	attack: (id: string, side: number) => string;
	fighter: (side: number) => string;
};

export const CLASH_MS = 900;
export const BEAT_MS = 500;
export const KNOCKOUT_MS = 700;

/** "petal_dash" -> "Petal Dash", when the screen does not know the attack. */
export function prettify(id: string): string {
	return id
		.split(/[_\s-]+/)
		.filter(Boolean)
		.map((w) => w[0].toUpperCase() + w.slice(1))
		.join(' ');
}

const defaults: Names = {
	attack: (id) => (id === 'semblance' ? 'Semblance' : prettify(id)),
	fighter: (side) => `Fighter ${side + 1}`
};

/** The ordered beats of one turn. Turn markers, Aura regeneration and costs, and the end marker add nothing to play: the new state carries them. A knockout is the last beat. */
export function beats(events: TurnEvent[], names: Partial<Names> = {}): Beat[] {
	const n: Names = { ...defaults, ...names };
	const out: Beat[] = [];
	for (const e of events) {
		const b = beat(e, n);
		if (!b) continue;
		out.push(b);
		if (b.kind === 'knockout') break;
	}
	return out;
}

function beat(e: TurnEvent, n: Names): Beat | null {
	switch (e.k) {
		case 'clash':
			return {
				kind: 'clash',
				side: e.a,
				text: `${n.attack(e.atk, e.a)} beats ${n.attack(e.txt, 1 - e.a)}`,
				durationMs: CLASH_MS
			};
		case 'action':
			return {
				kind: 'action',
				side: e.a,
				text: `${n.fighter(e.a)} uses ${n.attack(e.atk, e.a)}`,
				attack: e.atk,
				durationMs: BEAT_MS
			};
		case 'damage': {
			const hp = -e.hd;
			const aura = -e.ad;
			return {
				kind: 'damage',
				side: e.tg,
				from: e.a,
				text: `${n.fighter(e.tg)} takes ${e.amt}`,
				amount: e.amt,
				hp,
				aura,
				durationMs: BEAT_MS
			};
		}
		case 'dodge':
			return { kind: 'dodge', side: e.a, text: `${n.fighter(e.a)} dodges`, durationMs: BEAT_MS };
		case 'stunned':
			return {
				kind: 'stun',
				side: e.a,
				text: `${n.fighter(e.a)} is stunned and loses the turn`,
				durationMs: BEAT_MS
			};
		case 'heal':
			return {
				kind: 'heal',
				side: e.tg,
				text: `${n.fighter(e.tg)} recovers ${e.amt}`,
				amount: e.amt,
				hp: e.amt,
				durationMs: BEAT_MS
			};
		case 'status':
			return {
				kind: 'status',
				side: e.tg,
				text: `${n.fighter(e.tg)} is hit by ${prettify(e.st)}`,
				durationMs: BEAT_MS
			};
		case 'expire':
			return {
				kind: 'status',
				side: e.tg,
				text: `${prettify(e.st)} wears off ${n.fighter(e.tg)}`,
				durationMs: BEAT_MS
			};
		case 'log':
			return e.txt ? { kind: 'log', side: e.a, text: e.txt, durationMs: BEAT_MS } : null;
		case 'knockout':
			return {
				kind: 'knockout',
				side: e.tg,
				text: `${n.fighter(e.tg)} is knocked out`,
				durationMs: KNOCKOUT_MS
			};
		default:
			// turn, aura and end carry nothing to play.
			return null;
	}
}

/** Total playing time of a list of beats. */
export function total(bs: Beat[]): number {
	return bs.reduce((s, b) => s + b.durationMs, 0);
}

/** What a pick is after a server state: the flag is optimistic, the state's locked flag is the truth, so a pick the socket dropped does not stay stuck. */
export function pickAfterState(picked: string | null, serverLocked: boolean): string | null {
	return serverLocked ? picked : null;
}
