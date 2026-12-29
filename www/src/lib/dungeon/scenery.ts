// A room's scenery: what its `d` tiles, bare floor, walls and pillars wear.
// Purely for the eye. What a player walks over is low and dim, so spikes,
// pickups and telegraphs still read at a glance. What stands on a `P` tile
// blocks walking and shots, so it is tall, lit from above and fills its tile.

import { palette, alpha, mix } from '@rwby/design-core';
import { LOW } from '../arena/scene';

const T = 64 / LOW;

export const THEMES = ['ruins', 'crypt', 'overgrown', 'autumn'] as const;
/** A dust mine is always dressed as one; no other room is. */
export type Theme = (typeof THEMES)[number] | 'mine';

type FloorProp =
	| 'rubble'
	| 'slab'
	| 'crack'
	| 'pebbles'
	| 'bones'
	| 'candles'
	| 'grass'
	| 'mushrooms'
	| 'leaves'
	| 'roots'
	| 'puddle';
type Obstacle =
	| 'column'
	| 'statue'
	| 'tomb'
	| 'grave'
	| 'crate'
	| 'barrel'
	| 'boulder'
	| 'stump'
	| 'logs'
	| 'ore'
	| 'wall';
type WallProp = 'torch' | 'banner' | 'vines' | 'web';
export type Prop = { kind: FloorProp | WallProp | Obstacle; x: number; y: number; v: number };
export type Scenery = { theme: Theme; props: Prop[] };

// `d` tiles take a feature; bare floor now and then takes a small detail.
const FEATURES: Record<Theme, FloorProp[]> = {
	ruins: ['rubble', 'slab', 'puddle'],
	crypt: ['bones', 'candles', 'slab'],
	overgrown: ['grass', 'mushrooms', 'roots'],
	autumn: ['leaves', 'roots', 'leaves'],
	mine: [] // the tile's own crystal veins
};
const DETAILS: Record<Theme, FloorProp[]> = {
	ruins: ['crack', 'pebbles'],
	crypt: ['crack', 'pebbles'],
	overgrown: ['grass', 'crack', 'pebbles'],
	autumn: ['leaves', 'pebbles'],
	mine: ['pebbles', 'crack']
};
const WALLS: Record<Theme, WallProp[]> = {
	ruins: ['banner', 'web'],
	crypt: ['web', 'banner'],
	overgrown: ['vines'],
	autumn: ['banner', 'web'],
	mine: ['web']
};
const OBSTACLES: Record<Theme, Obstacle[]> = {
	ruins: ['column', 'statue', 'crate'],
	crypt: ['tomb', 'grave', 'statue'],
	overgrown: ['boulder', 'stump', 'column'],
	autumn: ['stump', 'logs', 'barrel'],
	mine: ['ore', 'crate', 'barrel']
};

/** A stable number for a cell, so nothing moves between frames. */
function hash(a: number, b: number, c: number): number {
	let h = Math.imul(a + 1, 374761393) ^ Math.imul(b + 1, 668265263) ^ Math.imul(c + 1, 1274126177);
	h = Math.imul(h ^ (h >>> 13), 1103515245);
	return (h ^ (h >>> 16)) >>> 0;
}

/**
 * Lays out a room's scenery from its floor position and interior tiles. The
 * border is left out of the seed: an opened crack must not redecorate the room.
 */
