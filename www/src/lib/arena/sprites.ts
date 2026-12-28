// The pixel sprites: 12×16 character templates recoloured per card palette,
// and the procedural Grimm bodies. Ported from the prototype unchanged.
import { palette, alpha, mix } from '@rwby/design-core';

export const TAU = Math.PI * 2;

export type CharView = 'side' | 'down' | 'up';

export function shade(h: string, k: number): string {
	const c = rgb(h).map((v) => Math.max(0, Math.min(255, Math.round(v * k))));
	return `rgb(${c})`;
}

function rgb(h: string): number[] {
	const s = h.replace('#', '');
	return [0, 2, 4].map((i) => parseInt(s.slice(i, i + 2), 16));
}

// Character bodies are 12×16 pixel templates. Halves are mirrored for the
// front and back views; the side view faces right and is flipped for left.
// k outline, h hair, H hair shade, s skin, e eye, o outfit, O outfit shade,
// a accent, w weapon.
const HALF_FRONT = [
	'....kk',
	'..kkhh',
	'.khhhh',
	'.khhhh',
	'.khsss',
	'.khses',
	'..ksss',
	'...kko',
	'..kooo',
	'.koooo',
	'kskooo',
	'..kooo',
	'..kaaa',
	'..kOk.',
	'..kOk.',
	'..kkk.'
];

const SIDE = [
	'....kkkk....',
	'...khhhhkk..',
	'..khhhhhhhk.',
	'..khhhhhhhk.',
	'..khhhssssk.',
	'..khhhssesk.',
	'...khhsssk..',
	'....kkook...',
	'...koooook..',
	'...kooooosk.',
	'...koooook..',
	'...kooook...',
	'...kaaaak...',
	'....kOOk....',
	'....kOOk....',
	'....kkkk....'
];

const SIDE_STRIDE = ['...kOkkOk...', '..kOk..kOk..', '..kk....kk..'];

function frontGrid(): string[][] {
	return HALF_FRONT.map((r) => (r + [...r].reverse().join('')).split(''));
}

function baseGrid(view: CharView): string[][] {
	if (view === 'side') return SIDE.map((r) => r.split(''));
	const g = frontGrid();
	if (view === 'up') {
		for (let y = 4; y <= 6; y++)
			for (let x = 0; x < 12; x++) if ('se'.includes(g[y][x])) g[y][x] = 'h';
	}
	return g;
}

/** Overlays a body shape on a base grid: walking legs, outfit cuts, weapons. */
export function applyBody(g: string[][], body: string, view: CharView, frame: number): string[][] {
	const set = (x: number, y: number, c: string) => {
		if (y >= 0 && y < 16 && x >= 0 && x < 12) g[y][x] = c;
	};
	// walking legs
	if (frame === 1 || frame === 3) {
		if (view === 'side') SIDE_STRIDE.forEach((r, i) => (g[13 + i] = r.split('')));
		else {
			const side = frame === 1 ? [7, 8, 9] : [2, 3, 4];
			side.forEach((x) => {
				if (g[15][x] !== '.') g[15][x] = '.';
				if (g[14][x] === 'O') g[14][x] = 'k';
			});
		}
	}
	if (body === 'heavy') {
		for (let y = 7; y <= 12; y++) {
			const row = g[y];
			const i = row.findIndex((c) => c !== '.');
			const j = 11 - [...row].reverse().findIndex((c) => c !== '.');
			if (i > 0 && row[i] === 'k') {
				row[i - 1] = 'k';
				row[i] = y < 9 ? 'a' : 'O';
			}
			if (j < 11 && row[j] === 'k') {
				row[j + 1] = 'k';
				row[j] = y < 9 ? 'a' : 'O';
			}
		}
	} else if (body === 'caster') {
		for (let y = 12; y <= 15; y++) {
			const hw = 2 + (y - 12);
			for (let x = 0; x < 12; x++) g[y][x] = '.';
			for (let x = 6 - hw - 1; x <= 5 + hw + 1; x++)
				set(x, y, x === 6 - hw - 1 || x === 5 + hw + 1 || y === 15 ? 'k' : y === 14 ? 'a' : 'o');
		}
		if (view === 'up')
			for (let y = 8; y <= 11; y++) for (let x = 0; x < 12; x++) if (g[y][x] === 'o') g[y][x] = 'a';
	} else if (body === 'light') {
		for (let x = 0; x < 12; x++) if (g[7][x] === 'o') g[7][x] = 'a';
		if (view === 'up')
			for (let y = 8; y <= 12; y++) for (let x = 0; x < 12; x++) if (g[y][x] === 'o') g[y][x] = 'a';
	} else if (body === 'ranged') {
		if (view === 'side') {
			set(10, 9, 'w');
			set(11, 9, 'w');
			set(11, 8, 'w');
		} else if (view === 'down') {
			set(10, 11, 'w');
			set(10, 12, 'w');
			set(11, 12, 'w');
		} else {
			set(1, 9, 'w');
			set(1, 8, 'w');
		}
	}
	if (frame === 4) {
		// attack: weapon thrust towards the facing
		if (view === 'side') {
			set(10, 9, 's');
			set(11, 9, 'w');
			set(11, 8, 'w');
			set(11, 7, 'w');
		} else if (view === 'down') {
			set(10, 11, 'w');
			set(10, 12, 'w');
			set(10, 13, 'w');
			set(11, 14, 'w');
		} else {
			set(10, 7, 'w');
			set(10, 6, 'w');
			set(11, 5, 'w');
		}
	}
	return g;
}

