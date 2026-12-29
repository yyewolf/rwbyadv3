// What the arena and the dungeon draw alike: the fighters, the Grimm, their
// shots and telegraphs, the names and numbers over them. The world goes on a
// low-resolution canvas that is scaled up for the pixel look; text goes on top
// at full resolution. Where the floor sits, and what it looks like, is each
// mode's renderer's.

import { palette, alpha, mix, fonts } from '@rwby/design-core';
import type { Body, LiveFight } from './fight.svelte';
import type { JoyState } from './input';
import type { Shot, Telegraph } from './net';
import type { Track } from './timeline';
import { TAU, charSprite, drawGrimm, drawMound, outlined } from './sprites';

export const LOW = 2; // world px per low-res pixel

/** The fight as the renderers read it, whatever its snapshots carry besides. */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type AnyFight = LiveFight<any>;

export type Fx = {
	k: string;
	x: number;
	y: number;
	dx?: number;
	dy?: number;
	/** a slash's shape */
	s?: string;
	t: number;
	d: number;
};

// How each melee shape swings, matching its reach and arc on the server
// (tuning.go meleeForms): radius in low-res pixels, half the arc in radians.
const SWINGS: Record<string, { r: number; half: number; w: number }> = {
	slash: { r: 18, half: 0.9, w: 2 },
	sweep: { r: 20, half: 1.7, w: 2 },
	heavy: { r: 20, half: 0.75, w: 4 }
};

export type FloatText = {
	x: number;
	y: number;
	n: string | number;
	col: string;
	size: number;
	t: number;
	d: number;
	vx: number;
};

/** One Grimm on the floor: where it is shown, and what the server last said. */
export type Foe = {
	x: number;
	y: number;
	track: Track;
	fx: number;
	fy: number;
	r: number;
	body: string;
	card: string;
	/** idle, wind, charge, reel (staggered) or under (burrowed) */
	st: string;
	fl?: boolean;
	el?: boolean;
	rage?: boolean;
	hp: number;
	mhp: number;
};

/** Where the world lands on the screen: device px of its origin, and per world px. */
export type View = { ox: number; oy: number; scale: number };

const RIM = [
	[1, 0],
	[-1, 0],
	[0, 1],
	[0, -1]
];

/** A shadow, the wind-up's glow, and the Grimm in its outline. */
export function drawFoe(c: CanvasRenderingContext2D, e: Foe, now: number, still: boolean): void {
	const x = e.x / LOW;
	const y = e.y / LOW;
	if (e.st === 'under') {
		drawMound(c, x, y, still ? 0 : now);
		return;
	}
	const g = drawGrimm(e, now, e.st === 'idle' || e.st === 'charge');
	c.fillStyle = alpha(palette.teamBlack, 0.4);
	c.beginPath();
	c.ellipse(x, y + 4, e.r / LOW + 2, (e.r / LOW) * 0.6, 0, 0, TAU);
	c.fill();
	if (e.st === 'wind') {
		c.fillStyle = alpha(palette.danger, 0.25 + 0.15 * Math.sin(now * 20));
		c.beginPath();
		c.arc(x, y, e.r / LOW + 4, 0, TAU);
		c.fill();
	}
	// a staggered Grimm sways where it stands
	const sway = e.st === 'reel' && !still ? Math.sin(now * 30) * 2 : 0;
	// an elite is drawn as much bigger as its body is (eliteSize)
	const size = Math.round(g.width * (e.el ? 1.2 : 1));
	const gx = Math.round(x - size / 2 + sway);
	const gy = Math.round(y - size / 2);
	const rage = mix(palette.danger, palette.torch, 0.5);
	const rim = outlined(g, e.rage ? rage : e.el ? palette.teamYellow : palette.canvas6);
	for (const [dx, dy] of RIM) c.drawImage(rim, gx + dx, gy + dy, size, size);
	c.drawImage(g, gx, gy, size, size);
}

