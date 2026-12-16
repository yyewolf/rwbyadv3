import { describe, expect, it } from 'vitest';
import { dodgeDir, inTelegraph } from './dodge';
import type { Telegraph } from './net';

const tg = (o: Partial<Telegraph>): Telegraph => ({
	id: 1,
	k: 'circle',
	x: 0,
	y: 0,
	dx: 1,
	dy: 0,
	r: 50,
	t: 0.5,
	tt: 1,
	...o
});

const close = (a: [number, number], b: [number, number]) => {
	expect(a[0]).toBeCloseTo(b[0]);
	expect(a[1]).toBeCloseTo(b[1]);
};

describe('inTelegraph', () => {
	it('counts the player radius at the edge', () => {
		expect(inTelegraph(tg({}), { x: 58, y: 0 }, 10)).toBe(true);
		expect(inTelegraph(tg({}), { x: 61, y: 0 }, 10)).toBe(false);
	});
	it('leaves the eye of a ring safe', () => {
		const ring = tg({ k: 'ring', r: 50, r2: 100 });
		expect(inTelegraph(ring, { x: 20, y: 0 }, 5)).toBe(false);
		expect(inTelegraph(ring, { x: 70, y: 0 }, 5)).toBe(true);
	});
	it('only covers the cone in front', () => {
		const cone = tg({ k: 'cone', r: 100, arc: Math.PI / 2 });
		expect(inTelegraph(cone, { x: 60, y: 10 }, 5)).toBe(true);
		expect(inTelegraph(cone, { x: -60, y: 0 }, 5)).toBe(false);
	});
	it('covers a line along its length', () => {
		const line = tg({ k: 'line', r: 200, w: 20 });
		expect(inTelegraph(line, { x: 150, y: 8 }, 5)).toBe(true);
		expect(inTelegraph(line, { x: 150, y: 30 }, 5)).toBe(false);
	});
});

describe('dodgeDir', () => {
	it('rolls out of a circle, away from its centre', () => {
		close(dodgeDir({ x: 10, y: 0 }, 5, [tg({})], [], [0, -1]), [1, 0]);
	});
	it('rolls sideways out of a line, on the side the player stands', () => {
		const line = tg({ k: 'line', r: 200, w: 40 });
		close(dodgeDir({ x: 100, y: 5 }, 5, [line], [], [1, 0]), [0, 1]);
		close(dodgeDir({ x: 100, y: -5 }, 5, [line], [], [1, 0]), [0, -1]);
	});
	it('rolls into the eye of a ring when it is nearer', () => {
		const ring = tg({ k: 'ring', r: 50, r2: 100 });
		close(dodgeDir({ x: 60, y: 0 }, 5, [ring], [], [0, 1]), [-1, 0]);
		close(dodgeDir({ x: 90, y: 0 }, 5, [ring], [], [0, 1]), [1, 0]);
	});
	it('dodges the telegraph that lands first', () => {
		const late = tg({ id: 1, x: 0, t: 0.9 });
		const soon = tg({ id: 2, x: 40, t: 0.1 });
		close(dodgeDir({ x: 20, y: 0 }, 5, [late, soon], [], [0, 1]), [-1, 0]);
	});
	it('backs away from the nearest enemy outside any telegraph', () => {
		const far = { x: 0, y: 500 };
		const near = { x: 100, y: 0 };
		close(dodgeDir({ x: 0, y: 0 }, 5, [], [far, near], [0, 1]), [-1, 0]);
	});
	it('keeps the facing with nothing around', () => {
		close(dodgeDir({ x: 0, y: 0 }, 5, [], [], [0, -1]), [0, -1]);
	});
});
