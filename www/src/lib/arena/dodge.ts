// Smart dodge: where a roll goes when the player gives no direction. Out of
// the most urgent telegraph they stand in, sideways for cones and lines,
// since rolling straight back keeps them inside; otherwise away from the
// nearest enemy; otherwise the way they face.

import type { Telegraph } from './net';

type Pt = { x: number; y: number };

function norm(x: number, y: number): [number, number] | null {
	const l = Math.hypot(x, y);
	return l > 1e-6 ? [x / l, y / l] : null;
}

/** Whether a circle of radius r at p touches the telegraph's zone. */
export function inTelegraph(t: Telegraph, p: Pt, r: number): boolean {
	const dx = p.x - t.x;
	const dy = p.y - t.y;
	const d = Math.hypot(dx, dy);
	switch (t.k) {
		case 'circle':
			return d <= t.r + r;
		case 'ring':
			return d >= t.r - r && d <= (t.r2 ?? t.r) + r;
		case 'cone': {
			if (d > t.r + r) return false;
			if (d <= r) return true;
			const a = Math.abs(Math.atan2(t.dx * dy - t.dy * dx, t.dx * dx + t.dy * dy));
			return a <= (t.arc ?? 0) / 2 + Math.atan2(r, d);
		}
		case 'line': {
			const along = dx * t.dx + dy * t.dy;
			const across = Math.abs(dx * -t.dy + dy * t.dx);
			return along >= -r && along <= t.r + r && across <= (t.w ?? 0) / 2 + r;
		}
	}
	return false;
}

/** The way out of one telegraph, from p. */
export function escapeDir(t: Telegraph, p: Pt): [number, number] | null {
	const dx = p.x - t.x;
	const dy = p.y - t.y;
	const sideways = (): [number, number] => {
		// the side of the axis the player already stands on; dead centre goes left
		const cross = t.dx * dy - t.dy * dx;
		return cross >= 0 ? [-t.dy, t.dx] : [t.dy, -t.dx];
	};
	switch (t.k) {
		case 'circle':
			return norm(dx, dy) ?? sideways();
		case 'ring': {
			const d = Math.hypot(dx, dy);
			const out = norm(dx, dy) ?? sideways();
			// the nearer edge: back into the eye of the ring, or out past it
			return d - t.r < (t.r2 ?? t.r) - d ? [-out[0], -out[1]] : out;
		}
		case 'cone':
		case 'line':
			return sideways();
	}
	return null;
}

/** Where a roll without a direction goes. */
export function dodgeDir(
	me: Pt,
	r: number,
	telegraphs: readonly Telegraph[],
	enemies: Iterable<Pt>,
	facing: [number, number]
): [number, number] {
	let urgent: Telegraph | null = null;
	for (const t of telegraphs) {
		if (!inTelegraph(t, me, r)) continue;
		if (!urgent || t.t < urgent.t) urgent = t;
	}
	if (urgent) {
		const d = escapeDir(urgent, me);
		if (d) return d;
	}
	let best: Pt | null = null;
	let bd = Infinity;
	for (const e of enemies) {
		const d = (e.x - me.x) ** 2 + (e.y - me.y) ** 2;
		if (d < bd) {
			bd = d;
			best = e;
		}
	}
	if (best) {
		const d = norm(me.x - best.x, me.y - best.y);
		if (d) return d;
	}
	return facing;
}
