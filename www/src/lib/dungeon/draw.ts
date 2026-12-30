// The dungeon on screen: one room, always shown whole above the HUD, around the
// shared scene. Going through a door slides the camera from the old room to the
// new one. The camera works in floor coordinates: the room at (rx, ry) covers
// [rx·w, …) × [ry·h, …), and everything in a room is drawn from its corner.

import { palette, alpha, fonts } from '@rwby/design-core';
import {
	LOW,
	drawBar,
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
	type Foe,
	type View
} from '../arena/scene';
import { ambrosiusAt, drawPickup, drawRoomLayer } from './drawRoom';
import { isOfferId, pickupLabel } from './loot';
import { drawMinimap } from './minimap';
import type { Scenery } from './scenery';
import type { MapRoom, PickupSnap } from './types';

/** A room as it is drawn, and its corner on the floor. */
export type RoomLook = {
	rows: string[];
	locked: boolean;
	spk: boolean;
	dust: boolean;
	scenery: Scenery;
	off: { x: number; y: number };
};

/** What the dungeon draws besides the fight. */
export type DungeonScene = {
	map: MapRoom[];
	foes: Iterable<Foe>;
	pickups: Iterable<PickupSnap>;
	/** The Grimm the game aims at, and whether the player picked it. */
	target: Foe | null;
	picked: boolean;
};

const ROOMS = 2; // the low canvas holds two rooms per axis, for the slide
const SLIDE = 0.25; // seconds from one room to the next
const HUD_PX = 150; // the HUD's height in CSS pixels
const TOP_PX = 100; // Discord's bar over the Activity on phones, in CSS pixels

export class DungeonRenderer {
	private ctx: CanvasRenderingContext2D;
	private low: HTMLCanvasElement;
	private lctx: CanvasRenderingContext2D;

	private w = 960;
	private h = 576;
	private scale = 1;
	private hudH = 0; // device pixels the HUD covers at the bottom
	private topH = 0; // device pixels Discord's bar covers at the top
	private camX = 0;
	private camY = 0;
	private visW = 0;
	private visH = 0;

	private room: RoomLook | null = null;
	private left: RoomLook | null = null;
	private slide: { t: number; fromX: number; fromY: number } | null = null;
	private snapCamera = true;

	/** still: the player asked for reduced motion. */
	constructor(
		private canvas: HTMLCanvasElement,
		private still: boolean
	) {
		this.ctx = canvas.getContext('2d')!;
		this.low = document.createElement('canvas');
		this.lctx = this.low.getContext('2d')!;
		this.setWorld(this.w, this.h);
	}

	/** Adopt the room size a welcome brings. */
	setWorld(w: number, h: number): void {
		this.w = w;
		this.h = h;
		this.low.width = (w * ROOMS) / LOW;
		this.low.height = (h * ROOMS) / LOW;
		this.resize();
	}

	resize(): void {
		const dpr = window.devicePixelRatio || 1;
		const { canvas, w, h } = this;
		canvas.width = Math.floor(window.innerWidth * dpr);
		canvas.height = Math.floor(window.innerHeight * dpr);
		// The whole room is always on screen, above the HUD: a room is one
		// fight, and every Grimm and telegraph in it matters.
		this.hudH = HUD_PX * dpr;
		this.topH = matchMedia('(max-height: 520px), (pointer: coarse)').matches ? TOP_PX * dpr : 0;
		this.scale = Math.min(canvas.width / w, (canvas.height - this.hudH - this.topH) / h);
		// A phone held upright would shrink the room to a strip: show
		// about 60% of its width instead, and follow the player.
		if (canvas.width < canvas.height) this.scale = Math.max(this.scale, canvas.width / (w * 0.6));
		this.visW = canvas.width / this.scale;
		this.visH = canvas.height / this.scale;
	}

	/** Show a room: the same one changed, or another one to slide to. */
	setRoom(room: RoomLook): void {
		const old = this.room;
		this.room = room;
		if (!old) this.snapCamera = true;
		else if (old.off.x !== room.off.x || old.off.y !== room.off.y) {
			this.left = old;
			this.slide = { t: 0, fromX: this.camX, fromY: this.camY };
		}
	}

