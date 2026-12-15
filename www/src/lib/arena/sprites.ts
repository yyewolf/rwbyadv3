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

export type GrimmLook = { body: string; fx: number; fy: number; fl?: boolean; rage?: boolean };

let grimmCanvas: HTMLCanvasElement | null = null;

/** A Grimm drawn procedurally on a small canvas, facing its direction. */
export function drawGrimm(b: GrimmLook, t: number, moving: boolean): HTMLCanvasElement {
	const size = b.body === 'giant' ? 72 : 56;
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

	if (b.body === 'beast') {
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
	if (b.fl) {
		c.globalCompositeOperation = 'source-atop';
		c.fillStyle = alpha(palette.inkHi, 0.75);
		c.fillRect(-size, -size, size * 2, size * 2);
	}
	c.setTransform(1, 0, 0, 1, 0, 0);
	return grimmCanvas;
}

let outlineCanvas: HTMLCanvasElement | null = null;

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
