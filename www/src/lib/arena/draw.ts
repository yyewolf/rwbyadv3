// Rendering for the arena: the world is drawn at half resolution on a small
// canvas and scaled up with nearest-neighbour for the pixel look; text and
// numbers are drawn on top at full resolution. The camera follows the local
// player and never shows past the arena's edges.

import { palette, alpha, mix, fonts } from '@rwby/design-core';
import type { BossSnap, Circle, RosterEntry, Snapshot, Telegraph } from './net';
import { interpolateEntities, type DisplayEntity, type Prediction } from './predict';
import { TAU, charSprite, drawGrimm, outlined } from './sprites';
import type { JoyState } from './input';

export const LOW = 2; // world px per low-res pixel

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

export type BossDisplay = {
	x: number;
	y: number;
	tx: number;
	ty: number;
	fx: number;
	fy: number;
	r: number;
	body: string;
	moving: boolean;
	data: BossSnap | null;
};

export type RenderState = {
	snap: Snapshot | null;
	ents: Map<number, DisplayEntity>;
	roster: Map<number, RosterEntry>;
	meId: number;
	boss: BossDisplay;
	pred: Prediction;
	facing: [number, number];
	attackAnim: number;
	fx: Fx[];
	texts: FloatText[];
	now: number;
	joy: JoyState;
	/** whether the local player is walking right now */
	meMoving: boolean;
	/** screen shake, decayed by the renderer */
	shake: number;
};

// The camera shows about 620×400 world px, whatever the screen's shape.
const VIEW_AREA = 620 * 400;

export class Renderer {
	private ctx: CanvasRenderingContext2D;
	private low: HTMLCanvasElement;
	private lctx: CanvasRenderingContext2D;
	private floor: HTMLCanvasElement | null = null;

	private w = 0;
	private h = 0;
	private wall = 0;
	private pillars: Circle[] = [];

	scale = 1;
	ox = 0;
	oy = 0;
	private camX = 0;
	private camY = 0;
	private visW = 0;
	private visH = 0;

	constructor(private view: HTMLCanvasElement) {
		this.ctx = view.getContext('2d')!;
		this.low = document.createElement('canvas');
		this.lctx = this.low.getContext('2d')!;
	}

	/** The world is known: the renderer can draw. */
	get ready(): boolean {
		return this.floor !== null;
	}

	/** Adopt a world from a welcome: build the floor, size the canvases. */
	setWorld(w: number, h: number, wall: number, pillars: Circle[]): void {
		this.w = w;
		this.h = h;
		this.wall = wall;
		this.pillars = pillars;
		this.floor = buildFloor(w, h, wall);
		this.resize();
	}

	resize(): void {
		const dpr = window.devicePixelRatio || 1;
		this.view.width = Math.floor(window.innerWidth * dpr);
		this.view.height = Math.floor(window.innerHeight * dpr);
		if (this.w === 0) return;
		this.low.width = this.w / LOW;
		this.low.height = this.h / LOW;
		const scale = Math.sqrt((this.view.width * this.view.height) / VIEW_AREA);
		this.scale = Math.max(scale, this.view.width / this.w, this.view.height / this.h);
		this.visW = this.view.width / this.scale;
		this.visH = this.view.height / this.scale;
	}

	/** Screen (CSS px) coordinates to world px. */
	screenToWorld(cx: number, cy: number): [number, number] {
		const dpr = window.devicePixelRatio || 1;
		return [(cx * dpr - this.ox) / this.scale, (cy * dpr - this.oy) / this.scale];
	}

	private updateCamera(dt: number, px: number, py: number, snapNow: boolean): void {
		const tx = Math.max(0, Math.min(this.w - this.visW, px - this.visW / 2));
		const ty = Math.max(0, Math.min(this.h - this.visH, py - this.visH / 2));
		const k = snapNow ? 1 : Math.min(1, dt * 8);
		this.camX += (tx - this.camX) * k;
		this.camY += (ty - this.camY) * k;
		this.ox = -this.camX * this.scale;
		this.oy = -this.camY * this.scale;
	}

