import { describe, expect, it } from 'vitest';
import { arc } from './touchArc';

const BIG = 88;
const SMALL = 58;

describe('arc', () => {
	it('places nothing for no buttons', () => {
		expect(arc(0, SMALL)).toEqual({ r: 0, at: [] });
	});

	it('runs from straight left to straight up', () => {
		const { r, at } = arc(3, SMALL);
		expect(at[0]).toEqual([-r, 0]);
		expect(at[at.length - 1]).toEqual([0, r]);
	});

	// At most 4 skills (internal/live skillsFor): 3 others + roll + semblance.
	for (let n = 1; n <= 5; n++) {
		it(`keeps ${n} buttons clear of each other and of the attack`, () => {
			const { at } = arc(n, SMALL);
			for (const [x, y] of at) expect(Math.hypot(x, y)).toBeGreaterThanOrEqual((BIG + SMALL) / 2);
			for (let k = 1; k < at.length; k++) {
				const d = Math.hypot(at[k][0] - at[k - 1][0], at[k][1] - at[k - 1][1]);
				expect(d).toBeGreaterThanOrEqual(SMALL);
			}
		});
	}
});