	/** Where the room's corner is on screen. */
	private get view(): View {
		const off = this.room?.off ?? { x: 0, y: 0 };
		return {
			ox: (off.x - this.camX) * this.scale,
			oy: (off.y - this.camY) * this.scale,
			scale: this.scale
		};
	}

	/** Screen (CSS px) coordinates to px inside the room. */
	screenToRoom(cx: number, cy: number): [number, number] {
		const dpr = window.devicePixelRatio || 1;
		const v = this.view;
		return [(cx * dpr - v.ox) / v.scale, (cy * dpr - v.oy) / v.scale];
	}

	private updateCamera(dt: number, off: { x: number; y: number }, px: number, py: number): void {
		// Each axis the room fits on is centred in the space above the
		// HUD; an axis it overflows follows the player, within the room.
		const { w, h, visW, visH, scale } = this;
		const axis = (from: number, size: number, seen: number, at: number) =>
			seen >= size
				? from - (seen - size) / 2
				: Math.max(from, Math.min(from + size - seen, from + at - seen / 2));
		const tx = axis(off.x, w, visW, px);
		const ty = axis(off.y, h, visH - (this.hudH + this.topH) / scale, py) - this.topH / scale;
		if (this.slide) {
			const s = this.slide;
			s.t += dt;
			const p = Math.min(1, s.t / SLIDE);
			const e = 1 - (1 - p) * (1 - p);
			this.camX = s.fromX + (tx - s.fromX) * e;
			this.camY = s.fromY + (ty - s.fromY) * e;
			if (p >= 1) this.slide = this.left = null;
			return;
		}
		const k = this.snapCamera ? 1 : 1 - Math.exp(-dt * 8);
		this.snapCamera = false;
		this.camX += (tx - this.camX) * k;
		this.camY += (ty - this.camY) * k;
	}

	render(fight: AnyFight, scene: DungeonScene, dt: number): void {
		const room = this.room;
		if (!room) return;
		const { pred, now, snap } = fight;
		const calm = this.still ? 0 : now;
		const age = fight.clock.age(now);
		const bodies = fight.bodies();
		const foes = [...scene.foes].sort((a, b) => a.y - b.y);
		const pickups = [...scene.pickups];
		this.updateCamera(
			dt,
			room.off,
			pred.ready ? pred.x : this.w / 2,
			pred.ready ? pred.y : this.h / 2
		);

		// The low canvas covers two rooms per axis, placed so that the room
		// and the one being left both fit.
		const origin = this.left
			? { x: Math.min(room.off.x, this.left.off.x), y: Math.min(room.off.y, this.left.off.y) }
			: { x: room.off.x - this.w, y: room.off.y - this.h };
		const c = this.lctx;
		c.setTransform(1, 0, 0, 1, 0, 0);
		c.imageSmoothingEnabled = false;
		c.fillStyle = palette.canvas0;
		c.fillRect(0, 0, this.low.width, this.low.height);
		for (const r of [room, this.left]) {
			if (!r) continue;
			drawRoomLayer(c, r.rows, {
				...r,
				t: now,
				still: this.still,
				ox: (r.off.x - origin.x) / LOW,
				oy: (r.off.y - origin.y) / LOW
			});
		}

		c.translate((room.off.x - origin.x) / LOW, (room.off.y - origin.y) / LOW);
		for (const p of pickups) drawPickup(c, p.id, p.k, p.x / LOW, p.y / LOW, calm);
		for (const t of snap?.tg ?? []) drawTele(c, t, now, age);
		for (const e of foes) drawFoe(c, e, now, this.still);
		drawShots(c, snap?.pr, age);
		drawPlayers(c, fight, bodies, dt);
		drawFx(c, fight.fx, dt);

		// upscale: the camera's window of the low canvas, onto the screen
		const g = this.ctx;
		const { width, height } = this.canvas;
		g.setTransform(1, 0, 0, 1, 0, 0);
		g.fillStyle = palette.canvas0;
		g.fillRect(0, 0, width, height);
		g.imageSmoothingEnabled = false;
		const [shx, shy] = shakeOff(fight, dt, this.still);
		const s = this.scale;
		g.drawImage(
			this.low,
			(origin.x - this.camX) * s + shx,
			(origin.y - this.camY) * s + shy,
			this.low.width * LOW * s,
			this.low.height * LOW * s
		);

		const dpr = window.devicePixelRatio || 1;
		const v = this.view;
		drawNames(g, v, fight, bodies, dpr);
		for (const e of foes) {
			if (e.hp <= 0 || e.mhp <= 0 || e.st === 'under') continue;
			const col = e.el ? palette.teamYellow : palette.danger;
			drawBar(g, v.ox + e.x * s, v.oy + (e.y - e.r - 14) * s, 34 * s, 4 * s, e.hp / e.mhp, col);
		}
		drawTexts(g, v, fight.texts, dt, dpr);
		this.drawSigns(g, v, room, pickups, dpr);
		if (scene.target) drawTarget(g, v, scene.target, scene.picked, calm, dpr);
		drawMinimap(g, scene.map, width - 12, 12 + this.topH);
		drawJoystick(g, fight.input?.joy, dpr);
	}