/** The shots in flight, flown on by the snapshot's age: Grimm's red, players' gold. */
export function drawShots(
	c: CanvasRenderingContext2D,
	shots: readonly Shot[] | undefined,
	age: number
): void {
	for (const [px, py, vx, vy, hostile, r] of shots ?? []) {
		const x = (px + vx * age) / LOW;
		const y = (py + vy * age) / LOW;
		if (r > 0) {
			// a thrown rock, its red rim the part that hurts
			c.fillStyle = palette.danger;
			c.beginPath();
			c.arc(x, y, r / LOW, 0, TAU);
			c.fill();
			c.fillStyle = palette.canvas5;
			c.beginPath();
			c.arc(x, y, r / LOW - 2, 0, TAU);
			c.fill();
			continue;
		}
		const col = hostile ? palette.danger : palette.torchBright;
		c.fillStyle = col;
		c.fillRect(x - 1, y - 1, 3, 3);
		c.fillStyle = alpha(col, 0.4);
		c.fillRect(x - 2, y - 2, 5, 5);
	}
}

function viewOf(fx: number, fy: number): { v: 'side' | 'down' | 'up'; flip: boolean } {
	if (Math.abs(fx) > Math.abs(fy)) return { v: 'side', flip: fx < 0 };
	return { v: fy > 0 ? 'down' : 'up', flip: false };
}

/** The players, in the order given; the local one stands on a ring. */
export function drawPlayers(
	c: CanvasRenderingContext2D,
	fight: AnyFight,
	bodies: [number, Body][],
	dt: number
): void {
	for (const [id, e] of bodies) {
		const sp = e.s;
		const who = fight.roster.get(id);
		if (!who) continue;
		const isMe = id === fight.meId;
		const [fx, fy] = isMe ? fight.facing : [sp.fx, sp.fy];
		const { v, flip } = viewOf(fx, fy);
		const moving = isMe ? fight.moving : !!sp.mv;
		if (moving) e.walk += dt * 9;
		let frame = moving ? Math.floor(e.walk) % 4 : 0;
		if (isMe ? fight.attackAnim > 0 : sp.a === 'attack') frame = 4;
		const spr = charSprite(who.body, who.pal, v, frame);
		const x = Math.round(e.x / LOW);
		const y = Math.round(e.y / LOW);
		c.fillStyle = alpha(palette.teamBlack, 0.4);
		c.beginPath();
		c.ellipse(x, y + 1, 5, 2, 0, 0, TAU);
		c.fill();
		if (isMe) {
			c.strokeStyle = alpha(palette.torch, 0.8);
			c.lineWidth = 1;
			c.beginPath();
			c.ellipse(x, y + 1, 7, 3, 0, 0, TAU);
			c.stroke();
		}
		c.save();
		if (sp.dn) {
			c.globalAlpha = 0.6;
			c.filter = 'grayscale(1)';
			c.translate(x, y - 3);
			c.rotate(Math.PI / 2);
			c.drawImage(spr, -6, -8);
		} else {
			if (isMe ? fight.pred.motion : sp.rl) c.globalAlpha = 0.55;
			const bob = frame === 1 || frame === 3 ? -1 : 0;
			c.translate(x, y + bob);
			if (flip) c.scale(-1, 1);
			c.drawImage(spr, -6, -15);
		}
		c.restore();
	}
}

/** A health bar centred on X, Y its top edge. */
export function drawBar(
	g: CanvasRenderingContext2D,
	X: number,
	Y: number,
	w: number,
	h: number,
	frac: number,
	col: string
): void {
	g.fillStyle = palette.teamBlack;
	g.fillRect(X - w / 2 - 1, Y - 1, w + 2, h + 2);
	g.fillStyle = col;
	g.fillRect(X - w / 2, Y, w * frac, h);
}

