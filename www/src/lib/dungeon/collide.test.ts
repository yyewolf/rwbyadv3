import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { arenaCollide, withBodies, type Collide } from '../arena/predict';
import { roomCollide } from './drawRoom';

// Written by the server's own collision (engine_test.go, TestCollisionFixture).
type P = [number, number];
const fx: {
	rows: string[];
	r: number;
	bodies: P[];
	bodyR: number;
	from: P[];
	open: P[];
	locked: P[];
	arena: P[];
	pillars: { p: { X: number; Y: number }; r: number }[];
	world: [number, number, number];
} = JSON.parse(
	readFileSync(
		new URL('../../../../internal/live/testdata/collision.golden', import.meta.url),
		'utf8'
	)
);

const bodies = fx.bodies.map(([x, y]) => ({ x, y, r: fx.bodyR }));
const [w, h, wall] = fx.world;

describe('the client collides like the server', () => {
	const same = (floor: Collide, want: P[]) => {
		const collide = withBodies(floor, bodies);
		const off = fx.from.flatMap(([x, y], i) => {
			const p = collide(x, y, fx.r);
			const d = Math.hypot(p.x - want[i][0], p.y - want[i][1]);
			return d > 0.01 ? [`${x},${y} went to ${p.x},${p.y}, the server says ${want[i]}`] : [];
		});
		expect(off).toEqual([]);
	};
	it('in an open room', () => same(roomCollide(fx.rows, false), fx.open));
	it('in a locked room', () => same(roomCollide(fx.rows, true), fx.locked));
	it('in the arena', () => same(arenaCollide({ w, h, wall, pillars: fx.pillars }), fx.arena));
});
