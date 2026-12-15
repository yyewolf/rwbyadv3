import { describe, expect, it } from 'vitest';
import { accentFor, bestOf, sortByRarity } from './order';
import { flipDelays } from './timing';
import type { OpenedCard } from './types';

const card = (rarity: number, iv: number, id = ''): OpenedCard => ({
	id,
	cardType: 'ruby',
	name: 'Ruby',
	rarity,
	iv
});

describe('sortByRarity', () => {
	it('sorts by rarity desc, then IV desc', () => {
		expect(sortByRarity([card(0, 10), card(4, 50), card(2, 90), card(4, 70)])).toEqual([
			card(4, 70),
			card(4, 50),
			card(2, 90),
			card(0, 10)
		]);
	});
	it('is stable for equal cards', () => {
		const a = card(1, 10, 'a');
		const b = card(1, 10, 'b');
		expect(sortByRarity([b, a])).toEqual([b, a]);
	});
	it('does not mutate the input', () => {
		const cards = [card(0, 1, 'x'), card(2, 2, 'y')];
		sortByRarity(cards);
		expect(cards.map((c) => c.id)).toEqual(['x', 'y']);
	});
});

describe('accentFor', () => {
	it('gives Common and Uncommon no accent', () => {
		expect(accentFor(0)).toBeNull();
		expect(accentFor(1)).toBeNull();
	});
	it('maps each higher rarity to its accent id', () => {
		expect(accentFor(2)).toBe('accent-rare');
		expect(accentFor(3)).toBe('accent-very-rare');
		expect(accentFor(4)).toBe('accent-legendary');
		expect(accentFor(5)).toBe('accent-collector');
	});
});

describe('bestOf', () => {
	it('is the first of the rarity sort', () => {
		const cards = [card(0, 10), card(4, 50), card(2, 90)];
		expect(bestOf(cards)).toEqual(sortByRarity(cards)[0]);
	});
	it('is undefined for an empty batch', () => {
		expect(bestOf([])).toBeUndefined();
	});
});

describe('flipDelays', () => {
	it('spaces the flips evenly in draw order, whatever the rarities', () => {
		expect(flipDelays(4)).toEqual([0, 180, 360, 540]);
	});
});
