// The dungeon room's tile grid: how it is drawn and how the local player
// collides with it. Both mirror the server's Grid exactly — the client
// predicts against the same tiles the server pushes circles out of, so a
// room renders and plays the same on both sides.

import { palette, alpha, mix } from '@rwby/design-core';
import { LOW } from '../arena/scene';
import type { Collide } from '../arena/predict';
import { drawScenery, type Scenery } from './scenery';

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
	/** The clock in seconds, for Ambrosius's float; 0 holds him still. */
	t?: number;
	/** The room is a dust mine: its `d` decoration draws as crystal veins. */
	dust?: boolean;
	/** What the floor and walls wear; none leaves the bare tiles. */
	scenery?: Scenery;
	/** Reduced motion: the scenery's flames hold still. */
	still?: boolean;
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
// The Dust crystal's colors, the --ra-dust* tokens as plain values.
const DUST = palette.dust;
const DUST_DIM = palette.dustDim;
const DUST_BRIGHT = palette.dustBright;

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
	if (ch === '#' || ch === 'P' || ch === 'X' || ch === '~') return true;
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

/** The point closest to (x, y) on a tile that is not solid; the server's nearestOpen. */
function nearestOpen(rows: string[], locked: boolean, x: number, y: number): [number, number] {
	let best: [number, number] = [x, y];
	let bestDist = Infinity;
	for (let ty = 0; ty < rows.length; ty++) {
		for (let tx = 0; tx < rows[ty].length; tx++) {
			if (solidChar(rows[ty][tx], locked)) continue;
			const cx = Math.max(tx * TILE, Math.min(x, (tx + 1) * TILE));
			const cy = Math.max(ty * TILE, Math.min(y, (ty + 1) * TILE));
			const d = Math.hypot(cx - x, cy - y);
			if (d < bestDist) {
				best = [cx, cy];
				bestDist = d;
			}
		}
	}
	return best;
}

/**
 * Collision for the local player's prediction, the server's Grid.Collide for
 * someone on foot: back onto an open tile when the centre is inside a solid
 * one, two passes over every solid tile the circle overlaps, then a clamp
 * inside the room. The collision fixture holds the two together.
 */
export function roomCollide(rows: string[], locked: boolean): Collide {
	const w = (rows[0]?.length ?? 0) * TILE;
	const h = rows.length * TILE;
	return (x, y, r) => {
		if (solidChar(tileAt(rows, Math.floor(x / TILE), Math.floor(y / TILE)), locked)) {
			[x, y] = nearestOpen(rows, locked, x, y);
		}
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
			// the scenery stands something on it; bare, it is a plain pillar
			if (o.scenery) {
				drawFloor(c, x, y, v);
				break;
			}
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
			// Ambrosius himself is drawn over every tile: he stands taller than his own
			break;
		}
		case 'd':
			drawFloor(c, x, y, v);
			// The scenery dresses it everywhere else; a dust mine's floor wears
			// its crystal veins instead, stable per cell like the floor's shade.
			if (o.dust) drawVeins(c, x, y, v);
			break;
		default:
			drawFloor(c, x, y, v);
	}
}

// Ambrosius's own colours: the palette has no blue, and he is all light-blue
// glow with gold chains.
const GENIE = '#4FC3E8';
const GENIE_HI = '#A8ECFF';
const GENIE_LO = '#2A8DB8';
const GENIE_HAIR = '#D6F7FF';
const CHAIN = palette.teamYellow;
const CHAIN_LO = palette.torchDim;

/** A limb: a thick round-capped stroke through the given points. */
function limb(c: CanvasRenderingContext2D, w: number, col: string, pts: [number, number][]) {
	c.strokeStyle = col;
	c.lineWidth = w;
	c.lineCap = 'round';
	c.lineJoin = 'round';
	c.beginPath();
	c.moveTo(pts[0][0], pts[0][1]);
	for (const [x, y] of pts.slice(1)) c.lineTo(x, y);
	c.stroke();
}

/** A gold chain hanging from (x, y): links swaying with the clock. */
function chain(
	c: CanvasRenderingContext2D,
	x: number,
	y: number,
	n: number,
	t: number,
	side: number
) {
	for (let k = 0; k < n; k++) {
		const sway = Math.sin(t * 2.5 + k * 0.6) * k * 0.25 * side;
		c.fillStyle = k % 2 ? CHAIN_LO : CHAIN;
		c.fillRect(Math.round(x + sway + side * k * 0.3), y + k * 2, 2, 2);
	}
}