/** Everyone's name, and the others' health. */
export function drawNames(
	g: CanvasRenderingContext2D,
	view: View,
	fight: AnyFight,
	bodies: [number, Body][],
	dpr: number
): void {
	g.textAlign = 'center';
	g.font = `600 ${Math.round(11 * dpr)}px ${fonts.display}`;
	for (const [id, e] of bodies) {
		const who = fight.roster.get(id);
		if (!who) continue;
		const isMe = id === fight.meId;
		const X = view.ox + e.x * view.scale;
		const Y = view.oy + (e.y - 36) * view.scale;
		g.fillStyle = alpha(palette.teamBlack, 0.67);
		g.fillText(who.name, X + 1, Y + 1);
		g.fillStyle = isMe ? palette.torchBright : palette.inkHi;
		g.fillText(who.name, X, Y);
		if (!isMe) {
			const s = view.scale;
			drawBar(g, X, Y + 4, 28 * s, 3 * s, e.s.mhp > 0 ? e.s.hp / e.s.mhp : 0, palette.danger);
		}
	}
}

/** Advance and draw the numbers floating off the hits. */
export function drawTexts(
	g: CanvasRenderingContext2D,
	view: View,
	texts: FloatText[],
	dt: number,
	dpr: number
): void {
	for (let i = texts.length - 1; i >= 0; i--) {
		const t = texts[i];
		t.t += dt;
		if (t.t >= t.d) {
			texts.splice(i, 1);
			continue;
		}
		const p = t.t / t.d;
		const X = view.ox + (t.x + t.vx * p) * view.scale;
		const Y = view.oy + (t.y - 30 * p) * view.scale;
		g.globalAlpha = 1 - p * p;
		g.font = `700 ${Math.round(t.size * dpr * (p < 0.12 ? 1.3 : 1))}px ${fonts.display}`;
		g.fillStyle = palette.teamBlack;
		g.fillText(String(t.n), X + 2, Y + 2);
		g.fillStyle = t.col;
		g.fillText(String(t.n), X, Y);
	}
	g.globalAlpha = 1;
}

/** The thumb's joystick, while it is held. */
export function drawJoystick(
	g: CanvasRenderingContext2D,
	joy: JoyState | undefined,
	dpr: number
): void {
	if (!joy || joy.id === null) return;
	const col = alpha(palette.inkHi, 0.35);
	g.strokeStyle = col;
	g.lineWidth = 3 * dpr;
	g.beginPath();
	g.arc(joy.ox * dpr, joy.oy * dpr, 45 * dpr, 0, TAU);
	g.stroke();
	g.fillStyle = col;
	const dx = joy.x - joy.ox;
	const dy = joy.y - joy.oy;
	const l = Math.min(45, Math.hypot(dx, dy)) / (Math.hypot(dx, dy) || 1);
	g.beginPath();
	g.arc((joy.ox + dx * l) * dpr, (joy.oy + dy * l) * dpr, 18 * dpr, 0, TAU);
	g.fill();
}

/** Let the screen shake die down, and say how far off it is this frame. */
export function shakeOff(fight: { shake: number }, dt: number, still: boolean): [number, number] {
	if (fight.shake <= 0) return [0, 0];
	fight.shake = Math.max(0, fight.shake - dt);
	if (still) return [0, 0];
	const off = () => (Math.random() - 0.5) * 40 * fight.shake;
	return [off(), off()];
}

