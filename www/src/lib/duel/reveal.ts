// Turns the events of a resolved turn into the beats the screen plays one by
// one. A beat is one thing to look at: an attack and everything it did are a
// single beat, not a line per event. Pure: the screen owns the timers and bars.

import type { TurnEvent } from './types';

export type BeatKind = 'clash' | 'action' | 'stun' | 'effect' | 'log' | 'knockout';

/** What a beat does to one fighter, all of it shown at once. */
export type Impact = {
	damage: number;
	heal: number;
	dodged: boolean;
	/** Statuses gained, by readable name. */
	statuses: string[];
	/** Health and Aura moved, signed: damage is negative. */
	hp: number;
	aura: number;
};

export type Beat = {
	kind: BeatKind;
	/** The side the beat is about: who wins the clash, acts, is stunned or falls. */
	side: number;
	/** The few words on screen. The numbers land on the fighters instead. */
	text: string;
	/** The attack id, on an action beat. */
	attack?: string;
	/** Per side; null when the beat leaves that fighter alone. */
	impacts: [Impact | null, Impact | null];
	durationMs: number;
};

/** Names for the text of the beats. */
export type Names = {
	/** The name of an attack of the given side's card. */
	attack: (id: string, side: number) => string;
	fighter: (side: number) => string;
};

/** Long enough to read the words, then look at the fighter who was hit. */
export const DURATION_MS: Record<BeatKind, number> = {
	clash: 1500,
	action: 1700,
	stun: 1300,
	effect: 1300,
	log: 1700,
	knockout: 1200
};
/** Into an action, when the lunge connects and its impacts land. */
export const IMPACT_MS = 260;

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

/** The ordered beats of one turn. Turn markers, Aura regeneration and costs, statuses running out and the end marker add nothing to play: the new state carries them. A knockout is the last beat. */
export function beats(events: TurnEvent[], names: Partial<Names> = {}): Beat[] {
	const n: Names = { ...defaults, ...names };
	const out: Beat[] = [];
	const start = (kind: BeatKind, side: number, text: string, attack?: string): Beat => {
		const b: Beat = {
			kind,
			side,
			text,
			attack,
			impacts: [null, null],
			durationMs: DURATION_MS[kind]
		};
		out.push(b);
		return b;
	};
	// The beat new impacts join: the running action or clash, or a loose effect.
	let open: Beat | null = null;

	for (const e of events) {
		switch (e.k) {
			case 'clash':
				open = start('clash', e.a, `${n.fighter(e.a)} wins the clash`);
				break;
			case 'action':
				open = start('action', e.a, n.attack(e.atk, e.a), e.atk);
				break;
			case 'stunned':
				start('stun', e.a, `${n.fighter(e.a)} is stunned`);
				open = null;
				break;
			case 'log':
				if (e.txt) start('log', e.a, logText(e, n));
				break;
			case 'knockout':
				start('knockout', e.tg, `${n.fighter(e.tg)} is down`);
				return out;
			case 'damage':
			case 'heal':
			case 'dodge':
			case 'status': {
				// Burn and bleed tick on their own, whatever was going on before.
				const tick = e.src === 'burn' || e.src === 'bleed' ? prettify(e.src) : '';
				if (tick && (open?.kind !== 'effect' || open.text !== tick)) {
					open = start('effect', e.tg, tick);
				} else if (!tick && (!open || (open.kind === 'effect' && open.text))) {
					open = start('effect', e.tg, '');
				}
				land(open!, e);
				break;
			}
		}
	}
	return out;
}

/** Adds one event to what its beat does to the fighter it touches. */
function land(b: Beat, e: TurnEvent): void {
	// On a dodge the actor is the one who dodges.
	const side = e.k === 'dodge' ? e.a : e.tg;
	if (side !== 0 && side !== 1) return;
	const hit = (b.impacts[side] ??= {
		damage: 0,
		heal: 0,
		dodged: false,
		statuses: [],
		hp: 0,
		aura: 0
	});
	if (e.k === 'damage') {
		hit.damage += e.amt;
		hit.hp -= e.hd;
		hit.aura -= e.ad;
	} else if (e.k === 'heal') {
		hit.heal += e.amt;
		hit.hp += e.amt;
	} else if (e.k === 'dodge') {
		hit.dodged = true;
	} else {
		const name = prettify(e.st);
		if (!hit.statuses.includes(name)) hit.statuses.push(name);
	}
}

/** The engine writes its swap line with attack ids (internal/duel/fight.go); script lines are already prose. */
function logText(e: TurnEvent, n: Names): string {
	const swap = e.txt.match(/^not enough aura for (\S+), used (\S+) instead$/);
	return swap ? `Not enough Aura for ${n.attack(swap[1], e.a)}` : e.txt;
}

/** Total playing time of a list of beats. */
export function total(bs: Beat[]): number {
	return bs.reduce((s, b) => s + b.durationMs, 0);
}

/** What a pick is after a server state: the flag is optimistic, the state's locked flag is the truth, so a pick the socket dropped does not stay stuck. */
export function pickAfterState(picked: string | null, serverLocked: boolean): string | null {
	return serverLocked ? picked : null;
}