/**
 * Ambrosius, the genie of the Relic of Creation: a young, muscular figure
 * of light-blue glow, hair swept back into a long trailing tail, gold
 * bracers trailing chains and a gold chain harness across his chest, one
 * fist raised and the other hand on his hip, his legs fading into the light
 * of the relic at his feet. (cx, by) is the relic's base, in low-resolution
 * pixels.
 */
function drawAmbrosius(c: CanvasRenderingContext2D, cx: number, by: number, t: number) {
	const bob = Math.round(Math.sin(t * 2) * 1.5);
	const top = by + bob;

	// the relic's light on the floor
	c.fillStyle = alpha(GENIE, 0.12);
	c.beginPath();
	c.ellipse(cx, by, 22, 10, 0, 0, Math.PI * 2);
	c.fill();
	c.strokeStyle = alpha(GENIE_HI, 0.35);
	c.lineWidth = 1;
	c.beginPath();
	c.ellipse(cx, by, 18, 8, 0, 0, Math.PI * 2);
	c.stroke();

	// the aura he glows with
	for (const [r, a] of [
		[26, 0.05],
		[18, 0.08],
		[11, 0.12]
	] as const) {
		c.fillStyle = alpha(GENIE_HI, a);
		c.beginPath();
		c.arc(cx, top - 28, r, 0, Math.PI * 2);
		c.fill();
	}

	// the hair's long tail: wisps streaming out behind him, fading
	for (let k = 0; k < 3; k++) {
		const tw = Math.sin(t * 3 + k) * 1.5;
		c.strokeStyle = alpha(GENIE_HAIR, 0.75 - k * 0.2);
		c.lineWidth = 1;
		c.beginPath();
		c.moveTo(cx + 4, top - 45 + k);
		c.quadraticCurveTo(cx + 13, top - 45 + k * 2 + tw, cx + 21 - k * 2, top - 38 + k * 3 + tw);
		c.stroke();
	}

	// the legs, fading into the relic's light
	const legs = c.createLinearGradient(0, top - 20, 0, by - 3);
	legs.addColorStop(0, GENIE);
	legs.addColorStop(1, alpha(GENIE_HI, 0.15));
	limb(c, 4, legs as unknown as string, [
		[cx - 3, top - 19],
		[cx - 4, top - 11],
		[cx - 3, by - 4]
	]);
	limb(c, 4, legs as unknown as string, [
		[cx + 3, top - 19],
		[cx + 5, top - 11],
		[cx + 4, by - 4]
	]);
	// the gold swirls on his legs
	c.fillStyle = CHAIN;
	c.fillRect(cx - 5, top - 15, 1, 3);
	c.fillRect(cx - 4, top - 12, 2, 1);
	c.fillRect(cx + 5, top - 9, 1, 3);
	c.fillRect(cx + 4, top - 6, 2, 1);

	// the torso: broad shoulders down to a narrow waist
	c.fillStyle = GENIE;
	c.beginPath();
	c.moveTo(cx - 9, top - 37);
	c.lineTo(cx + 9, top - 37);
	c.lineTo(cx + 5, top - 19);
	c.lineTo(cx - 5, top - 19);
	c.closePath();
	c.fill();
	// the chest and abs, lit from within
	c.fillStyle = GENIE_HI;
	c.fillRect(cx - 6, top - 35, 5, 3);
	c.fillRect(cx + 1, top - 35, 5, 3);
	c.fillStyle = GENIE_LO;
	c.fillRect(cx, top - 31, 1, 10);
	for (let k = 0; k < 3; k++) c.fillRect(cx - 3, top - 29 + k * 3, 7, 1);

	// the arms: his right fist raised, his left hand on his hip
	limb(c, 4, GENIE, [
		[cx - 9, top - 35],
		[cx - 15, top - 29],
		[cx - 14, top - 41]
	]);
	limb(c, 4, GENIE, [
		[cx + 9, top - 35],
		[cx + 14, top - 27],
		[cx + 6, top - 21]
	]);
	c.fillStyle = GENIE_HI;
	c.fillRect(cx - 16, top - 44, 4, 4); // the fist
	// the gold bracers, chains hanging from them
	c.fillStyle = CHAIN;
	c.fillRect(cx - 17, top - 37, 5, 3);
	c.fillRect(cx + 9, top - 26, 4, 3);
	chain(c, cx - 17, top - 34, 7, t, -1);
	chain(c, cx + 12, top - 23, 6, t, 1);

	// the chain harness: an X across the chest from the shoulders
	c.strokeStyle = CHAIN;
	c.lineWidth = 1;
	c.beginPath();
	c.moveTo(cx - 8, top - 37);
	c.lineTo(cx + 5, top - 22);
	c.moveTo(cx + 8, top - 37);
	c.lineTo(cx - 5, top - 22);
	c.stroke();
	c.fillStyle = CHAIN;
	c.fillRect(cx - 1, top - 31, 3, 3);

	// the neck and head, clean-shaven
	c.fillStyle = GENIE;
	c.fillRect(cx - 2, top - 39, 4, 3);
	c.fillStyle = GENIE_HI;
	c.beginPath();
	c.arc(cx, top - 42, 4, 0, Math.PI * 2);
	c.fill();
	// the pointed ear
	c.fillStyle = GENIE;
	c.beginPath();
	c.moveTo(cx + 3, top - 43);
	c.lineTo(cx + 7, top - 46);
	c.lineTo(cx + 4, top - 41);
	c.closePath();
	c.fill();
	// the eyes, glowing white
	c.fillStyle = palette.teamWhite;
	c.fillRect(cx - 3, top - 43, 2, 1);
	c.fillRect(cx + 1, top - 43, 2, 1);
	// the hair, swept up and back
	c.fillStyle = GENIE_HAIR;
	c.beginPath();
	c.moveTo(cx - 4, top - 43);
	c.lineTo(cx - 5, top - 47);
	c.lineTo(cx - 1, top - 47);
	c.lineTo(cx + 1, top - 51);
	c.lineTo(cx + 4, top - 47);
	c.lineTo(cx + 9, top - 47);
	c.lineTo(cx + 5, top - 44);
	c.lineTo(cx + 2, top - 45);
	c.closePath();
	c.fill();

	// the Relic of Creation at his feet
	c.fillStyle = alpha(palette.teamBlack, 0.4);
	c.beginPath();
	c.ellipse(cx, by + 2, 8, 2.5, 0, 0, Math.PI * 2);
	c.fill();
	c.fillStyle = CHAIN_LO;
	c.fillRect(cx - 6, by - 3, 12, 4);
	c.fillStyle = CHAIN;
	c.fillRect(cx - 5, by - 5, 10, 2);
	c.fillStyle = GENIE;
	c.fillRect(cx - 1, by - 2, 2, 2);
}

