import { describe, expect, it } from 'vitest';
import { NewIds, eventSound } from './combat';

describe('eventSound', () => {
	it('passes the combat events through to the same id', () => {
		for (const k of ['hit', 'hurt', 'heal', 'down', 'boom', 'sem']) {
			expect(eventSound(k, true)).toBe(k);
			expect(eventSound(k, false)).toBe(k);
		}
	});

	it('silences the local slash and roll: the input already played them', () => {
		expect(eventSound('slash', true)).toBeNull();
		expect(eventSound('roll', true)).toBeNull();
		expect(eventSound('slash', false)).toBe('slash');
		expect(eventSound('roll', false)).toBe('roll');
	});

	it('maps clear to the latch and leaves pick to the pickup diff', () => {
		expect(eventSound('clear', true)).toBe('latch');
		expect(eventSound('stagger', false)).toBe('snarl');
		expect(eventSound('rage', false)).toBe('boss-enter');
		expect(eventSound('pick', true)).toBeNull();
		expect(eventSound('pick', false)).toBeNull();
	});

	it('is silent for anything unknown', () => {
		expect(eventSound('whatever', true)).toBeNull();
		expect(eventSound('whatever', false)).toBeNull();
	});
});

describe('NewIds', () => {
	it('returns the ids it has not seen before, and forgets ones that leave the list', () => {
		const ids = new NewIds();
		expect(ids.fresh([1, 2])).toEqual([1, 2]);
		expect(ids.fresh([2, 3])).toEqual([3]);
		// 1 was missing from [2, 3], so it counts as new when it comes back.
		expect(ids.fresh([1])).toEqual([1]);
	});
});
