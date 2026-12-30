// The arena on screen: its floor and pillars around the shared scene. The
// camera follows the local player and never shows past the arena's edges.

import { palette, alpha, mix } from '@rwby/design-core';
import type { Circle } from './net';
import {
	LOW,
	drawFoe,
	drawFx,
	drawJoystick,
	drawNames,
	drawPlayers,
	drawShots,
	drawTele,
	drawTexts,
	shakeOff,
	type AnyFight,
	type Foe
} from './scene';
import { TAU } from './sprites';

// The camera shows about 620×400 world px, whatever the screen's shape.
const VIEW_AREA = 620 * 400;

export class Renderer {
	private ctx: CanvasRenderingContext2D;
	private low: HTMLCanvasElement;
	private lctx: CanvasRenderingContext2D;
	private floor: HTMLCanvasElement | null = null;

	private w = 0;
	private h = 0;

	scale = 1;
	ox = 0;
	oy = 0;
	private camX = 0;
	private camY = 0;
	private visW = 0;
	private visH = 0;

	/** still: the player asked for reduced motion. */
	constructor(
		private view: HTMLCanvasElement,
		private still: boolean
	) {
		this.ctx = view.getContext('2d')!;
		this.low = document.createElement('canvas');
		this.lctx = this.low.getContext('2d')!;
	}

	/** Adopt a world from a welcome: build the floor, size the canvases. */
	setWorld(w: number, h: number, wall: number, pillars: Circle[]): void {
		this.w = w;
		this.h = h;
		this.floor = buildFloor(w, h, wall, pillars);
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
		const k = snapNow ? 1 : 1 - Math.exp(-dt * 8);
		this.camX += (tx - this.camX) * k;
		this.camY += (ty - this.camY) * k;
		this.ox = -this.camX * this.scale;
		this.oy = -this.camY * this.scale;
	}

	render(fight: AnyFight, boss: Foe | null, dt: number): void {
		if (!this.floor) return;
		const { pred, now, snap } = fight;
		const age = fight.clock.age(now);
		const bodies = fight.bodies();
		if (pred.ready) this.updateCamera(dt, pred.x, pred.y, false);
		else this.updateCamera(dt, this.w / 2, this.h / 2, true);

		const c = this.lctx;
		c.imageSmoothingEnabled = false;
		c.drawImage(this.floor, 0, 0);
		for (const t of snap?.tg ?? []) drawTele(c, t, now, age);
		if (boss) drawFoe(c, boss, now, this.still);
		drawShots(c, snap?.pr, age);
		drawPlayers(c, fight, bodies, dt);
		drawFx(c, fight.fx, dt);

		const g = this.ctx;
		g.setTransform(1, 0, 0, 1, 0, 0);
		g.fillStyle = palette.canvas0;
		g.fillRect(0, 0, this.view.width, this.view.height);
		g.imageSmoothingEnabled = false;
		const [sx, sy] = shakeOff(fight, dt, this.still);
		g.drawImage(this.low, this.ox + sx, this.oy + sy, this.w * this.scale, this.h * this.scale);

		const dpr = window.devicePixelRatio || 1;
		drawNames(g, this, fight, bodies, dpr);
		drawTexts(g, this, fight.texts, dt, dpr);
		drawJoystick(g, fight.input?.joy, dpr);
	}
}

/** The arena floor: dim tiles, a faded emblem, the walls and the pillars. */
function buildFloor(w: number, h: number, wall: number, pillars: Circle[]): HTMLCanvasElement {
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
	for (const p of pillars) {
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
	return floor;
}