	render(s: RenderState, dt: number): void {
		this.updateCamera(
			dt,
			s.pred.ready ? s.pred.x : this.w / 2,
			s.pred.ready ? s.pred.y : this.h / 2,
			!s.pred.ready
		);
		const c = this.lctx;
		c.imageSmoothingEnabled = false;
		if (this.floor) c.drawImage(this.floor, 0, 0);

		// pillars
		for (const p of this.pillars) {
			const x = p.p.X / LOW;
			const y = p.p.Y / LOW;
			const r = p.r / LOW;
			c.fillStyle = alpha(palette.teamBlack, 0.35);
			c.beginPath();
			c.ellipse(x + 2, y + 3, r, r * 0.8, 0, 0, TAU);
			c.fill();
			c.fillStyle = palette.canvas4;
			c.beginPath();
			c.arc(x, y, r, 0, TAU);
			c.fill();
			c.fillStyle = palette.canvas5;
			c.beginPath();
			c.arc(x - 2, y - 2, r - 3, 0, TAU);
			c.fill();
			c.fillStyle = palette.canvas6;
			c.fillRect(x - 5, y - 6, 4, 2);
		}

		if (s.snap) for (const t of s.snap.tg ?? []) drawTele(c, t, s.now);

		// boss
		const bd = s.boss.data;
		if (bd) {
			const k = 1 - Math.exp(-dt * 14);
			s.boss.x += (s.boss.tx - s.boss.x) * k;
			s.boss.y += (s.boss.ty - s.boss.y) * k;
			const g = drawGrimm(
				{
					body: s.boss.body,
					card: bd.card,
					fx: s.boss.fx,
					fy: s.boss.fy,
					fl: bd.fl,
					rage: bd.rage
				},
				s.now,
				s.boss.moving
			);
			c.fillStyle = alpha(palette.teamBlack, 0.4);
			c.beginPath();
			c.ellipse(
				s.boss.x / LOW,
				s.boss.y / LOW + 4,
				s.boss.r / LOW + 2,
				(s.boss.r / LOW) * 0.6,
				0,
				0,
				TAU
			);
			c.fill();
			if (bd.st === 'wind') {
				c.fillStyle = alpha(palette.danger, 0.25 + 0.15 * Math.sin(s.now * 20));
				c.beginPath();
				c.arc(s.boss.x / LOW, s.boss.y / LOW, s.boss.r / LOW + 4, 0, TAU);
				c.fill();
			}
			const gx = Math.round(s.boss.x / LOW - g.width / 2);
			const gy = Math.round(s.boss.y / LOW - g.height / 2);
			const rim = outlined(g, bd.rage ? mix(palette.danger, palette.torch, 0.5) : palette.canvas6);
			for (const [dx, dy] of [
				[1, 0],
				[-1, 0],
				[0, 1],
				[0, -1]
			])
				c.drawImage(rim, gx + dx, gy + dy);
			c.drawImage(g, gx, gy);
		}

		// projectiles
		if (s.snap) {
			for (const pr of s.snap.pr ?? []) {
				const x = pr[0] / LOW;
				const y = pr[1] / LOW;
				c.fillStyle = palette.torchBright;
				c.fillRect(x - 1, y - 1, 3, 3);
				c.fillStyle = alpha(palette.torchBright, 0.4);
				c.fillRect(x - 2, y - 2, 5, 5);
			}
		}

		// players, sorted by y so lower ones overlap upper ones
		const list = interpolateEntities(s.ents, s.meId, s.pred, dt);
		for (const [id, e] of list) {
			const sp = e.s;
			const r = s.roster.get(id);
			if (!sp || !r) continue;
			const isMe = id === s.meId;
			const [ffx, ffy] = isMe ? s.facing : [sp.fx, sp.fy];
			const { v, flip } = viewOf(ffx, ffy);
			const moving = isMe ? s.meMoving : !!sp.mv;
			if (moving) e.walk += dt * 9;
			let frame = moving ? [0, 1, 2, 3][Math.floor(e.walk) % 4] : 0;
			if ((isMe && s.attackAnim > 0) || (!isMe && sp.a === 'attack')) frame = 4;
			const spr = charSprite(r.body, r.pal, v, frame);
			const x = Math.round(e.x / LOW);
			const y = Math.round(e.y / LOW);
			c.fillStyle = alpha(palette.teamBlack, 0.4);
			c.beginPath();
			c.ellipse(x, y + 1, 5, 2, 0, 0, TAU);
			c.fill();
			if (isMe) {
				c.strokeStyle = alpha(palette.torch, 0.8);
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
				if (sp.rl || (isMe && s.pred.motion)) c.globalAlpha = 0.55;
				const bob = frame === 1 || frame === 3 ? -1 : 0;
				c.translate(x, y + bob);
				if (flip) c.scale(-1, 1);
				c.drawImage(spr, -6, -15);
			}
			c.restore();
		}
		drawFx(c, s.fx, dt);

		// upscale
		const ctx = this.ctx;
		ctx.setTransform(1, 0, 0, 1, 0, 0);
		ctx.fillStyle = palette.canvas0;
		ctx.fillRect(0, 0, this.view.width, this.view.height);
		ctx.imageSmoothingEnabled = false;
		let sx = 0;
		let sy = 0;
		if (s.shake > 0) {
			s.shake -= dt;
			sx = (Math.random() - 0.5) * 10 * s.shake * 4;
			sy = (Math.random() - 0.5) * 10 * s.shake * 4;
		}
		ctx.drawImage(this.low, this.ox + sx, this.oy + sy, this.w * this.scale, this.h * this.scale);

		// full-res overlay: names, mini bars, numbers
		const dpr = window.devicePixelRatio || 1;
		ctx.textAlign = 'center';
		ctx.font = `600 ${Math.round(11 * dpr)}px ${fonts.display}`;
		for (const [id, e] of list) {
			const sp = e.s;
			const r = s.roster.get(id);
			if (!sp || !r) continue;
			const X = this.ox + e.x * this.scale;
			const Y = this.oy + (e.y - 36) * this.scale;
			ctx.fillStyle = alpha(palette.teamBlack, 0.67);
			ctx.fillText(r.name, X + 1, Y + 1);
			ctx.fillStyle = id === s.meId ? palette.torchBright : palette.inkHi;
			ctx.fillText(r.name, X, Y);
			if (id !== s.meId) {
				const w = 28 * this.scale;
				const h = 3 * this.scale;
				ctx.fillStyle = palette.teamBlack;
				ctx.fillRect(X - w / 2 - 1, Y + 3, w + 2, h + 2);
				ctx.fillStyle = palette.danger;
				ctx.fillRect(X - w / 2, Y + 4, w * (sp.hp / sp.mhp), h);
			}
		}
		for (let i = s.texts.length - 1; i >= 0; i--) {
			const t = s.texts[i];
			t.t += dt;
			if (t.t >= t.d) {
				s.texts.splice(i, 1);
				continue;
			}
			const p = t.t / t.d;
			const X = this.ox + (t.x + t.vx * p) * this.scale;
			const Y = this.oy + (t.y - 30 * p) * this.scale;
			ctx.globalAlpha = 1 - p * p;
			ctx.font = `700 ${Math.round(t.size * dpr * (p < 0.12 ? 1.3 : 1))}px ${fonts.display}`;
			ctx.fillStyle = palette.teamBlack;
			ctx.fillText(String(t.n), X + 2, Y + 2);
			ctx.fillStyle = t.col;
			ctx.fillText(String(t.n), X, Y);
			ctx.globalAlpha = 1;
		}
		// joystick
		if (s.joy.id !== null) {
			ctx.strokeStyle = alpha(palette.inkHi, 0.35);
			ctx.lineWidth = 3 * dpr;
			ctx.beginPath();
			ctx.arc(s.joy.ox * dpr, s.joy.oy * dpr, 45 * dpr, 0, TAU);
			ctx.stroke();
			ctx.fillStyle = alpha(palette.inkHi, 0.35);
			const dx = s.joy.x - s.joy.ox;
			const dy = s.joy.y - s.joy.oy;
			const l = Math.min(45, Math.hypot(dx, dy)) / (Math.hypot(dx, dy) || 1);
			ctx.beginPath();
			ctx.arc((s.joy.ox + dx * l) * dpr, (s.joy.oy + dy * l) * dpr, 18 * dpr, 0, TAU);
			ctx.fill();
		}
	}
}

