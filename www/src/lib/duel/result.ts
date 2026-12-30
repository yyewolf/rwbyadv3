// The words of the result screen. Pure, so every ending can be tested.

import type { DuelEnd, FightKind } from './types';

type Viewer = {
	kind: FightKind;
	/** 0 or 1 for a fighter, -1 for a spectator. */
	side: number;
	fighter: (side: number) => string;
};

/** Who the result crowns: nobody when a Grimm fight was fled or timed out. */
export function crownedSide(e: DuelEnd, kind: FightKind): number {
	if (kind === 'grimm' && (e.reason === 'fled' || e.reason === 'timeout')) return -1;
	return e.winner;
}

export function endTitle(e: DuelEnd, v: Viewer): string {
	// A Grimm fight names its end from the reason; the winner only says win or loss.
	if (v.kind === 'grimm') {
		if (e.reason === 'fled') return 'Fled';
		if (e.reason === 'timeout') return 'Timed out';
	}
	if (e.winner < 0) return 'Draw';
	if (v.side < 0) return `${v.fighter(e.winner)} wins`;
	return e.winner === v.side ? 'Victory' : 'Defeat';
}

/** One line on how it ended (models.DuelEndReason for a duel). */
export function endLine(e: DuelEnd, v: Viewer): string {
	const turns = `${e.recap.turns} ${e.recap.turns === 1 ? 'turn' : 'turns'}`;
	if (v.kind === 'grimm') return `After ${turns}`;
	const loser = 1 - e.winner;
	const drawn = e.winner < 0;
	switch (e.reason) {
		case 'knockout':
			return drawn ? 'Both fighters are down' : `Knockout in ${turns}`;
		case 'turn_cap':
			return `Turn limit reached after ${turns}`;
		case 'forfeit':
			return loser === v.side ? 'You gave up' : `${v.fighter(loser)} gave up`;
		case 'timeout':
			if (drawn) return 'Both fighters missed too many turns';
			return `${loser === v.side ? 'You' : v.fighter(loser)} missed too many turns`;
		default:
			// A broken fight says why in its notes.
			return '';
	}
}
