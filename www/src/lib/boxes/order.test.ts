import { describe, expect, it } from 'vitest';
import { pauses, revealLength, sortByRarity } from './order';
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

describe('revealLength', () => {
	it('plays the short version for Common and Uncommon', () => {
		expect(revealLength(0)).toBe('short');
		expect(revealLength(1)).toBe('short');
	});
	it('plays the full version from Rare up', () => {
		for (const r of [2, 3, 4, 5]) expect(revealLength(r)).toBe('full');
	});
});

describe('pauses', () => {
	it('does not pause on Common or Uncommon', () => {
		expect(pauses(0)).toBe(false);
		expect(pauses(1)).toBe(false);
	});
	it('pauses on Rare or better', () => {
		for (const r of [2, 3, 4, 5]) expect(pauses(r)).toBe(true);
	});
});
