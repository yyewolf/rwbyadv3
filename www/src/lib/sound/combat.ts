// Pure helpers of the combat modes: which sound a fight event earns, and
// which ids a snapshot brings that the client has not seen yet. Both views
// (arena, dungeon) share one engine and one event stream, so they share this.

import type { SoundId } from './ids';

/** The sound a combat event plays. `mine` silences the local slash and roll:
 * the input already played them when the player acted. `clear` is the doors
 * unlocking (a latch), and `pick` is silent — the dungeon's pickup diff owns
 * the coin and chip sounds. */
export function eventSound(k: string, mine: boolean): SoundId | null {
	switch (k) {
		case 'hit':
		case 'hurt':
		case 'heal':
		case 'down':
		case 'boom':
		case 'sem':
			return k as SoundId;
		case 'slash':
		case 'roll':
			return mine ? null : (k as SoundId);
		case 'stagger':
			return 'snarl';
		case 'rage':
			return 'boss-enter';
		case 'clear':
			return 'latch';
		default:
			return null;
	}
}

/** The ids of one snapshot's list that are new since the previous one: it
 * forgets ids missing from the latest call, so an id that comes back counts
 * as new again. Used for telegraphs, so each Grimm snarls once per attack. */
export class NewIds {
	private seen = new Set<number>();

	fresh(ids: number[]): number[] {
		const out: number[] = [];
		for (const id of ids) {
			if (!this.seen.has(id)) out.push(id);
		}
		this.seen = new Set(ids);
		return out;
	}
}