	/** The signs over the pickups that carry one: Ambrosius's wares and the mine's crystal. */
	private drawSigns(
		g: CanvasRenderingContext2D,
		v: View,
		room: RoomLook,
		pickups: PickupSnap[],
		dpr: number
	): void {
		g.font = `700 ${Math.round(11 * dpr)}px ${fonts.display}`;
		let offers = 0;
		for (const p of pickups) {
			const text = pickupLabel(p);
			if (text === null) continue;
			if (isOfferId(p.id)) offers++;
			shopTag(g, text, v.ox + p.x * v.scale, v.oy + (p.y - 40) * v.scale, dpr);
		}
		const at = offers > 0 ? ambrosiusAt(room.rows) : null;
		if (!at) return;
		const X = v.ox + at.x * v.scale;
		const Y = v.oy + (at.y - 128) * v.scale;
		g.font = `700 ${Math.round(13 * dpr)}px ${fonts.display}`;
		shopTag(g, `Choose 1 of ${offers}`, X, Y, dpr, true);
		g.font = `600 ${Math.round(10 * dpr)}px ${fonts.display}`;
		g.fillStyle = alpha(palette.teamBlack, 0.8);
		g.fillText('the others vanish', X + 1, Y + 16 * dpr + 1);
		g.fillStyle = palette.ink;
		g.fillText('the others vanish', X, Y + 16 * dpr);
	}
}

/** A shop sign: gold text on a dark plate with a gold rim, centred on (X, Y). */
function shopTag(
	g: CanvasRenderingContext2D,
	text: string,
	X: number,
	Y: number,
	dpr: number,
	bright = false
): void {
	const w = g.measureText(text).width + 12 * dpr;
	const h = (bright ? 19 : 16) * dpr;
	g.fillStyle = alpha(palette.canvas0, 0.85);
	g.fillRect(X - w / 2, Y - h * 0.72, w, h);
	g.strokeStyle = bright ? palette.torchBright : palette.torchDim;
	g.lineWidth = dpr;
	g.strokeRect(X - w / 2 + 0.5, Y - h * 0.72 + 0.5, w - 1, h - 1);
	g.fillStyle = bright ? palette.torchBright : palette.teamYellow;
	g.fillText(text, X, Y);
}

/** The arrow over the Grimm the keys and thumbs aim at. */
function drawTarget(
	g: CanvasRenderingContext2D,
	v: View,
	e: Foe,
	picked: boolean,
	t: number,
	dpr: number
): void {
	const X = v.ox + e.x * v.scale;
	const Y = v.oy + (e.y - e.r - 20) * v.scale + Math.sin(t * 6) * 3 * dpr;
	const s = 7 * dpr;
	g.beginPath();
	g.moveTo(X - s, Y - s * 1.3);
	g.lineTo(X + s, Y - s * 1.3);
	g.lineTo(X, Y);
	g.closePath();
	g.lineWidth = 2 * dpr;
	g.strokeStyle = palette.teamBlack;
	g.stroke();
	g.fillStyle = picked ? palette.teamYellow : palette.torchBright;
	g.fill();
}