/** One telegraph: the red zone that fills up before it hits. age is how old its snapshot is. */
export function drawTele(c: CanvasRenderingContext2D, t: Telegraph, now: number, age = 0): void {
	const p = 1 - Math.max(0, t.t - age) / t.tt;
	const x = t.x / LOW;
	const y = t.y / LOW;
	const R = t.r / LOW;
	const angle = Math.atan2(t.dy, t.dx);
	const r2 = t.r2 ?? t.r;
	const arc = t.arc ?? 0;
	const w = t.w ?? 0;
	const path = (k: number) => {
		c.beginPath();
		if (t.k === 'circle') c.arc(x, y, R * k, 0, TAU);
		else if (t.k === 'ring') {
			c.arc(x, y, R + ((r2 - t.r) / LOW) * k, 0, TAU);
			c.moveTo(x + R, y); // no line from the outer edge to the inner one
			c.arc(x, y, R, 0, TAU, true);
		} else if (t.k === 'cone') {
			c.moveTo(x, y);
			c.arc(x, y, R * k, angle - arc / 2, angle + arc / 2);
			c.closePath();
		} else if (t.k === 'line') {
			const hw = w / LOW / 2;
			const L = R * k;
			const nx = -t.dy;
			const ny = t.dx;
			c.moveTo(x + nx * hw, y + ny * hw);
			c.lineTo(x + nx * hw + t.dx * L, y + ny * hw + t.dy * L);
			c.lineTo(x - nx * hw + t.dx * L, y - ny * hw + t.dy * L);
			c.lineTo(x - nx * hw, y - ny * hw);
			c.closePath();
		}
	};
	const blink = p > 0.75 && Math.floor(now * 16) % 2 === 0;
	path(1);
	c.fillStyle = blink ? alpha(palette.danger, 0.32) : alpha(palette.danger, 0.16);
	c.fill('evenodd');
	c.strokeStyle = alpha(palette.danger, 0.85);
	c.lineWidth = 1;
	c.stroke();
	path(Math.max(0.02, p));
	c.fillStyle = alpha(palette.danger, 0.3);
	c.fill('evenodd');
}

/** Advance and draw the low-res effects. */
export function drawFx(c: CanvasRenderingContext2D, fx: Fx[], dt: number): void {
	for (let i = fx.length - 1; i >= 0; i--) {
		const f = fx[i];
		f.t += dt;
		const p = f.t / f.d;
		if (p >= 1) {
			fx.splice(i, 1);
			continue;
		}
		const x = f.x / LOW;
		const y = f.y / LOW;
		c.save();
		if (f.k === 'slash') {
			const a = Math.atan2(f.dy ?? 0, f.dx ?? 0);
			c.strokeStyle = alpha(palette.inkHi, 1 - p);
			c.beginPath();
			if (f.s === 'jab') {
				// a jab is a straight line out, not a swing
				const from = 10 + p * 14;
				c.lineWidth = 2;
				c.moveTo(x + Math.cos(a) * from, y + Math.sin(a) * from);
				c.lineTo(x + Math.cos(a) * 42, y + Math.sin(a) * 42);
			} else {
				const s = SWINGS[f.s ?? 'slash'] ?? SWINGS.slash;
				c.lineWidth = s.w;
				c.arc(x, y, s.r + p * 6, a - s.half + p * 0.6, a + s.half + p * 0.6);
			}
			c.stroke();
		} else if (f.k === 'dust') {
			c.fillStyle = alpha(palette.inkLo, 0.5 * (1 - p));
			for (let k = 0; k < 4; k++) c.fillRect(x - 4 + k * 3, y + 6 - p * 4 - (k % 2) * 2, 2, 2);
		} else if (f.k === 'spark') {
			c.fillStyle = alpha(palette.torchBright, 1 - p);
			for (let k = 0; k < 5; k++) {
				const a = k * 1.3;
				c.fillRect(x + Math.cos(a) * p * 14, y + Math.sin(a) * p * 14, 2, 2);
			}
		} else if (f.k === 'sem') {
			c.strokeStyle = alpha(palette.teamYellow, 1 - p);
			c.lineWidth = 3;
			c.beginPath();
			c.arc(x, y, 10 + p * 60, 0, TAU);
			c.stroke();
			c.strokeStyle = alpha(palette.inkHi, 0.6 * (1 - p));
			c.lineWidth = 1;
			c.beginPath();
			c.arc(x, y, 6 + p * 45, 0, TAU);
			c.stroke();
		} else if (f.k === 'rage') {
			c.strokeStyle = alpha(palette.danger, 1 - p);
			c.lineWidth = 3;
			c.beginPath();
			c.arc(x, y, 16 + p * 70, 0, TAU);
			c.stroke();
		} else if (f.k === 'boom') {
			c.fillStyle = alpha(palette.danger, 0.35 * (1 - p));
			c.beginPath();
			c.arc(x, y, 8 + p * 20, 0, TAU);
			c.fill();
		}
		c.restore();
	}
}
