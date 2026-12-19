import { describe, expect, it } from 'vitest';
import { buffLabel, pips } from './dust';

describe('pips', () => {
	it('lights one pip per buff and dims the rest', () => {
		expect(pips(1, 3)).toEqual([true, false, false]);
	});

	it('lights every pip at the cap', () => {
		expect(pips(3, 3)).toEqual([true, true, true]);
	});

	it('dims every pip on a fresh card', () => {
		expect(pips(0, 3)).toEqual([false, false, false]);
	});
});

describe('buffLabel', () => {
	it('names the price while the player can afford the buff', () => {
		expect(buffLabel({ buffCost: 6, dust: 10 })).toEqual({ text: 'Buff (6 ✨)', disabled: false });
		expect(buffLabel({ buffCost: 3, dust: 3 })).toEqual({ text: 'Buff (3 ✨)', disabled: false });
	});

	it('gives way to Fully buffed at the cap', () => {
		expect(buffLabel({ buffCost: null, dust: 10 })).toEqual({
			text: 'Fully buffed',
			disabled: true
		});
	});

	it('disables with the missing amount when the balance is short', () => {
		expect(buffLabel({ buffCost: 6, dust: 2 })).toEqual({ text: 'Need 4 more ✨', disabled: true });
	});
});