const spriteCache = new Map<string, HTMLCanvasElement>();

/** A recoloured character sprite, cached by body, palette, view and frame. */
export function charSprite(
	body: string,
	pal: string[],
	view: CharView,
	frame: number
): HTMLCanvasElement {
	const key = `${body}|${pal}|${view}|${frame}`;
	const cached = spriteCache.get(key);
	if (cached) return cached;
	const colours: Record<string, string> = {
		k: palette.canvas0,
		h: pal[0],
		H: shade(pal[0], 0.7),
		s: pal[3] || '#f0d2bd', // skin is character art, not a UI color
		e: palette.canvas1,
		o: pal[1],
		O: shade(pal[1], 0.65),
		a: pal[2],
		w: palette.ink
	};
	const g = applyBody(baseGrid(view), body, view, frame);
	const c = document.createElement('canvas');
	c.width = 12;
	c.height = 16;
	const x = c.getContext('2d')!;
	g.forEach((row, yy) =>
		row.forEach((ch, xx) => {
			if (ch === '.') return;
			x.fillStyle = colours[ch] || '#f0f'; // magenta flags a sprite cell with no colour
			x.fillRect(xx, yy, 1, 1);
		})
	);
	spriteCache.set(key, c);
	return c;
}

export type GrimmLook = {
	body: string;
	/** the Grimm's id: its kind's own marks, or a body all its own */
	card?: string;
	fx: number;
	fy: number;
	fl?: boolean;
	rage?: boolean;
};

/** What a Grimm's drawing works with: facing up, centred on 0, 0. */
type Pen = {
	c: CanvasRenderingContext2D;
	ell: (x: number, y: number, rx: number, ry: number, col: string) => void;
	tri: (pts: number[], col: string) => void;
	/** a limb: a bent line, w pixels thick */
	limb: (pts: number[], w: number, col: string) => void;
	t: number;
	moving: boolean;
	stride: number;
	BLACK: string;
	FUR: string;
	BONE: string;
	accent: string;
};

/** What tells apart the Grimm that share a body, drawn over it. */
const MARKS: Record<string, (p: Pen) => void> = {
	boarbatusk: ({ ell, tri, BONE }) => {
		// curled tusks and a plated back
		for (const s of [-1, 1]) tri([s * 4, -15, s * 9, -14, s * 11, -25], BONE);
		ell(0, 3, 6, 8, BONE);
	},
	nevermore: ({ tri, BONE }) => {
		// a long beak and quills on the wings
		tri([-2, -20, 2, -20, 0, -27], BONE);
		for (const s of [-1, 1])
			for (const x of [12, 17, 22]) tri([s * x, 2, s * (x + 2), 2, s * x, 9], BONE);
	},
	teryx: ({ tri, BONE, BLACK }) => {
		// a crest and clawed wingtips
		tri([-3, -10, 3, -10, 0, 2], BONE);
		for (const s of [-1, 1]) tri([s * 22, -2, s * 26, -2, s * 26, -10], BLACK);
	},
	wyvern: ({ tri, ell, BONE, accent }) => {
		// horns, and the pools it drips along its back
		for (const s of [-1, 1]) tri([s * 3, -14, s * 6, -13, s * 9, -23], BONE);
		for (const y of [-2, 5, 11]) ell(0, y, 2, 2, accent);
	}
};

// Colours the card art gives a Grimm beyond black, bone and red: character
// art, not UI colours.
const SAC = ['#4c5125', '#7b9c4d', '#a9ce59'];
const STONE = ['#33484a', '#647774', '#8c9a95'];
const PLATE = ['#a0947d', '#e6dcb5'];

/** The Grimm whose build no shared body fits, each drawn whole after its
 * card art (or the show, for those only a dungeon has). */
