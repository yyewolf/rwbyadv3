import { describe, expect, it } from 'vitest';
import { nextGoal, parseGoals, timeLeft, type Hunt } from './hunt';

describe('timeLeft', () => {
	const now = Date.parse('2027-01-08T12:00:00Z');
	it.each([
		['2027-01-10T16:00:00Z', '2 d 4 h'],
		['2027-01-08T15:10:00Z', '3 h 10 min'],
		['2027-01-08T12:00:30Z', '1 min'],
		['2027-01-08T11:00:00Z', '0 min']
	])('%s', (at, want) => expect(timeLeft(at, now)).toBe(want));
});

describe('parseGoals', () => {
	it('reads rising goals', () => expect(parseGoals(' 10, 25 50 ')).toEqual([10, 25, 50]));
	it.each(['', '10, 10', '25, 10', '0, 5', '5, x', '1.5'])('refuses %j', (text) =>
		expect(parseGoals(text)).toBeNull()
	);
});

describe('nextGoal', () => {
	const hunt = (...released: boolean[]) =>
		({
			teams: released.map((r, i) => ({ name: `T${i}`, share: 0, goal: i + 1, released: r }))
		}) as Hunt;
	it('is the first locked team', () => expect(nextGoal(hunt(true, false, false))?.name).toBe('T1'));
	it('is the last once all are out', () => expect(nextGoal(hunt(true, true))?.name).toBe('T1'));
});
