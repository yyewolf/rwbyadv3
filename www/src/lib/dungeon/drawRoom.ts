// The dungeon room's tile grid: how it is drawn and how the local player
// collides with it. Both mirror the server's Grid exactly — the client
// predicts against the same tiles the server pushes circles out of, so a
// room renders and plays the same on both sides.

import { palette, alpha, mix } from '@rwby/design-core';
import { LOW } from '../arena/draw';
import type { Collide } from '../arena/predict';

/** A room tile's edge in world pixels; the server's TileSize. */
export const TILE = 64;

export type RoomLayerOpts = {
	/** Locked doors are barred until the room's Grimm are dead. */
	locked: boolean;
	/** The spikes are out right now. */
	spk: boolean;
	/** The layer's top-left corner, in low-resolution pixels. */
	ox: number;
	oy: number;
};

const T = TILE / LOW;

// The room palette, kin to the arena's: dark purples, bone spikes, gold loot.
const FLOOR_A = palette.canvas2;
const FLOOR_B = palette.canvas2;
const FLOOR_LINE = palette.canvas1;
const WALL = palette.canvas0;
const WALL_EDGE = palette.canvas3;
const PIT = palette.canvas0;
const PIT_EDGE = palette.canvas0;
const BAR = palette.canvas4;
const BONE = mix(palette.ink, palette.torchDim, 0.2);
const WOOD = mix(palette.torchDim, palette.canvas0, 0.55);
const WOOD_LID = mix(palette.torchDim, palette.canvas0, 0.35);
const GOLD = palette.teamYellow;

/** A tile's brightness wiggle, stable per cell so floors do not shimmer. */
function tileShade(tx: number, ty: number): number {
	return ((tx * 73856093) ^ (ty * 19349663)) % 5;
}

/** Reads one template character; outside the grid is wall, as the server's Grid.At does. */
function tileAt(rows: string[], tx: number, ty: number): string {
	if (ty < 0 || ty >= rows.length || tx < 0 || tx >= (rows[ty]?.length ?? 0)) return '#';
	return rows[ty][tx];
}

function solidChar(ch: string, locked: boolean): boolean {
	if (ch === '#' || ch === 'P' || ch === 'X') return true;
	return ch === 'D' && locked;
}

/** Push a circle out of one tile square: away from the closest point, or out through the nearest edge when the centre is inside. The server's pushOutOfRect. */
function pushOutOfRect(x: number, y: number, r: number, tx: number, ty: number): [number, number] {
	const EPS = 0.01;
	const rx = tx * TILE;
	const ry = ty * TILE;
	const cx = Math.max(rx, Math.min(x, rx + TILE));
	const cy = Math.max(ry, Math.min(y, ry + TILE));
	const dx = x - cx;
	const dy = y - cy;
	const l = Math.hypot(dx, dy);
	if (l > EPS) {
		if (l < r) return [cx + (dx * (r + EPS)) / l, cy + (dy * (r + EPS)) / l];
		return [x, y];
	}
	const left = x - rx;
	const top = y - ry;
	const right = rx + TILE - x;
	const bottom = ry + TILE - y;
	const m = Math.min(left, right, top, bottom);
	if (m === left) return [rx - r - EPS, y];
	if (m === right) return [rx + TILE + r + EPS, y];
	if (m === top) return [x, ry - r - EPS];
	return [x, ry + TILE + r + EPS];
}

/**
 * Collision for the local player's prediction: two passes over every solid
 * tile the circle overlaps, then a clamp inside the room. Locked doors and
 * cracked walls are solid; spikes, pits and decoration are walked on (the
 * server stops walkers at pits before the client's prediction ever runs).
 */