const BODIES: Record<string, (p: Pen) => void> = {
	beowolf: ({ c, ell, tri, limb, stride, BLACK, BONE, accent }) => {
		// front heavy: a jagged ruff, long forearms, a wolf's muzzle, a bushy tail
		const RUFF = palette.canvas4;
		tri([-4, 14, 4, 14, 3 + stride, 33], BLACK);
		ell(1 + stride / 3, 21, 4, 6, BLACK);
		for (const s of [-1, 1]) {
			limb([s * 5, 12, s * 12, 15 - s * stride, s * 11, 21 - s * stride], 5, BLACK);
			const y = s * stride;
			limb([s * 8, -1, s * 20, 1 + y, s * 19, -10 + y], 6, BLACK);
			ell(s * 19, -12 + y, 4, 4, BLACK);
			for (const [x, k] of [
				[16, 14],
				[19, 16],
				[22, 21]
			])
				tri([s * x - 1.5, -14 + y, s * x + 1.5, -14 + y, s * k, -22 + y], BONE);
		}
		ell(0, 9, 7, 10, BLACK);
		ell(0, 0, 12, 8, BLACK);
		// the ruff: ragged tufts round the neck and shoulders
		for (let i = 0; i < 9; i++) {
			const a = (i / 8) * Math.PI;
			const x = Math.cos(a);
			const y = Math.sin(a);
			const d = i % 2 ? 12 : 15;
			tri(
				[x * 6 - y * 4, -6 + y * 6 + x * 4, x * 6 + y * 4, -6 + y * 6 - x * 4, x * d, -5 + y * d],
				RUFF
			);
		}
		ell(0, -6, 8, 7, RUFF);
		for (const y of [3, 10]) {
			tri([-2.5, y, 2.5, y, 0, y + 7], BONE);
			tri([-1, y + 4, 1, y + 4, 0, y + 7], accent);
		}
		// pointed ears laid back, the mask, a long muzzle with a dark nose
		for (const s of [-1, 1]) {
			tri([s * 2, -12, s * 8, -13, s * 10, -3], BLACK);
			tri([s * 4, -11, s * 7, -12, s * 8.5, -6], accent);
		}
		ell(0, -14, 6.5, 6, BLACK);
		ell(0, -21, 4, 7, BLACK);
		ell(0, -14, 5.5, 5, BONE);
		ell(0, -20, 3, 5.5, BONE);
		c.fillStyle = BLACK;
		c.fillRect(-1, -27, 3, 2);
		c.fillStyle = accent;
		for (const s of [-1, 1]) {
			c.fillRect(s * 3.5 - 1, -16, 2, 2);
			c.fillRect(s * 2 - 0.5, -12, 1, 3);
		}
		c.fillRect(0, -20, 1, 4);
	},
	sabyr: ({ c, ell, tri, limb, t, stride, BLACK, BONE, accent }) => {
		// a long smooth cat: bold ribs, a bony tail, fangs hung from the muzzle
		const w = Math.sin(t * 3) * 3;
		limb([0, 17, 0, 21, w, 26, -w, 32], 2, BONE);
		for (const s of [-1, 1]) {
			for (const [y, d] of [
				[-3, stride],
				[15, -stride]
			]) {
				limb([s * 7, y, s * 14, y - 3, s * 14, y - 8 + s * d], 5, BLACK);
				ell(s * 14, y - 9 + s * d, 3.5, 3, BLACK);
				for (const x of [12, 14, 16]) limb([s * x, y - 11 + s * d, s * x, y - 13 + s * d], 1, BONE);
			}
		}
		ell(0, -2, 10, 9, BLACK);
		ell(0, 6, 8, 13, BLACK);
		ell(0, 14, 9.5, 7, BLACK);
		for (const s of [-1, 1]) {
			for (const y of [3, 6, 9]) limb([s * 2, y - 1, s * 7, y + 1.5], 1.5, BONE);
			ell(s * 7, -3, 3, 3.5, BONE);
			ell(s * 6, 15, 2.5, 3, BONE);
		}
		tri([-1.5, 13, 1.5, 13, 0, 18], BONE);
		// round ears behind a wide skull, a dark muzzle, a fang down each side
		for (const s of [-1, 1]) {
			ell(s * 7, -11, 3.5, 3.5, palette.canvas4);
			ell(s * 7, -11, 2.5, 2.5, BLACK);
		}
		ell(0, -15, 7.5, 7, BLACK);
		ell(0, -21, 4.5, 6, BLACK);
		ell(0, -15, 6.5, 5.5, BONE);
		ell(0, -20, 3.5, 4.5, BONE);
		c.fillStyle = BLACK;
		c.fillRect(-2, -25, 4, 2);
		c.fillStyle = accent;
		for (const s of [-1, 1]) {
			c.fillRect(s * 4 - 1, -17, 2, 2);
			c.fillRect(s * 4 - 0.5, -13, 1, 2);
		}
		c.fillRect(0, -15, 1, 5);
		for (const s of [-1, 1]) {
			tri([s * 1.5, -18, s * 9, -17, s * 5, -34], BLACK);
			tri([s * 3, -19, s * 7.5, -18, s * 5, -32], BONE);
		}
	},
	'petra-geist': ({ c, t, moving, BONE, accent }) => {
		// a golem of floating boulders: slab arms, a bone mask with one eye
		const rock = (x: number, y: number, rx: number, ry: number, turn: number) => {
			for (const [k, col, up] of [
				[1, STONE[0], 0],
				[0.84, STONE[1], 0],
				[0.5, STONE[2], 0.22]
			] as const) {
				c.fillStyle = col;
				c.beginPath();
				for (let i = 0; i < 6; i++) {
					const a = turn + (i / 6) * TAU;
					const d = k * (i % 2 ? 0.9 : 1);
					c.lineTo(x + (Math.cos(a) * d - up) * rx, y + (Math.sin(a) * d - up) * ry);
				}
				c.fill();
			}
		};
		const f = Math.sin(t * (moving ? 6 : 2)) * 2;
		const crack = (x: number, y: number, s: number) => {
			c.fillStyle = accent;
			c.fillRect(x, y, 2, 3);
			c.fillRect(x + s * 2, y + 3, 2, 3);
		};
		for (const s of [-1, 1]) {
			rock(s * 9, 21 - s * f, 7, 6, 0.3);
			rock(s * 25, 1 + s * f, 7, 7, 0.9);
			rock(s * 28, -15 + s * f, 10, 13, 0.5 * s);
			crack(s * 28 - 1, -13 + s * f, s);
			rock(s * 15, 17, 2.5, 2.5, 1);
		}
		for (const s of [-1, 1]) rock(s * 18, -5, 7, 7, 0.4);
		rock(0, 5, 20, 17, 0.25);
		crack(-11, 11, 1);
		crack(9, 4, -1);
		// the mask, at the front edge
		const hex = (r: number, col: string) => {
			c.fillStyle = col;
			c.beginPath();
			for (let i = 0; i < 6; i++)
				c.lineTo(Math.cos((i / 6) * TAU) * r, -8 + Math.sin((i / 6) * TAU) * r);
			c.fill();
		};
		hex(12, palette.canvas0);
		hex(10, BONE);
		c.fillStyle = accent;
		for (const s of [-1, 1]) {
			c.fillRect(s * 6 - 1, -11, 2, 5);
			c.fillRect(s * 4 - 1, -5, 2, 2);
		}
		c.beginPath();
		c.arc(0, -9, 4, 0, TAU);
		c.fill();
		c.fillStyle = palette.torchBright;
		c.fillRect(-2, -11, 4, 4);
	},
	nuckelavee: ({ c, ell, tri, limb, t, moving, stride, BLACK, BONE, accent }) => {
		// a broad horse in a lighter hide, the black horned rider on its back
		const HIDE = palette.canvas3;
		const sway = Math.sin(t * (moving ? 5 : 2)) * 3;
		limb([0, 33, sway, 39, -sway, 44], 3, BLACK);
		for (const s of [-1, 1]) {
			for (const [y, d] of [
				[-8, stride],
				[27, -stride]
			]) {
				limb([s * 9, y, s * 17, y - 2, s * 17, y - 9 + s * d], 5, BLACK);
				ell(s * 17, y - 11 + s * d, 3, 3, BONE);
			}
		}
		ell(0, 24, 14, 13, BLACK);
		ell(0, 6, 12, 18, BLACK);
		ell(0, 24, 12, 11, HIDE);
		ell(0, 6, 10, 16, HIDE);
		for (const s of [-1, 1])
			for (const y of [18, 22, 26]) limb([s * 5, y, s * 11, y + 2], 1.5, BONE);
		// neck, ragged mane, long skull
		for (const s of [-1, 1])
			for (const y of [-22, -17, -12]) tri([s * 3, y - 4, s * 4, y + 3, s * 11, y + 5], BLACK);
		ell(0, -18, 6, 11, BLACK);
		tri([-5, -25, 5, -25, 3, -43], BONE);
		tri([-5, -25, 5, -25, -3, -43], BONE);
		c.fillStyle = accent;
		c.fillRect(-4, -30, 2, 3);
		c.fillRect(2, -30, 2, 3);
		c.fillRect(0, -38, 1, 5);
		// the rider: arms trailing far out, two claws each
		for (const s of [-1, 1]) {
			limb([s * 11, 7, s * 25, 14 + s * sway, s * 35, -3 + s * sway], 4, BLACK);
			limb([s * 35, -4 + s * sway, s * 31, -15 + s * sway], 2, BONE);
			limb([s * 35, -4 + s * sway, s * 40, -14 + s * sway], 2, BONE);
		}
		// broad shoulders and a spine narrowing down the horse's back
		tri([-13, 5, 13, 5, 0, 25], palette.canvas5);
		ell(0, 7, 13, 6, palette.canvas5);
		tri([-11, 6, 11, 6, 0, 22], BLACK);
		ell(0, 7, 12, 5, BLACK);
		for (const y of [10, 14]) tri([-2, y, 2, y, 0, y + 6], BONE);
		// its head: horns from the temples, eyes and a torn mouth alight
		for (const s of [-1, 1]) limb([s * 4, 1, s * 12, 0, s * 15, -8, s * 11, -16], 2.5, BONE);
		ell(0, 1, 7, 7, palette.canvas5);
		ell(0, 1, 6, 6, BLACK);
		c.fillStyle = palette.torchBright;
		c.fillRect(-4, -2, 3, 2);
		c.fillRect(1, -2, 3, 2);
		c.fillStyle = palette.torch;
		c.fillRect(-3, 3, 6, 1);
		c.fillRect(-4, 2, 1, 1);
		c.fillRect(3, 2, 1, 1);
	},
	'queen-lancer': ({ c, ell, tri, limb, t, BLACK, BONE, accent }) => {
		// a giant hornet: four red wings, a plated abdomen, the long stinger
		const flap = Math.sin(t * 22) * 2;
		const wing = (pts: number[]) => {
			tri(pts, alpha(palette.danger, 0.6));
			limb([pts[0], pts[1], pts[2], pts[3]], 1, accent);
			limb([pts[0], pts[1], (pts[2] + pts[4]) / 2, (pts[3] + pts[5]) / 2], 1, accent);
		};
		for (const s of [-1, 1]) {
			wing([s * 4, -2, s * 30, 23 + flap, s * 20, 30 + flap]);
			wing([s * 4, -8, s * 42, -6 - flap, s * 36, 10 - flap]);
			for (const y of [-9, -5, -1]) limb([s * 5, y, s * 11, y - 3, s * 13, y + 3], 1.5, BLACK);
		}
		tri([-3, 27, 3, 27, 0, 38], BLACK);
		for (let i = 5; i >= 0; i--) {
			const y = 3 + i * 4.6;
			const r = 7.5 - Math.abs(i - 1.5) * 1.1;
			ell(0, y, r, 4, BLACK);
			ell(0, y - 0.5, r - 1.5, 2.4, BONE);
			c.fillStyle = accent;
			c.fillRect(-1, Math.round(y) - 1, 2, 2);
		}
		ell(0, -7, 7, 7, BLACK);
		ell(0, -7, 4.5, 4.5, BONE);
		for (const s of [-1, 1]) {
			limb([s * 3, -20, s * 8, -28, s * 15, -31], 1.5, BLACK);
			tri([s * 2, -20, s * 6, -18, s * 2, -27], BONE);
		}
		ell(0, -17, 6.5, 5.5, BLACK);
		ell(0, -17, 5, 4.5, BONE);
		c.fillStyle = accent;
		c.fillRect(-5, -19, 3, 3);
		c.fillRect(2, -19, 3, 3);
	},
	'regular-deathstalker': ({ c, ell, tri, limb, t, stride, BLACK, accent }) => {
		// a scorpion: pale plates, black claws, the golden sting over its back
		for (const s of [-1, 1]) {
			for (let i = 0; i < 4; i++) {
				const y = -6 + i * 7;
				const step = (i % 2 ? 1 : -1) * stride;
				limb([s * 12, y, s * 24, y - 3 + step, s * 30, y + 7 + step], 3, BLACK);
			}
			limb([s * 10, -11, s * 23, -14, s * 23, -21], 5, BLACK);
			ell(s * 22, -25, 7, 7, BLACK);
			ell(s * 23, -23, 4, 4, PLATE[1]);
			tri([s * 28, -27, s * 22, -29, s * 21, -38], BLACK);
			tri([s * 20, -28, s * 15, -25, s * 15, -36], BLACK);
		}
		ell(0, 4, 16, 18, BLACK);
		for (const [y, rx] of [
			[16, 10],
			[8, 14],
			[-1, 15],
			[-9, 12]
		]) {
			ell(0, y, rx, 6, PLATE[0]);
			ell(0, y - 1, rx - 1.5, 4, PLATE[1]);
			c.fillStyle = accent;
			c.fillRect(-rx + 4, y - 2, 3, 1);
			c.fillRect(rx - 7, y - 2, 3, 1);
		}
		c.fillStyle = accent;
		for (const x of [-6, -3, 2, 5]) c.fillRect(x, -14, 2, 2);
		// the tail comes from behind and arches forward
		const sway = Math.sin(t * 2) * 3;
		for (let i = 0; i < 6; i++) {
			const x = Math.sin((i / 5) * Math.PI * 0.8) * sway;
			ell(x, 25 - i * 6, 4.8 - i * 0.3, 4.2, BLACK);
			ell(x, 25 - i * 6, 3.4 - i * 0.3, 2.8, PLATE[1]);
		}
		const x = Math.sin(Math.PI * 0.8) * sway;
		ell(x, -11, 5, 5, palette.torch);
		tri([x - 4, -13, x + 4, -13, x, -25], palette.torchBright);
		ell(x - 1, -12, 2, 2, palette.torchBright);
	},
	cenitaur: ({ c, ell, tri, limb, t, stride, BLACK, BONE, accent }) => {
		// a mantis torso in front of a huge sac of green acid
		const breath = Math.sin(t * 2.5) * 0.8;
		for (const s of [-1, 1])
			for (let i = 0; i < 4; i++) {
				const y = 4 + i * 8;
				limb([s * 10, y, s * 21, y - 3 + (i % 2 ? stride : -stride), s * 25, y + 5], 2, BLACK);
			}
		ell(0, 17, 17 + breath, 20, BLACK);
		ell(0, 17, 15 + breath, 18, SAC[0]);
		ell(0, 16, 13 + breath, 15, SAC[1]);
		ell(-3, 12, 7, 8, SAC[2]);
		for (const y of [8, 15, 22, 29]) ell(0, y, 2.5, 2, BLACK);
		ell(0, -6, 7, 10, BLACK);
		limb([0, 2, 0, -12], 2, SAC[2]);
		for (const s of [-1, 1]) {
			for (const y of [-9, -4, 1]) tri([s * 5, y - 1, s * 5, y + 3, s * 12, y + 3], BONE);
			// the arms fold out, then the blades strike forward
			limb([s * 5, -11, s * 18, -10, s * 20, -19], 3, BLACK);
			tri([s * 22, -17, s * 17, -19, s * 10, -38], BONE);
		}
		ell(0, -18, 5, 5, BLACK);
		for (const s of [-1, 1]) tri([s * 1, -21, s * 5, -20, s * 3, -28], BONE);
		c.fillStyle = accent;
		c.fillRect(-4, -20, 2, 2);
		c.fillRect(2, -20, 2, 2);
	},
	creep: ({ c, ell, tri, limb, t, stride, BLACK, BONE, accent }) => {
		// an armless lizard on two hind legs: long skull ahead, thick tail behind
		const w = Math.sin(t * 8) * 3;
		limb([0, 11, w, 19], 9, BLACK);
		limb([w, 19, -w, 26], 5, BLACK);
		limb([-w, 26, -w * 1.5, 33], 2, BLACK);
		for (const s of [-1, 1]) {
			// bulky thighs at the hips, feet splayed out beside them
			const y = s * stride;
			limb([s * 9, 13 + y / 2, s * 17, 15 + y, s * 18, 8 + y], 4, BLACK);
			for (const x of [15, 18, 21]) limb([s * 18, 8 + y, s * x, 3 + y], 1.5, BONE);
			ell(s * 9, 11 + y / 2, 6, 7, palette.canvas4);
			ell(s * 9, 11 + y / 2, 4.5, 5.5, BLACK);
		}
		ell(0, 6, 6, 12, palette.canvas4);
		ell(0, 6, 5, 11, BLACK);
		for (const y of [-1, 5, 11, 17]) tri([-2.5, y, 2.5, y, 0, y + 6], BONE);
		// the armoured skull narrows to a blunt snout over a dark jaw
		tri([-8, -9, 8, -9, 0, -32], BLACK);
		ell(0, -10, 8.5, 7, BLACK);
		c.fillStyle = BONE;
		c.beginPath();
		for (const [x, y] of [
			[-7, -7],
			[-7, -13],
			[-4, -20],
			[-3, -26],
			[3, -26],
			[4, -20],
			[7, -13],
			[7, -7],
			[0, -4]
		])
			c.lineTo(x, y);
		c.fill();
		c.fillStyle = accent;
		for (const s of [-1, 1]) {
			c.fillRect(s * 5 - 1, -13, 2, 3);
			c.fillRect(s * 3 - 1, -18, 2, 2);
		}
		c.fillStyle = palette.canvas5;
		c.fillRect(0, -10, 1, 5);
		c.fillRect(-2, -25, 1, 2);
		c.fillRect(1, -25, 1, 2);
	},
	apathy: ({ c, ell, limb, t, BLACK, BONE, accent }) => {
		// skin on bones: ribs and spine showing, fingers dragging far ahead
		const sway = Math.sin(t * 1.5) * 2;
		for (const s of [-1, 1]) {
			limb([s * 2, 9, s * 5, 15 + s * sway, s * 3, 22 + s * sway], 2.5, BLACK);
			limb([s * 5, -1, s * 14, 3, s * 13, -11 + s * sway], 2.5, BLACK);
			for (const x of [9, 13, 17])
				limb([s * 13, -11 + s * sway, s * x, -17 + s * sway, s * (x - 1), -24 + s * sway], 1, BONE);
		}
		ell(0, 4, 5, 9, BLACK);
		limb([-7, -1, 7, -1], 3, BLACK);
		for (const y of [1, 4, 7]) limb([-4, y + 1, 0, y, 4, y + 1], 1, BONE);
		limb([0, 0, 0, 11], 1, BONE);
		// the skull hangs forward, its jaw open
		ell(0, -8, 5, 6, BLACK);
		ell(0, -7, 4, 4.5, BONE);
		ell(0, -13, 3, 3.5, BONE);
		ell(0, -12, 1.8, 2.4, BLACK);
		c.fillStyle = accent;
		c.fillRect(-3, -9, 2, 2);
		c.fillRect(1, -9, 2, 2);
	},
	beringel: ({ c, ell, tri, limb, t, moving, stride, BLACK, FUR, BONE, accent }) => {
		// a silverback on its knuckles: plated arms, the red eye on its back
		const arm = moving ? Math.sin(t * 7) * 3 : 0;
		for (const s of [-1, 1]) {
			limb([s * 8, 18, s * 14, 25 - s * stride], 9, BLACK);
			limb([s * 14, -4, s * 27, -7 + s * arm, s * 24, -22 + s * arm], 12, BLACK);
			ell(s * 24, -26 + s * arm, 8, 6, BLACK);
			// forearm guard and knuckles
			ell(s * 28, -13 + s * arm, 4, 8, BONE);
			for (const x of [19, 23, 27]) ell(s * x, -30 + s * arm, 1.5, 1.5, BONE);
		}
		ell(0, 10, 14, 16, BLACK);
		ell(0, 0, 20, 12, BLACK);
		ell(0, 11, 10, 12, FUR);
		for (const s of [-1, 1]) {
			ell(s * 15, -4, 6, 5, BONE);
			tri([s * 11, 14, s * 14, 8, s * 7, 6], BONE);
		}
		// the eye
		tri([-7, 8, 7, 8, 0, 4], accent);
		tri([-7, 8, 7, 8, 0, 12], accent);
		ell(0, 8, 2, 2, BLACK);
		ell(0, -14, 8, 7, BLACK);
		ell(0, -16, 6, 5.5, BONE);
		tri([-6, -14, 6, -14, 0, -8], BONE);
		c.fillStyle = accent;
		c.fillRect(-4, -18, 3, 2);
		c.fillRect(1, -18, 3, 2);
		c.fillStyle = BLACK;
		c.fillRect(-3, -22, 6, 1);
	},
	ursa: ({ c, ell, tri, stride, BLACK, FUR, BONE, accent }) => {
		// a wide bear, spikes all over the back
		for (const s of [-1, 1]) {
			ell(s * 14, -8 + s * stride, 5, 6, BLACK);
			ell(s * 13, 12 - s * stride, 5, 6, BLACK);
			tri([s * 17, -12, s * 11, -12, s * 14, -19], BONE);
		}
		ell(0, 2, 15, 18, BLACK);
		ell(0, 4, 11, 13, FUR);
		for (const [x, y] of [
			[-7, -2],
			[7, -2],
			[0, 3],
			[-6, 10],
			[6, 10]
		])
			tri([x - 3, y + 3, x + 3, y + 3, x, y - 6], BONE);
		ell(0, -15, 8, 7, BLACK);
		ell(0, -17, 6, 5, BONE);
		c.fillStyle = accent;
		c.fillRect(-4, -18, 2, 2);
		c.fillRect(2, -18, 2, 2);
	},
	centinel: ({ c, ell, tri, t, BLACK, BONE, accent }) => {
		// a centipede: plates in a wave, legs on both sides
		for (let i = 5; i >= 0; i--) {
			const x = Math.sin(t * 6 + i) * 2.5;
			const y = -10 + i * 6;
			for (const s of [-1, 1]) tri([x, y - 1, x, y + 2, x + s * 12, y + 3], BLACK);
			ell(x, y, 6.5 - i * 0.6, 4, BLACK);
			ell(x, y, 4 - i * 0.4, 2, BONE);
		}
		for (const s of [-1, 1]) tri([s * 2, -13, s * 6, -12, s * 2, -21], BONE);
		c.fillStyle = accent;
		c.fillRect(-3, -14, 2, 2);
		c.fillRect(1, -14, 2, 2);
	},
	seer: ({ c, ell, t, BLACK, FUR, BONE, accent }) => {
		// a glass orb trailing tendrils
		c.lineWidth = 2;
		c.strokeStyle = BLACK;
		for (let i = -2; i <= 2; i++) {
			c.beginPath();
			c.moveTo(i * 4, 4);
			c.quadraticCurveTo(
				i * 5 + Math.sin(t * 3 + i) * 4,
				14,
				i * 4 + Math.sin(t * 3 + i + 1) * 4,
				24
			);
			c.stroke();
		}
		ell(0, -3, 11, 11, BLACK);
		ell(0, -3, 8, 8, FUR);
		ell(0, -3, 4 + Math.sin(t * 4), 4 + Math.sin(t * 4), accent);
		for (const s of [-1, 1]) ell(s * 9, 3, 2, 4, BONE);
	}
};

