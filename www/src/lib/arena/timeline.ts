// Everyone but the local player is shown a moment in the past, between two
// snapshots that already arrived, so they move at their true speed however
// unevenly the snapshots come in.

/** Seconds between two server steps. */
export const TICK = 0.05;
/** How far in the past the others are shown: a step, and one to spare. */
export const DELAY = 0.1;

/** What time it is on the server, judged from the steps its snapshots carry. */
export class ServerClock {
	// The local time of step 0. The quickest snapshots tell it best; it creeps
	// back up in case the connection got slower for good.
	private base: number | null = null;
	private step = 0;

	reset(): void {
		this.base = null;
	}

	/** A snapshot of the given step arrived. */
	sync(step: number, now: number): void {
		this.step = step;
		const base = now - step * TICK;
		if (this.base === null || Math.abs(base - this.base) > 1) this.base = base;
		else this.base += (base - this.base) * (base < this.base ? 0.25 : 0.02);
	}

	/** The server's time, in seconds since its first step. */
	time(now: number): number {
		return this.base === null ? 0 : now - this.base;
	}

	/** How old the last snapshot is, a step or two at most: what flies or
	 * counts down between snapshots moves on by this much. */
	age(now: number): number {
		return Math.max(0, Math.min(2 * TICK, this.time(now) - this.step * TICK));
	}
}

/** Farther than anything moves in a step: it was put there, so do not glide. */
const LEAP = 160;

/** Where one body was at the last few snapshots. */
export class Track {
	private samples: { t: number; x: number; y: number }[] = [];

	push(t: number, x: number, y: number): void {
		this.samples.push({ t, x, y });
		if (this.samples.length > 12) this.samples.shift();
	}

	/** The last known position. */
	get latest(): { x: number; y: number } {
		return this.samples[this.samples.length - 1];
	}

	at(t: number): { x: number; y: number } {
		const s = this.samples;
		let i = s.length - 1;
		while (i > 0 && s[i].t > t) i--;
		const a = s[i];
		const b = s[i + 1];
		if (!b || t <= a.t || Math.hypot(b.x - a.x, b.y - a.y) > LEAP) return a;
		const k = (t - a.t) / (b.t - a.t);
		return { x: a.x + (b.x - a.x) * k, y: a.y + (b.y - a.y) * k };
	}
}