export function roomCollide(rows: string[], locked: boolean): Collide {
	const w = (rows[0]?.length ?? 0) * TILE;
	const h = rows.length * TILE;
	return (x, y, r) => {
		for (let pass = 0; pass < 2; pass++) {
			const tx0 = Math.floor((x - r) / TILE);
			const ty0 = Math.floor((y - r) / TILE);
			const tx1 = Math.floor((x + r) / TILE);
			const ty1 = Math.floor((y + r) / TILE);
			for (let ty = ty0; ty <= ty1; ty++) {
				for (let tx = tx0; tx <= tx1; tx++) {
					if (!solidChar(tileAt(rows, tx, ty), locked)) continue;
					[x, y] = pushOutOfRect(x, y, r, tx, ty);
				}
			}
		}
		x = Math.max(r, Math.min(w - r, x));
		y = Math.max(r, Math.min(h - r, y));
		return { x, y };
	};
}

/** One tile, in low-resolution pixels, with the layer's offset applied. */
function drawTile(
	c: CanvasRenderingContext2D,
	ch: string,
	tx: number,
	ty: number,
	o: RoomLayerOpts
) {
	const x = o.ox + tx * T;
	const y = o.oy + ty * T;
	const v = tileShade(tx, ty);
	switch (ch) {
		case '#': {
			c.fillStyle = WALL;
			c.fillRect(x, y, T, T);
			c.fillStyle = WALL_EDGE;
			c.fillRect(x, y + T - 2, T, 2);
			c.fillRect(x + ((tx + ty) % 2) * (T / 2), y, 1, T);
			break;
		}
		case 'P': {
			c.fillStyle = v % 2 ? FLOOR_A : FLOOR_B;
			c.fillRect(x, y, T, T);
			const px = x + T / 2;
			const py = y + T / 2;
			c.fillStyle = alpha(palette.teamBlack, 0.35);
			c.beginPath();
			c.ellipse(px + 2, py + 4, T * 0.32, T * 0.26, 0, 0, Math.PI * 2);
			c.fill();
			c.fillStyle = palette.canvas4;
			c.beginPath();
			c.arc(px, py, T * 0.3, 0, Math.PI * 2);
			c.fill();
			c.fillStyle = palette.canvas5;
			c.beginPath();
			c.arc(px - 2, py - 2, T * 0.24, 0, Math.PI * 2);
			c.fill();
			c.fillStyle = palette.canvas6;
			c.fillRect(px - 6, py - 8, 5, 3);
			break;
		}
		case '~': {
			c.fillStyle = PIT;
			c.fillRect(x, y, T, T);
			c.fillStyle = PIT_EDGE;
			c.fillRect(x, y, T, 3);
			c.fillRect(x, y, 3, T);
			c.fillStyle = alpha(palette.canvas5, 0.18);
			c.fillRect(x + T - 4, y + 4, 2, T - 8);
			break;
		}
		case '^': {
			c.fillStyle = v % 2 ? FLOOR_A : FLOOR_B;
			c.fillRect(x, y, T, T);
			c.fillStyle = FLOOR_LINE;
			c.fillRect(x + 4, y + 4, T - 8, T - 8);
			c.fillStyle = BONE;
			if (o.spk) {
				for (let k = 0; k < 3; k++) {
					const bx = x + 7 + k * ((T - 14) / 2);
					c.beginPath();
					c.moveTo(bx - 3, y + T - 8);
					c.lineTo(bx + 3, y + T - 8);
					c.lineTo(bx, y + 8);
					c.fill();
				}
			} else {
				for (let k = 0; k < 3; k++) {
					const bx = x + 7 + k * ((T - 14) / 2);
					c.fillRect(bx - 1, y + T - 10, 2, 2);
				}
			}
			break;
		}
		case 'D': {
			c.fillStyle = v % 2 ? FLOOR_A : FLOOR_B;
			c.fillRect(x, y, T, T);
			if (o.locked) {
				c.fillStyle = alpha(palette.canvas0, 0.9);
				c.fillRect(x + 2, y + 2, T - 4, T - 4);
				c.fillStyle = BAR;
				for (let k = 0; k < 3; k++) c.fillRect(x + 8 + k * 8, y + 4, 2, T - 8);
				c.fillRect(x + 4, y + T / 2 - 1, T - 8, 2);
			} else {
				// an open door: a lit threshold in the wall
				c.fillStyle = palette.canvas4;
				c.fillRect(x, y, T, 2);
				c.fillRect(x, y + T - 2, T, 2);
				if (ty === 0 || ty === 8) {
					c.fillRect(x, y, 2, T);
					c.fillRect(x + T - 2, y, 2, T);
				}
			}
			break;
		}
		case 'X': {
			c.fillStyle = WALL;
			c.fillRect(x, y, T, T);
			c.strokeStyle = WALL_EDGE;
			c.lineWidth = 1;
			c.beginPath();
			c.moveTo(x + 6, y + 4);
			c.lineTo(x + T / 2, y + T / 3);
			c.lineTo(x + T - 8, y + T / 2);
			c.moveTo(x + T / 2, y + T / 3);
			c.lineTo(x + T / 3, y + T - 6);
			c.stroke();
			break;
		}
		case 'A': {
			drawFloor(c, x, y, v);
			// Ambrosius: a small robed figure with a hood
			c.fillStyle = palette.ink;
			c.fillRect(x + T / 2 - 6, y + T / 2 - 10, 12, 16);
			c.fillStyle = palette.inkHi;
			c.beginPath();
			c.arc(x + T / 2, y + T / 2 - 12, 6, 0, Math.PI * 2);
			c.fill();
			c.fillStyle = palette.canvas4;
			c.fillRect(x + T / 2 - 3, y + T / 2 - 13, 2, 2);
			c.fillRect(x + T / 2 + 1, y + T / 2 - 13, 2, 2);
			break;
		}
		default:
			drawFloor(c, x, y, v);
	}
}

