// Client-side prediction for the local player: its inputs are applied at
// once, then the server's corrections are folded in gently (reconciliation).
// The other players are simply interpolated towards their last snapshot
// position.

import type { PlayerSnap } from './net';

/** A roll or a dash: a fixed distance travelled over a fixed time. */
export type Motion = { dx: number; dy: number; t: number; dist: number; time: number };

export const ROLL = { dist: 130, time: 0.22 };
export const DASH = { dist: 150, time: 0.18 };

export type DisplayEntity = {
	x: number;
	y: number;
	tx: number;
	ty: number;
	walk: number;
	s: PlayerSnap | null;
};

/** What the prediction collides against: the pillars, the boss and the walls. */
export type CollideWorld = {
	w: number;
	h: number;
	wall: number;
	r: number;
	pillars: { p: { X: number; Y: number }; r: number }[];
	boss: { x: number; y: number; r: number };
};

/** Push a point out of every obstacle, as the prototype did. */
export function collide(
	x: number,
	y: number,
	r: number,
	world: CollideWorld
): { x: number; y: number } {
	const push = (cx: number, cy: number, cr: number) => {
		let dx = x - cx;
		let dy = y - cy;
		let l = Math.hypot(dx, dy);
		if (l < r + cr) {
			if (l < 1e-6) {
				dx = 0;
				dy = 1;
				l = 1;
			}
			x = cx + (dx * (r + cr)) / l;
			y = cy + (dy * (r + cr)) / l;
		}
	};
	for (const p of world.pillars) push(p.p.X, p.p.Y, p.r);
	push(world.boss.x, world.boss.y, world.boss.r);
	x = Math.max(world.wall + r, Math.min(world.w - world.wall - r, x));
	y = Math.max(world.wall + r, Math.min(world.h - world.wall - r, y));
	return { x, y };
}

/** How a mode's world pushes a circle around: bound geometry, the radius rides along. */
export type Collide = (x: number, y: number, r: number) => { x: number; y: number };

/** The arena's collide, bound to its world: what the prediction steps against. */
export function arenaCollide(world: CollideWorld): Collide {
	return (x, y, r) => collide(x, y, r, world);
}

export class Prediction {
	x = 0;
	y = 0;
	r = 12;
	ready = false;
	motion: Motion | null = null;
	history: { sq: number; x: number; y: number }[] = [];

	/** A fresh connection: snap to the server's position on its first snapshot. */
	reset(): void {
		this.ready = false;
		this.motion = null;
		this.history.length = 0;
	}

	startMotion(dir: [number, number], m: { dist: number; time: number }): void {
		this.motion = { dx: dir[0], dy: dir[1], t: 0, dist: m.dist, time: m.time };
	}

	/** One prediction tick with the current input direction and move speed. */
	step(
		dt: number,
		me: { x: number; y: number; dn?: number } | null,
		moveDir: [number, number],
		speed: number,
		collide: Collide
	): void {
		if (!me) return;
		if (me.dn) {
			this.x = me.x;
			this.y = me.y;
			this.motion = null;
			return;
		}
		if (this.motion) {
			const m = this.motion;
			const p = collide(
				this.x + ((m.dx * m.dist) / m.time) * dt,
				this.y + ((m.dy * m.dist) / m.time) * dt,
				this.r
			);
			this.x = p.x;
			this.y = p.y;
			m.t += dt;
			if (m.t >= m.time) this.motion = null;
			return;
		}
		const [mx, my] = moveDir;
		if (mx || my) {
			const p = collide(this.x + mx * speed * dt, this.y + my * speed * dt, this.r);
			this.x = p.x;
			this.y = p.y;
		}
	}

	/**
	 * Reconcile: compare the server's position for our last processed input
	 * with where we were when we sent it, and fold the difference in gently.
	 */
	reconcile(me: { x: number; y: number; sq: number; dn?: number; rl?: boolean }): void {
		if (!this.ready) {
			this.x = me.x;
			this.y = me.y;
			this.ready = true;
			return;
		}
		if (me.dn) return;
		const h = this.history.find((e) => e.sq === me.sq);
		const bx = h ? h.x : this.x;
		const by = h ? h.y : this.y;
		const ex = me.x - bx;
		const ey = me.y - by;
		const err = Math.hypot(ex, ey);
		if (err > 90) {
			this.x = me.x;
			this.y = me.y;
			this.history.length = 0;
			return;
		}
		const k = me.rl || this.motion ? 0.1 : 0.3;
		this.x += ex * k;
		this.y += ey * k;
		for (const e of this.history) {
			e.x += ex * k;
			e.y += ey * k;
		}
		while (this.history.length && this.history[0].sq < me.sq) this.history.shift();
	}
}

/**
 * Smooth every entity towards its last snapshot position; the local player
 * follows the prediction instead. Returns the entities sorted by y, so the
 * lower ones are drawn over the upper ones.
 */
export function interpolateEntities(
	ents: Map<number, DisplayEntity>,
	meId: number,
	pred: { x: number; y: number; ready: boolean },
	dt: number
): [number, DisplayEntity][] {
	const list: [number, DisplayEntity][] = [];
	for (const [id, e] of ents) {
		if (id === meId && pred.ready) {
			e.x = pred.x;
			e.y = pred.y;
		} else {
			const k = 1 - Math.exp(-dt * 12);
			e.x += (e.tx - e.x) * k;
			e.y += (e.ty - e.y) * k;
		}
		list.push([id, e]);
	}
	list.sort((a, b) => a[1].y - b[1].y);
	return list;
}
