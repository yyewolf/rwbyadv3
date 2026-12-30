import { describe, expect, it } from 'vitest';
import { Prediction, withBodies, type Collide } from './predict';
import { shakeOff } from './scene';
import { DELAY, ServerClock, TICK, Track } from './timeline';

const SPEED = 160;
const FRAME = 1 / 60;
const open: Collide = (x, y) => ({ x, y });
const ROLL = { dist: 148, time: 0.25 };

/**
 * A 60 fps client against a server that steps at 20 Hz and plays each input
 * from the moment it arrives, as World.catchUp does. Each way takes between
 * delay and delay + jitter, in order.
 */
function play(delay: number, jitter: number, plan: (t: number) => { dir: number; roll?: boolean }) {
	const pred = new Prediction();
	pred.reconcile({ x: 100, y: 0, sq: 0, sa: 0 }, open);
	const server = { x: 100, dir: 0, sq: 0, arrived: 0, at: 0, roll: 0 };
	const advance = (t: number) => {
		let dt = t - server.at;
		const rolling = Math.min(dt, server.roll);
		server.x += (ROLL.dist / ROLL.time) * rolling;
		server.roll -= rolling;
		dt -= rolling;
		server.x += server.dir * SPEED * dt;
		server.at = t;
	};
	let seed = 1;
	const lag = () => delay + ((seed = (seed * 16807) % 2147483647) / 2147483647) * jitter;
	const up: { at: number; dir: number; sq: number; roll?: boolean }[] = [];
	const down: { at: number; x: number; sq: number; sa: number }[] = [];
	const after = (q: { at: number }[], t: number) => Math.max(t + lag(), q.at(-1)?.at ?? 0);
	const moves: { t: number; dx: number; dir: number; rolling: boolean }[] = [];
	let sq = 0;
	let tick = TICK;
	let lastDir = NaN;
	let lastSend = -1;
	for (let n = 0; n < 60 * 8; n++) {
		const t = n * FRAME;
		for (;;) {
			const input = up[0]?.at ?? Infinity;
			if (Math.min(input, tick) > t) break;
			if (input <= tick) {
				const m = up.shift()!;
				advance(m.at);
				server.dir = m.dir;
				server.sq = m.sq;
				server.arrived = m.at;
				if (m.roll) server.roll = ROLL.time;
			} else {
				advance(tick);
				down.push({ at: after(down, tick), x: server.x, sq: server.sq, sa: tick - server.arrived });
				tick += TICK;
			}
		}
		const before = pred.x;
		while (down[0]?.at <= t) pred.reconcile({ y: 0, ...down.shift()! }, open);
		const { dir, roll } = plan(t);
		if (dir !== lastDir || roll || t - lastSend >= 0.1) {
			up.push({ at: after(up, t), dir, sq: ++sq, roll });
			pred.sending(sq);
			lastDir = dir;
			lastSend = t;
		}
		if (roll) pred.startMotion([1, 0], ROLL);
		const rolling = pred.motion !== null;
		pred.step(FRAME, [dir, 0], SPEED, open);
		moves.push({ t, dx: pred.x - before, dir, rolling });
	}
	return moves;
}

const wobble = (moves: ReturnType<typeof play>) =>
	Math.max(
		...moves
			.filter((m) => !m.rolling && m.t > 0.5)
			.map((m) => Math.abs(m.dx - m.dir * SPEED * FRAME))
	);

describe('Prediction', () => {
	it('walks at an even speed on a steady connection, whatever its delay', () => {
		for (const delay of [0, 0.03, 0.05, 0.1]) {
			expect(wobble(play(delay, 0, () => ({ dir: 1 })))).toBeLessThan(0.01);
		}
	});

	it('turns and rolls without a correction', () => {
		const turning = play(0.05, 0, (t) => ({
			dir: Math.floor(t * 3) % 3 === 0 ? 1 : Math.floor(t * 3) % 3 === 1 ? -1 : 0,
			roll: Math.abs(t - 3) < FRAME / 2
		}));
		// The rest is the frame the server hears of a turn in.
		expect(wobble(turning)).toBeLessThan(0.1);
	});

	it('smooths an uneven connection to under a pixel a frame', () => {
		expect(wobble(play(0.05, 0.02, () => ({ dir: 1 })))).toBeLessThan(1);
	});

	it('keeps its first steps while the server has yet to hear of them', () => {
		const pred = new Prediction();
		// The player reloaded: the server still answers to an input of before.
		pred.reconcile({ x: 100, y: 0, sq: 500, sa: 9 }, open);
		pred.sending(1);
		for (let i = 0; i < 6; i++) {
			pred.step(FRAME, [1, 0], SPEED, open);
			pred.reconcile({ x: 100, y: 0, sq: 500, sa: 9 }, open);
		}
		expect(pred.x).toBeCloseTo(100 + 6 * SPEED * FRAME, 6);
	});

	it('stands still between two Grimm leaning on the player', () => {
		const crowd = withBodies(open, [
			{ x: 80, y: 0, r: 30 },
			{ x: 120, y: 0, r: 30 }
		]);
		const pred = new Prediction();
		for (let i = 0; i < 20; i++) {
			pred.sending(i + 1);
			pred.step(FRAME, [0, 0], SPEED, crowd);
			pred.reconcile({ x: 100, y: 0, sq: i, sa: 0 }, crowd);
			expect(pred.x).toBe(100);
		}
	});

	it('follows at once when the server puts the player elsewhere', () => {
		const pred = new Prediction();
		pred.reconcile({ x: 100, y: 0, sq: 0, sa: 0 }, open);
		pred.reconcile({ x: 110, y: 0, sq: 0, sa: 0 }, open);
		expect(pred.x).toBe(100);
		for (let i = 0; i < 60; i++) pred.step(FRAME, [0, 0], SPEED, open);
		expect(pred.x).toBeCloseTo(110, 1);
		pred.reconcile({ x: 700, y: 0, sq: 0, sa: 0 }, open);
		expect(pred.x).toBe(700);
	});
});

describe('the others', () => {
	it('move at their own speed however the snapshots come in', () => {
		const clock = new ServerClock();
		const track = new Track();
		const arrivals = Array.from({ length: 100 }, (_, k) => ({
			k,
			at: k * TICK + 0.05 + (k % 3) * 0.012
		}));
		const steps: number[] = [];
		let last: number | null = null;
		for (let t = 0; t < 4.5; t += FRAME) {
			while (arrivals[0]?.at <= t) {
				const { k, at } = arrivals.shift()!;
				clock.sync(k, at);
				track.push(k * TICK, k * 6, 0);
			}
			if (t < 0.5) continue;
			const { x } = track.at(clock.time(t) - DELAY);
			if (last !== null) steps.push(x - last);
			last = x;
		}
		// 6 px a step is 2 px a frame.
		expect(Math.min(...steps)).toBeGreaterThan(1.8);
		expect(Math.max(...steps)).toBeLessThan(2.2);
	});

	it('do not glide to where they were put', () => {
		const track = new Track();
		track.push(0, 0, 0);
		track.push(0.05, 500, 0);
		expect(track.at(0.04).x).toBe(0);
		expect(track.at(0.05).x).toBe(500);
	});
});

it('the screen stops shaking', () => {
	const fight = { shake: 0.25 };
	expect(shakeOff(fight, 0.05, false)).not.toEqual([0, 0]);
	for (let i = 0; i < 20; i++) shakeOff(fight, FRAME, false);
	expect(shakeOff(fight, FRAME, false)).toEqual([0, 0]);
	expect(shakeOff({ shake: 0.25 }, FRAME, true)).toEqual([0, 0]);
});