let grimmCanvas: HTMLCanvasElement | null = null;

/** A Grimm drawn procedurally on a small canvas, facing its direction. */
export function drawGrimm(b: GrimmLook, t: number, moving: boolean): HTMLCanvasElement {
	// room for the wings and the claws at any angle
	const size = b.body === 'giant' ? 96 : b.body === 'flyer' ? 90 : 72;
	if (!grimmCanvas) grimmCanvas = document.createElement('canvas');
	grimmCanvas.width = grimmCanvas.height = size;
	const c = grimmCanvas.getContext('2d')!;
	c.imageSmoothingEnabled = false;
	c.translate(size / 2, size / 2);
	c.rotate(Math.atan2(b.fy, b.fx) + Math.PI / 2);
	const BLACK = palette.canvas0;
	const FUR = palette.canvas2;
	const BONE = palette.inkHi;
	const accent = b.rage ? mix(palette.danger, palette.torch, 0.5) : palette.danger;
	const stride = moving ? Math.sin(t * 12) * 3 : 0;
	const ell = (x: number, y: number, rx: number, ry: number, col: string) => {
		c.fillStyle = col;
		c.beginPath();
		c.ellipse(x, y, rx, ry, 0, 0, TAU);
		c.fill();
	};
	const tri = (pts: number[], col: string) => {
		c.fillStyle = col;
		c.beginPath();
		c.moveTo(pts[0], pts[1]);
		for (let i = 2; i < pts.length; i += 2) c.lineTo(pts[i], pts[i + 1]);
		c.fill();
	};

	const limb = (pts: number[], w: number, col: string) => {
		c.strokeStyle = col;
		c.lineWidth = w;
		c.lineCap = c.lineJoin = 'round';
		c.beginPath();
		c.moveTo(pts[0], pts[1]);
		for (let i = 2; i < pts.length; i += 2) c.lineTo(pts[i], pts[i + 1]);
		c.stroke();
	};
	const pen: Pen = { c, ell, tri, limb, t, moving, stride, BLACK, FUR, BONE, accent };
	const own = BODIES[b.card ?? ''];
	if (own) own(pen);
	else if (b.body === 'beast') {
		ell(-10, -6 + stride, 3, 5, BLACK);
		ell(10, -6 - stride, 3, 5, BLACK);
		ell(-9, 9 - stride, 3, 5, BLACK);
		ell(9, 9 + stride, 3, 5, BLACK);
		tri([-3, 16, 3, 16, 0, 24 + stride], BLACK);
		ell(0, 2, 10, 15, BLACK);
		ell(0, 3, 7, 11, FUR);
		for (const y of [-2, 4, 10]) tri([-2, y + 2, 2, y + 2, 0, y - 3], BONE);
		ell(0, -15, 7, 7, BLACK);
		tri([-6, -14, 6, -14, 0, -23], BONE);
		tri([-6, -16, -9, -22, -3, -18], BONE);
		tri([6, -16, 9, -22, 3, -18], BONE);
		c.fillStyle = accent;
		c.fillRect(-4, -18, 2, 1);
		c.fillRect(2, -18, 2, 1);
		c.fillRect(-1, -21, 2, 2);
	} else if (b.body === 'flyer') {
		const flap = Math.sin(t * (moving ? 9 : 5)) * 6;
		tri([-6, -4, -26 - flap, -2, -22 - flap, 10, -6, 8], BLACK);
		tri([6, -4, 26 + flap, -2, 22 + flap, 10, 6, 8], BLACK);
		tri([-8, 0, -20 - flap, 4, -8, 6], FUR);
		tri([8, 0, 20 + flap, 4, 8, 6], FUR);
		tri([-5, 12, 5, 12, 0, 24], BLACK);
		ell(0, 2, 7, 12, BLACK);
		ell(0, 3, 4, 8, FUR);
		ell(0, -12, 5, 6, BLACK);
		tri([-4, -13, 4, -13, 0, -22], BONE);
		c.fillStyle = accent;
		c.fillRect(-3, -14, 2, 1);
		c.fillRect(1, -14, 2, 1);
	} else {
		// giant
		const arm = moving ? Math.sin(t * 6) * 4 : Math.sin(t * 2) * 1;
		ell(-22, -8 + arm, 5, 14, BLACK);
		ell(22, -8 - arm, 5, 14, BLACK);
		tri([-22, -20 + arm, -24, -30 + arm, -19, -22 + arm], BONE);
		tri([22, -20 - arm, 24, -30 - arm, 19, -22 - arm], BONE);
		for (let i = 0; i < 3; i++) ell(0, 20 + i * 6 + stride * (i % 2), 6 - i, 4, BLACK);
		ell(0, 0, 19, 22, BLACK);
		ell(0, 2, 14, 17, FUR);
		for (const [x, y] of [
			[-8, -6],
			[8, -6],
			[-10, 6],
			[10, 6],
			[0, 12]
		])
			tri([x - 3, y + 2, x + 3, y + 2, x, y - 4], BONE);
		ell(0, -20, 9, 8, BLACK);
		tri([-8, -19, 8, -19, 0, -31], BONE);
		c.fillStyle = accent;
		for (const [x, y] of [
			[-5, -23],
			[3, -23],
			[-2, -26],
			[-7, -20],
			[5, -20]
		])
			c.fillRect(x, y, 2, 1);
	}
	MARKS[b.card ?? '']?.(pen);
	if (b.fl) {
		c.globalCompositeOperation = 'source-atop';
		c.fillStyle = alpha(palette.inkHi, 0.75);
		c.fillRect(-size, -size, size * 2, size * 2);
	}
	c.setTransform(1, 0, 0, 1, 0, 0);
	return grimmCanvas;
}

let outlineCanvas: HTMLCanvasElement | null = null;

/** The mound a burrowed Grimm leaves, seen from above. */
export function drawMound(c: CanvasRenderingContext2D, x: number, y: number, t: number): void {
	for (let i = 0; i < 6; i++) {
		const a = (i / 6) * TAU + t * 2;
		c.fillStyle = i % 2 ? palette.canvas4 : palette.canvas5;
		c.fillRect(Math.round(x + Math.cos(a) * 7) - 2, Math.round(y + Math.sin(a) * 4) - 2, 4, 3);
	}
}

/** A copy of the sprite tinted to col, stamped around it as an outline. */
export function outlined(g: HTMLCanvasElement, col: string): HTMLCanvasElement {
	if (!outlineCanvas) outlineCanvas = document.createElement('canvas');
	outlineCanvas.width = g.width;
	outlineCanvas.height = g.height;
	const o = outlineCanvas.getContext('2d')!;
	o.drawImage(g, 0, 0);
	o.globalCompositeOperation = 'source-in';
	o.fillStyle = col;
	o.fillRect(0, 0, g.width, g.height);
	return outlineCanvas;
}