/**
 * One pickup lying in the room, centred on (x, y) in low-resolution pixels:
 * Ambrosius's offers on a pedestal, the chest's boxes as the chest, Liens
 * as a coin, the mine's Dust crystal as a glowing cluster, and the secret
 * room's rare box as a violet chest. t is the clock in seconds for the
 * crystal's glint; 0 draws it still (reduced motion).
 */
export function drawPickup(
	c: CanvasRenderingContext2D,
	id: string,
	kind: string,
	x: number,
	y: number,
	t = 0
) {
	x = Math.round(x);
	y = Math.round(y);
	const tag = id.slice(id.indexOf('-') + 1, id.indexOf('-') + 2);
	if (tag === 'o') {
		// one of Ambrosius's wares: a gold-trimmed plinth on a lit ring
		c.fillStyle = alpha(GENIE, 0.14);
		c.beginPath();
		c.ellipse(x, y + 8, 11, 4, 0, 0, Math.PI * 2);
		c.fill();
		c.fillStyle = palette.canvas5;
		c.fillRect(x - 5, y - 2, 10, 10);
		c.fillStyle = palette.canvas6;
		c.fillRect(x - 7, y - 4, 14, 4);
		c.fillStyle = CHAIN_LO;
		c.fillRect(x - 7, y - 1, 14, 1);
		c.fillRect(x - 6, y + 7, 12, 1);
		y -= 9;
	}
	if (kind === 'dust') {
		drawCrystal(c, x, y, t);
		return;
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

/** Seconds between two sweeps of the crystal's glint. */
const GLINT = 4;

/**
 * The mine's Dust crystal: a cluster of faceted shards on a rock base,
 * breathing a soft glow, one bright glint sweeping down the centre shard
 * every few seconds. t=0 holds both still, the way reduced motion sees it.
 */
function drawCrystal(c: CanvasRenderingContext2D, x: number, y: number, t: number) {
	// the light it throws on the floor, and the aura around the cluster
	c.fillStyle = alpha(DUST, 0.16);
	c.beginPath();
	c.ellipse(x, y + 8, 11, 4, 0, 0, Math.PI * 2);
	c.fill();
	c.fillStyle = alpha(DUST, 0.1 + 0.05 * Math.sin(t * 1.6));
	c.beginPath();
	c.ellipse(x, y + 2, 7, 9, 0, 0, Math.PI * 2);
	c.fill();
	// the rock the shards grow from
	c.fillStyle = palette.canvas3;
	c.fillRect(x - 5, y + 5, 10, 3);
	c.fillRect(x - 3, y + 3, 6, 2);
	shard(c, x, y + 4, 3, 10);
	shard(c, x - 4, y + 6, 2, 5);
	shard(c, x + 4, y + 5, 2, 7);
	// the glint: a short bright streak riding down the centre shard
	const p = (t % GLINT) / GLINT;
	if (p < 0.3) {
		const gy = Math.round(y - 6 + (p / 0.3) * 13);
		c.fillStyle = alpha(DUST_BRIGHT, 0.9 * Math.sin((p / 0.3) * Math.PI));
		c.fillRect(x - 2, gy, 4, 1.5);
	}
}

/** One faceted shard: a lit left face against a shaded right edge. */
function shard(c: CanvasRenderingContext2D, x: number, y: number, w: number, h: number) {
	c.fillStyle = DUST;
	c.beginPath();
	c.moveTo(x, y - h);
	c.lineTo(x + w, y);
	c.lineTo(x, y + 2);
	c.lineTo(x - w, y);
	c.closePath();
	c.fill();
	c.fillStyle = DUST_BRIGHT;
	c.beginPath();
	c.moveTo(x, y - h);
	c.lineTo(x - w, y);
	c.lineTo(x, y + 2);
	c.closePath();
	c.fill();
	c.strokeStyle = DUST_DIM;
	c.lineWidth = 1;
	c.beginPath();
	c.moveTo(x, y - h);
	c.lineTo(x + w, y);
	c.stroke();
}

/**
 * A dust mine tile's crystal veins: dim seams crossing the floor with a few
 * bright gems set in them, laid out from the tile's stable shade so the
 * floor never shimmers.
 */
function drawVeins(c: CanvasRenderingContext2D, x: number, y: number, v: number) {
	c.strokeStyle = alpha(DUST, 0.5);
	c.lineWidth = 1;
	c.beginPath();
	c.moveTo(x + 3, y + T - 5 - (v % 3) * 3);
	c.lineTo(x + T / 2, y + T / 2);
	c.lineTo(x + T - 4, y + 4 + (v % 2) * 5);
	c.stroke();
	c.beginPath();
	if (v % 2 === 0) {
		c.moveTo(x + 5, y + 6);
		c.lineTo(x + 12, y + 13);
	} else {
		c.moveTo(x + T - 6, y + T - 7);
		c.lineTo(x + T - 14, y + T - 15);
	}
	c.stroke();
	for (let k = 0; k < 3; k++) {
		const gx = x + 5 + ((v * 7 + k * 9) % (T - 10));
		const gy = y + 5 + ((v * 5 + k * 13) % (T - 10));
		c.fillStyle = k === 0 ? DUST_BRIGHT : alpha(DUST, 0.75);
		c.fillRect(gx, gy, 2, 2);
	}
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
	if (o.scenery) drawScenery(c, o.scenery, o.ox, o.oy, o.still ? 0 : (o.t ?? 0));
	// Ambrosius goes over the tiles, so the walls behind him never cut him off
	for (let ty = 0; ty < rows.length; ty++) {
		for (let tx = 0; tx < rows[ty].length; tx++) {
			if (rows[ty][tx] !== 'A') continue;
			drawAmbrosius(c, o.ox + tx * T + T / 2, o.oy + ty * T + T / 2 + 8, o.t ?? 0);
		}
	}
}

/** Where a room's Ambrosius stands, in room world pixels, or null. */
export function ambrosiusAt(rows: string[]): { x: number; y: number } | null {
	for (let ty = 0; ty < rows.length; ty++) {
		const tx = rows[ty].indexOf('A');
		if (tx >= 0) return { x: (tx + 0.5) * TILE, y: (ty + 0.5) * TILE };
	}
	return null;
}