export function layScenery(rows: string[], floorX: number, floorY: number, theme?: Theme): Scenery {
	let seed = hash(floorX, floorY, 7);
	for (const row of rows.slice(1, -1)) {
		for (const ch of row.slice(1, -1)) seed = hash(seed, ch.charCodeAt(0), 3);
	}
	const look = theme ?? THEMES[seed % THEMES.length];
	const props: Prop[] = [];
	const pick = <K>(list: K[], v: number) => list[v % list.length];
	const last = rows.length - 1;
	for (let y = 0; y <= last; y++) {
		const right = rows[y].length - 1;
		for (let x = 0; x <= right; x++) {
			const v = hash(seed, x, y);
			const ch = rows[y][x];
			if (ch === 'P') {
				// side by side they are one low wall, alone each is a thing
				const joined = [rows[y][x - 1], rows[y][x + 1], rows[y - 1]?.[x], rows[y + 1]?.[x]];
				const kind = joined.includes('P') ? 'wall' : pick(OBSTACLES[look], v >>> 3);
				props.push({ kind, x, y, v });
			} else if (ch === 'd' && FEATURES[look].length)
				props.push({ kind: pick(FEATURES[look], v >>> 3), x, y, v });
			else if (ch === '.' && v % 7 === 0)
				props.push({ kind: pick(DETAILS[look], v >>> 3), x, y, v });
			else if (ch === '#' && y === 0) {
				if (x === 3 || x === right - 3) props.push({ kind: 'torch', x, y, v });
				else if (x > 0 && x < right && x !== 7 && v % 3 === 0)
					props.push({ kind: pick(WALLS[look], v >>> 3), x, y, v });
			}
		}
	}
	return { theme: look, props };
}

const STONE = palette.canvas4;
const STONE_HI = palette.canvas5;
const STONE_TOP = palette.canvas6;
const SEAM = palette.canvas1;
const WOOD_HI = mix(palette.torchDim, palette.canvas3, 0.35);
const WOOD = mix(palette.torchDim, palette.canvas2, 0.55);
const WOOD_LO = mix(palette.torchDim, palette.canvas1, 0.75);
const OLD_BONE = mix(palette.inkLo, palette.canvas3, 0.35);
const LEAF = mix(palette.success, palette.canvas2, 0.72);
const LEAF_LO = mix(palette.success, palette.canvas1, 0.84);
// rust and amber, so fallen leaves never read as blood
const FALL = mix(palette.torch, palette.canvas2, 0.45);
const FALL_LO = mix(mix(palette.teamRed, palette.torch, 0.45), palette.canvas1, 0.55);
const BARK = mix(palette.torchDim, palette.canvas1, 0.65);
// never the Dust's blue: a mushroom must not pass for a crystal
const CAP = mix(palette.torch, palette.canvas3, 0.6);
const CLOTH = mix(palette.teamRed, palette.canvas0, 0.5);

/** Draws the scenery over the room's tiles; t is the clock in seconds, 0 holds the flames still. */
export function drawScenery(
	c: CanvasRenderingContext2D,
	scenery: Scenery,
	ox: number,
	oy: number,
	t: number
): void {
	for (const p of scenery.props) drawProp(c, p, ox + p.x * T, oy + p.y * T, t, scenery.theme);
}

