// Client-side prediction for the local player. Its inputs apply at once; each
// snapshot then says where the server had it at some past moment, and what the
// player did since is played again from there. When both sides agree, which is
// nearly always, nothing moves; when they do not, the difference fades out.

/** How far a roll or a dash goes and how long it takes; the welcome says. */
export type Travel = { dist: number; time: number };

/** A roll or a dash under way. */
export type Motion = { dx: number; dy: number; t: number; dist: number; time: number };

/** How a mode's world pushes a circle around: bound geometry, the radius rides along. */
export type Collide = (x: number, y: number, r: number) => { x: number; y: number };

export type Circle = { x: number; y: number; r: number };

/** What the arena's floor is made of. */
export type ArenaFloor = {
	w: number;
	h: number;
	wall: number;
	pillars: { p: { X: number; Y: number }; r: number }[];
};

/** Push a point out of one circle; the server's pushOut. */
function pushOut(x: number, y: number, r: number, c: Circle): { x: number; y: number } {
	let dx = x - c.x;
	let dy = y - c.y;
	let l = Math.hypot(dx, dy);
	if (l >= r + c.r) return { x, y };
	if (l < 1e-6) {
		dx = 0;
		dy = 1;
		l = 1;
	}
	return { x: c.x + (dx * (r + c.r)) / l, y: c.y + (dy * (r + c.r)) / l };
}

/** The arena's collision: the pillars, then the walls. */
export function arenaCollide(floor: ArenaFloor): Collide {
	return (x, y, r) => {
		let p = { x, y };
		for (const c of floor.pillars) p = pushOut(p.x, p.y, r, { x: c.p.X, y: c.p.Y, r: c.r });
		return {
			x: Math.max(floor.wall + r, Math.min(floor.w - floor.wall - r, p.x)),
			y: Math.max(floor.wall + r, Math.min(floor.h - floor.wall - r, p.y))
		};
	};
}

/** A floor with Grimm standing on it; the order is the server's World.collide. */
export function withBodies(floor: Collide, bodies: Circle[]): Collide {
	return (x, y, r) => {
		let p = floor(x, y, r);
		for (const b of bodies) p = pushOut(p.x, p.y, r, b);
		return floor(p.x, p.y, r);
	};
}

/** What the server's snapshot says about the local player. */
type Truth = { x: number; y: number; sq: number; sa: number; dn?: number };

/** One stretch at a constant speed, starting at a moment of the player's clock. */
type Stretch = { at: number; dt: number; vx: number; vy: number };

/** Past this distance the server moved the player on purpose: follow at once. */
const SNAP = 90;
/** How fast a disagreement fades, per second. */
const FADE = 12;

export class Prediction {
	/** Where the player is shown. */
	x = 0;
	y = 0;
	r = 12;
	ready = false;
	motion: Motion | null = null;
	/** The player's own clock: the seconds predicted so far. */
	clock = 0;
	/** The moment of that clock the last snapshot showed. */
	seen = 0;

	// Where the player really is, as far as the client can tell. What is shown
	// sits a fading offset away from it.
	private px = 0;
	private py = 0;
	private offX = 0;
	private offY = 0;
	private done: Stretch[] = [];
	private sent: { sq: number; at: number }[] = [];

	/** A fresh connection: start from its first snapshot. */
	reset(): void {
		this.jump();
		this.motion = null;
		this.done = [];
		this.sent = [];
	}

	/** The player is about to appear elsewhere: do not glide there. */
	jump(): void {
		this.ready = false;
	}

	startMotion(dir: [number, number], m: Travel): void {
		this.motion = { dx: dir[0], dy: dir[1], t: 0, dist: m.dist, time: m.time };
	}

	/** An input leaves now: the server will say how long it had been in force. */
	sending(sq: number): void {
		this.sent.push({ sq, at: this.clock });
		if (this.sent.length > 240) this.sent.shift();
	}

	/** Play one frame with the current direction and move speed. */
	step(dt: number, dir: [number, number], speed: number, collide: Collide): void {
		let left = dt;
		while (this.motion && left > 1e-9) {
			const m = this.motion;
			const slice = Math.min(left, m.time - m.t);
			this.stretch(slice, (m.dx * m.dist) / m.time, (m.dy * m.dist) / m.time, collide);
			m.t += slice;
			left -= slice;
			if (m.t >= m.time - 1e-9) this.motion = null;
		}
		if (left > 1e-9) this.stretch(left, dir[0] * speed, dir[1] * speed, collide);
		const keep = Math.exp(-dt * FADE);
		this.offX *= keep;
		this.offY *= keep;
		this.show();
	}

	/** Take the server's word for the past and play the present again on top. */
	reconcile(me: Truth, collide: Collide): void {
		// Until the server answers to an input of this connection, it shows the
		// player as they were before the first one.
		const i = this.sent.findIndex((s) => s.sq === me.sq);
		const seen = i < 0 ? this.sent[0]?.at : this.sent[i].at + me.sa;
		this.seen = Math.min(this.clock, seen ?? this.clock);
		if (i > 0) this.sent.splice(0, i);
		this.done = this.done.filter((s) => s.at + s.dt > this.seen);
		if (me.dn) {
			this.motion = null;
			this.done = [];
		}

		let p = { x: me.x, y: me.y };
		for (const s of this.done) {
			// Like the server, only who moves is pushed: a Grimm may lean on
			// someone standing still.
			if (!s.vx && !s.vy) continue;
			const dt = s.at + s.dt - Math.max(s.at, this.seen);
			p = collide(p.x + s.vx * dt, p.y + s.vy * dt, this.r);
		}
		this.offX += this.px - p.x;
		this.offY += this.py - p.y;
		if (!this.ready || Math.hypot(this.offX, this.offY) > SNAP) this.offX = this.offY = 0;
		this.ready = true;
		this.px = p.x;
		this.py = p.y;
		this.show();
	}

	private stretch(dt: number, vx: number, vy: number, collide: Collide): void {
		this.done.push({ at: this.clock, dt, vx, vy });
		this.clock += dt;
		if (!vx && !vy) return;
		const p = collide(this.px + vx * dt, this.py + vy * dt, this.r);
		this.px = p.x;
		this.py = p.y;
	}

	private show(): void {
		this.x = this.px + this.offX;
		this.y = this.py + this.offY;
	}
}