/**
 * One pickup lying in the room, centred on (x, y) in low-resolution pixels:
 * Ambrosius's offers on a pedestal, the chest's boxes as the chest, Liens
 * as a coin and the secret room's rare box as a violet chest.
 */
export function drawPickup(
	c: CanvasRenderingContext2D,
	id: string,
	kind: string,
	x: number,
	y: number
) {
	x = Math.round(x);
	y = Math.round(y);
	const tag = id.slice(id.indexOf('-') + 1, id.indexOf('-') + 2);
	if (tag === 'o') {
		c.fillStyle = palette.canvas5;
		c.fillRect(x - 5, y - 2, 10, 10);
		c.fillStyle = palette.canvas6;
		c.fillRect(x - 7, y - 4, 14, 4);
		y -= 9;
	}
	if (kind === 'liens') {
		c.fillStyle = GOLD;
		c.beginPath();
		c.arc(x, y, 4, 0, Math.PI * 2);
		c.fill();
		c.fillStyle = palette.torchDim;
		c.fillRect(x - 1, y - 3, 2, 6);
		return;
	}
	const small = tag === 'o';
	const w = small ? 12 : 20;
	const h = small ? 9 : 14;
	c.fillStyle = kind === 'box:rare' ? palette.canvas5 : WOOD;
	c.fillRect(x - w / 2, y - h / 2, w, h);
	c.fillStyle = kind === 'box:rare' ? palette.canvas6 : WOOD_LID;
	c.fillRect(x - w / 2, y - h / 2, w, Math.round(h / 3));
	c.fillStyle = GOLD;
	c.fillRect(x - 2, y - h / 2, 4, h);
}

function drawFloor(c: CanvasRenderingContext2D, x: number, y: number, v: number) {
	c.fillStyle = v % 2 ? FLOOR_A : FLOOR_B;
	c.fillRect(x, y, T, T);
	c.fillStyle = FLOOR_LINE;
	c.fillRect(x, y, T, 1);
	c.fillRect(x, y, 1, T);
	if (v === 0) c.fillRect(x + T / 3, y + T * 0.6, T / 4, 1);
}

/** Draws one room's tiles onto the low-resolution canvas at the layer's offset. */
export function drawRoomLayer(c: CanvasRenderingContext2D, rows: string[], o: RoomLayerOpts): void {
	for (let ty = 0; ty < rows.length; ty++) {
		for (let tx = 0; tx < rows[ty].length; tx++) {
			drawTile(c, rows[ty][tx], tx, ty, o);
		}
	}
}
