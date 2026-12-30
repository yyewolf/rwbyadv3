import { describe, expect, it } from 'vitest';
import { crownedSide, endLine, endTitle } from './result';
import type { DuelEnd } from './types';

const end = (winner: number, reason: string, turns = 4): DuelEnd => ({
	t: 'end',
	winner,
	reason,
	notes: [],
	recap: { clashes: [0, 0], damage: [0, 0], biggest: { side: 0, attack: '', amount: 0 }, turns }
});
const fighter = (s: number) => ['Ruby', 'Weiss'][s];
const as = (side: number) => ({ kind: 'duel' as const, side, fighter });

describe('result', () => {
	it('titles the end for whoever is looking', () => {
		expect(endTitle(end(0, 'knockout'), as(0))).toBe('Victory');
		expect(endTitle(end(0, 'knockout'), as(1))).toBe('Defeat');
		expect(endTitle(end(0, 'knockout'), as(-1))).toBe('Ruby wins');
		expect(endTitle(end(-1, 'knockout'), as(0))).toBe('Draw');
	});

	it('says how it ended', () => {
		expect(endLine(end(0, 'knockout', 1), as(0))).toBe('Knockout in 1 turn');
		expect(endLine(end(-1, 'knockout'), as(0))).toBe('Both fighters are down');
		expect(endLine(end(0, 'forfeit'), as(1))).toBe('You gave up');
		expect(endLine(end(0, 'timeout'), as(0))).toBe('Weiss missed too many turns');
		expect(endLine(end(-1, 'script_error'), as(0))).toBe('');
	});

	it('crowns nobody when a Grimm fight was left', () => {
		const grimm = { ...as(0), kind: 'grimm' as const };
		expect(crownedSide(end(-1, 'fled'), 'grimm')).toBe(-1);
		expect(endTitle(end(-1, 'fled'), grimm)).toBe('Fled');
		expect(endTitle(end(0, 'win'), grimm)).toBe('Victory');
		expect(endTitle(end(1, 'loss'), grimm)).toBe('Defeat');
	});
});