function viewOf(fx: number, fy: number): { v: 'side' | 'down' | 'up'; flip: boolean } {
	if (Math.abs(fx) > Math.abs(fy)) return { v: 'side', flip: fx < 0 };
	return { v: fy > 0 ? 'down' : 'up', flip: false };
}

/** One arena telegraph: the red zone that fills up before it hits. */
export function drawTele(c: CanvasRenderingContext2D, t: Telegraph, now: number): void {
	const p = 1 - Math.max(0, t.t) / t.tt;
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

/** The arena floor: dim tiles, a faded emblem and the walls. */
export function buildFloor(w: number, h: number, wall: number): HTMLCanvasElement {
	const floor = document.createElement('canvas');
	floor.width = w / LOW;
	floor.height = h / LOW;
	const c = floor.getContext('2d')!;
	let seed = 7;
	const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
	c.fillStyle = palette.canvas2;
	c.fillRect(0, 0, floor.width, floor.height);
	const T = 16;
	for (let y = 0; y < floor.height; y += T) {
		for (let x = 0; x < floor.width; x += T) {
			const off = (y / T) % 2 ? T / 2 : 0;
			const v = Math.floor(rnd() * 10) / 10;
			c.fillStyle = mix(palette.canvas2, palette.canvas3, 0.3 + 0.5 * v);
			c.fillRect(x + off - T / 2 + 1, y + 1, T - 2, T - 2);
			c.fillStyle = mix(palette.canvas3, palette.canvas4, 0.5 * v);
			c.fillRect(x + off - T / 2 + 1, y + 1, T - 2, 1);
			if (rnd() < 0.15) {
				c.fillStyle = palette.canvas1;
				c.fillRect(x + off - 4 + rnd() * 8, y + 4 + rnd() * 6, 3 + rnd() * 4, 1);
			}
		}
	}
	// a faded emblem in the middle
	c.strokeStyle = alpha(palette.dangerDim, 0.18);
	c.lineWidth = 2;
	c.beginPath();
	c.arc(floor.width / 2, floor.height / 2, 70, 0, TAU);
	c.stroke();
	c.beginPath();
	c.arc(floor.width / 2, floor.height / 2, 54, 0, TAU);
	c.stroke();
	// walls
	const wl = wall / LOW;
	c.fillStyle = palette.canvas0;
	c.fillRect(0, 0, floor.width, wl);
	c.fillRect(0, floor.height - wl, floor.width, wl);
	c.fillRect(0, 0, wl, floor.height);
	c.fillRect(floor.width - wl, 0, wl, floor.height);
	c.fillStyle = palette.canvas3;
	for (let x = 0; x < floor.width; x += 8) {
		c.fillRect(x + ((x / 8) % 2) * 4, wl - 3, 6, 2);
		c.fillRect(x, floor.height - wl + 1, 6, 1);
	}
	c.fillStyle = palette.canvas4;
	c.fillRect(wl, wl, floor.width - 2 * wl, 1);
	return floor;
}