function drawProp(
	c: CanvasRenderingContext2D,
	p: Prop,
	x: number,
	y: number,
	t: number,
	theme: Theme
) {
	const v = p.v;
	const box = (col: string, bx: number, by: number, w: number, h: number) => {
		c.fillStyle = col;
		c.fillRect(x + bx, y + by, w, h);
	};
	// k-th scattered spot of this tile, kept off its edges
	const spot = (k: number): [number, number] => {
		const s = hash(v, k, 11);
		return [4 + (s % (T - 11)), 5 + ((s >>> 8) % (T - 12))];
	};
	// what a tall thing stands on: a dark footing the size of its tile
	const footing = () => box(alpha(palette.canvas0, 0.7), 1, 5, 30, 26);
	switch (p.kind) {
		case 'column':
			// a square plinth under a snapped, fluted drum
			footing();
			box(STONE, 3, 20, 26, 9);
			box(STONE_HI, 3, 20, 26, 2);
			box(STONE, 7, 4, 18, 17);
			box(STONE_HI, 7, 4, 5, 17);
			for (const a of [13, 17, 21]) box(SEAM, a, 7, 1, 13);
			box(STONE_TOP, 7, 3, 18, 3);
			box(STONE_TOP, 7 + (v % 9), 1, 7, 2);
			break;
		case 'statue':
			// a hooded huntress, hands on a planted sword
			footing();
			box(STONE, 5, 23, 22, 7);
			box(STONE_HI, 5, 23, 22, 2);
			box(STONE, 9, 9, 14, 14);
			box(STONE_HI, 9, 9, 4, 14);
			box(STONE_HI, 11, 2, 10, 8);
			box(STONE_TOP, 11, 2, 10, 2);
			box(SEAM, 13, 5, 6, 4);
			box(STONE_TOP, 15, 11, 2, 12);
			box(STONE_TOP, 12, 13, 8, 2);
			break;
		case 'tomb':
			// a stone coffin, its lid carved with a claw
			footing();
			box(STONE, 5, 4, 22, 26);
			box(STONE_HI, 5, 2, 22, 22);
			box(STONE_TOP, 5, 2, 22, 2);
			box(STONE_TOP, 5, 2, 2, 22);
			box(STONE, 9, 6, 14, 15);
			for (const a of [12, 15, 18]) box(STONE_TOP, a, 9, 1, 9);
			box(SEAM, 5, 24, 22, 1);
			break;
		case 'grave':
			footing();
			box(STONE, 5, 26, 22, 4);
			box(STONE, 7, 6, 18, 21);
			box(STONE_HI, 7, 6, 15, 20);
			box(STONE_HI, 10, 3, 12, 3);
			box(STONE_TOP, 10, 3, 12, 1);
			box(STONE_TOP, 7, 6, 3, 1);
			for (const b of [11, 15, 19]) box(SEAM, 11, b, 8 - (b % 4), 1);
			break;
		case 'crate':
			footing();
			box(WOOD_LO, 3, 4, 26, 26);
			box(WOOD, 3, 3, 26, 20);
			box(WOOD_HI, 3, 3, 26, 2);
			for (const b of [9, 15]) box(WOOD_LO, 5, b, 22, 1);
			for (const a of [3, 26]) box(WOOD_HI, a, 3, 3, 20);
			for (let k = 0; k < 16; k++) box(WOOD_HI, 7 + k, 6 + k, 3, 1);
			break;
		case 'barrel':
			footing();
			box(WOOD_LO, 6, 5, 20, 25);
			box(WOOD, 5, 9, 22, 17);
			box(WOOD, 7, 5, 6, 24);
			for (const a of [12, 18, 23]) box(WOOD_LO, a, 8, 1, 21);
			for (const b of [11, 23]) box(STONE_TOP, 5, b, 22, 2);
			c.fillStyle = WOOD_HI;
			c.beginPath();
			c.ellipse(x + 16, y + 6, 10, 4, 0, 0, Math.PI * 2);
			c.fill();
			c.fillStyle = WOOD_LO;
			c.beginPath();
			c.ellipse(x + 16, y + 6, 7, 2, 0, 0, Math.PI * 2);
			c.fill();
			break;
		case 'boulder':
		case 'ore':
			// a rough rock: moss on it in the wild, ore in a mine
			footing();
			box(STONE, 2, 12, 28, 17);
			box(STONE, 6, 5, 19, 24);
			box(STONE_HI, 5, 8, 17, 12);
			box(STONE_HI, 9, 4, 13, 5);
			box(STONE_TOP, 9, 4, 11, 2);
			box(SEAM, 20, 13, 1, 9);
			box(SEAM, 16, 21, 5, 1);
			if (p.kind === 'boulder') {
				box(LEAF, 6, 5, 10, 2);
				box(LEAF_LO, 5, 7, 7, 3);
				box(LEAF_LO, 23, 14, 5, 2);
				break;
			}
			// dull ore, never Dust blue: only the crystal worth taking glows
			for (const [a, b, h] of [
				[9, 12, 6],
				[14, 9, 5],
				[23, 17, 6]
			]) {
				box(palette.torchDim, a, b, 3, h - 2);
				box(WOOD, a + 2, b + 1, 2, h - 2);
			}
			break;
		case 'stump':
			footing();
			box(WOOD_LO, 2, 24, 28, 5);
			box(WOOD_LO, 5, 10, 22, 18);
			box(WOOD, 5, 10, 7, 17);
			for (const a of [14, 19, 23]) box(BARK, a, 14, 1, 12);
			for (const [rx, ry, col] of [
				[12, 7, WOOD_HI],
				[8, 4.5, WOOD],
				[4, 2, WOOD_HI]
			] as const) {
				c.fillStyle = col;
				c.beginPath();
				c.ellipse(x + 16, y + 10, rx, ry, 0, 0, Math.PI * 2);
				c.fill();
			}
			break;
		case 'logs':
			// cut ends facing out, two below and one on top
			footing();
			for (const [a, b] of [
				[9, 22],
				[23, 22],
				[16, 10]
			]) {
				for (const [r, col] of [
					[7.5, WOOD_LO],
					[6, WOOD_HI],
					[3.5, WOOD],
					[1.5, WOOD_HI]
				] as const) {
					c.fillStyle = col;
					c.beginPath();
					c.arc(x + a, y + b, r, 0, Math.PI * 2);
					c.fill();
				}
			}
			break;
		case 'wall': {
			// broken masonry running into its neighbours, edge to edge
			box(STONE, 0, 0, T, T);
			box(STONE_HI, 0, 0, T, 22);
			box(STONE_TOP, 0, 0, T, 2);
			for (const b of [10, 21]) box(SEAM, 0, b, T, 1);
			box(SEAM, 0, 0, 1, 10);
			box(SEAM, 16, 11, 1, 10);
			box(SEAM, 8, 22, 1, 10);
			box(SEAM, 24, 22, 1, 10);
			const chip = 4 + (v % 18);
			box(STONE, chip, 3, 6, 3);
			const growth = theme === 'overgrown' ? LEAF : theme === 'autumn' ? FALL_LO : null;
			if (growth) {
				for (let k = 0; k < 5; k++) box(growth, k * 6 + (hash(v, k, 6) % 4), 0, 5, 2 + (k % 3));
			}
			break;
		}
		case 'rubble':
			for (let k = 0; k < 6; k++) {
				const [a, b] = spot(k);
				const w = 3 + (hash(v, k, 5) % 4);
				box(SEAM, a, b + 2, w + 1, w - 1);
				box(STONE, a, b, w, w - 1);
				box(STONE_HI, a, b, w - 1, 1);
			}
			break;
		case 'slab': {
			// a carved flagstone set flush in the floor, split across: no
			// height and no shadow, since it is walked over
			box(SEAM, 4, 7, 23, 1);
			box(SEAM, 4, 22, 23, 1);
			box(SEAM, 3, 8, 1, 14);
			box(SEAM, 27, 8, 1, 14);
			box(SEAM, 8, 12, 15, 1);
			box(SEAM, 8, 16, 11, 1);
			const s = 12 + (v % 7);
			box(SEAM, s, 8, 1, 6);
			box(SEAM, s + 1, 13, 1, 9);
			break;
		}
		case 'crack': {
			let a = 6 + (v % 8);
			let b = 6;
			for (let k = 0; k < 6; k++) {
				box(SEAM, a, b, 2, 4);
				a += (hash(v, k, 2) % 5) - 1;
				b += 3;
			}
			break;
		}
		case 'pebbles':
			for (let k = 0; k < 4; k++) {
				const [a, b] = spot(k);
				box(SEAM, a, b + 1, 3, 1);
				box(STONE, a, b, 2 + (k % 2), 1);
			}
			break;
		case 'bones': {
			// a skull and two crossed bones
			box(OLD_BONE, 7, 8, 8, 6);
			box(OLD_BONE, 8, 14, 6, 2);
			box(SEAM, 8, 10, 2, 2);
			box(SEAM, 12, 10, 2, 2);
			for (let k = 0; k < 10; k++) {
				box(OLD_BONE, 14 + k, 18 + (k >> 1), 2, 1);
				box(OLD_BONE, 14 + k, 23 - (k >> 1), 2, 1);
			}
			break;
		}
		case 'candles':
			for (let k = 0; k < 3; k++) {
				const a = 8 + k * 7;
				const h = 4 + (hash(v, k, 4) % 4);
				const lift = t ? Math.round(Math.sin(t * 7 + k * 2 + v) * 0.6) : 0;
				c.fillStyle = alpha(palette.torch, 0.08);
				c.beginPath();
				c.arc(x + a + 1, y + 21 - h, 7, 0, Math.PI * 2);
				c.fill();
				box(OLD_BONE, a, 22 - h, 3, h);
				box(palette.torchDim, a + 1, 20 - h - lift, 1, 2 + lift);
			}
			break;
		case 'grass':
			for (let k = 0; k < 7; k++) {
				const [a, b] = spot(k);
				box(LEAF_LO, a, b, 1, 4);
				box(LEAF, a + 1, b - 2, 1, 6);
				box(LEAF_LO, a + 2, b + 1, 1, 3);
			}
			break;
		case 'mushrooms':
			for (let k = 0; k < 4; k++) {
				const [a, b] = spot(k);
				box(OLD_BONE, a + 2, b + 2, 1, 3);
				box(CAP, a, b, 5, 2);
				box(CAP, a + 1, b - 1, 3, 1);
			}
			break;
		case 'leaves':
			for (let k = 0; k < 6; k++) {
				const [a, b] = spot(k);
				// a pointed leaf on its stem
				const col = k % 3 ? FALL_LO : FALL;
				box(col, a, b, 4, 2);
				box(col, a + 1, b - 1, 3, 1);
				box(BARK, a - 1, b + 2, 1, 1);
			}
			break;
		case 'roots':
			for (let k = 0; k < 3; k++) {
				let b = 7 + k * 8;
				for (let a = 2; a < T - 3; a += 3) {
					box(BARK, a, b, 4, 2 - (a > 18 ? 1 : 0));
					b += (hash(v, a, k) % 3) - 1;
				}
			}
			break;
		case 'puddle':
			c.fillStyle = palette.canvas3;
			c.beginPath();
			c.ellipse(x + T / 2, y + T / 2, 12, 7, 0, 0, Math.PI * 2);
			c.fill();
			box(STONE_HI, 10, 13, 6, 1);
			box(STONE, 17, 18, 5, 1);
			break;
		case 'torch': {
			const beat = t ? Math.sin(t * 9 + v) + Math.sin(t * 5.3 + v) : 0;
			// its light falls down the wall and onto the floor below
			for (const [r, a] of [
				[46, 0.035],
				[30, 0.05],
				[16, 0.08]
			]) {
				c.fillStyle = alpha(palette.torch, a);
				c.beginPath();
				c.arc(x + T / 2, y + 16, r + beat, 0, Math.PI * 2);
				c.fill();
			}
			const h = 7 + Math.round(beat);
			box(BARK, 15, 16, 3, 9);
			box(palette.torchDim, 13, 15, 7, 2);
			box(palette.torch, 14, 15 - h, 5, h);
			box(palette.torchBright, 15, 15 - Math.round(h * 0.6), 3, Math.round(h * 0.6));
			break;
		}
		case 'banner':
			box(palette.torchDim, 8, 4, 16, 1);
			box(CLOTH, 10, 5, 12, 17);
			box(CLOTH, 10, 22, 4, 3);
			box(CLOTH, 18, 22, 4, 3);
			// three claw marks: a cross here would promise healing
			for (let k = 0; k < 8; k++) {
				for (const a of [12, 15, 18]) box(OLD_BONE, a + (k >> 2), 9 + k, 1, 1);
			}
			break;
		case 'vines':
			for (let k = 0; k < 6; k++) {
				const len = 8 + (hash(v, k, 9) % 18);
				box(LEAF_LO, 3 + k * 5, 0, 1, len);
				for (let b = 3; b < len; b += 5) box(LEAF, 2 + k * 5 + (b % 2), b, 2, 2);
			}
			break;
		case 'web':
			c.strokeStyle = alpha(palette.inkLo, 0.35);
			c.lineWidth = 1;
			c.beginPath();
			for (const [a, b] of [
				[22, 3],
				[17, 15],
				[4, 22]
			]) {
				c.moveTo(x + 1, y + 1);
				c.lineTo(x + a, y + b);
			}
			for (const r of [8, 14, 19]) {
				c.moveTo(x + r, y + 2);
				c.lineTo(x + r * 0.7, y + r * 0.65);
				c.lineTo(x + 3, y + r);
			}
			c.stroke();
			break;
	}
}
