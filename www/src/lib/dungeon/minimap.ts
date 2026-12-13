// The dungeon's minimap: the floor's rooms under fog of war, drawn on the
// full-resolution overlay. The room the player is in is bright, cleared
// rooms are filled, merely seen ones are outlined, and special rooms show
// their icon once seen. The secret room is on the map only once found.

import type { MapRoom } from './types';

const CELL = 13; // one room square's edge
const PITCH = 17; // squares plus the gap between them
const FILLED = '#4a3a66';
const OUTLINE = '#3b2d55';
const HERE = '#c78bff';
const BACK = 'rgb(22 16 34 / 0.88)';

/** Draws the minimap with its top-right corner at (x, y) on a full-resolution canvas. */
export function drawMinimap(
	c: CanvasRenderingContext2D,
	map: MapRoom[],
	x: number,
	y: number
): void {
	if (map.length === 0) return;
	let minX = Infinity;
	let minY = Infinity;
	let maxX = -Infinity;
	for (const r of map) {
		minX = Math.min(minX, r.x);
		minY = Math.min(minY, r.y);
		maxX = Math.max(maxX, r.x);
	}
	const rows = Math.max(...map.map((r) => r.y)) - minY + 1;
	const w = (maxX - minX + 1) * PITCH - (PITCH - CELL);
	const h = rows * PITCH - (PITCH - CELL);

	// the panel behind the squares
	c.fillStyle = BACK;
	c.fillRect(x - w - 8, y - 4, w + 12, h + 8);
	c.strokeStyle = OUTLINE;
	c.lineWidth = 1;
	c.strokeRect(x - w - 8.5, y - 4.5, w + 13, h + 9);

	for (const r of map) {
		const bx = x - (maxX - r.x) * PITCH - CELL;
		const by = y + (r.y - minY) * PITCH;
		const here = r.s === 'here';
		c.fillStyle = BACK;
		c.fillRect(bx, by, CELL, CELL);
		if (r.s === 'cleared') {
			c.fillStyle = FILLED;
			c.fillRect(bx, by, CELL, CELL);
		}
		c.strokeStyle = here ? HERE : OUTLINE;
		c.lineWidth = here ? 2 : 1;
		c.strokeRect(bx + 0.5, by + 0.5, CELL - 1, CELL - 1);
		drawRole(c, r.r, bx + CELL / 2, by + CELL / 2);
		if (here) {
			c.fillStyle = '#fff';
			c.fillRect(bx + CELL / 2 - 1, by + CELL / 2 - 1, 2, 2);
		}
	}
}

/** A special room's icon, centred in its square. */
function drawRole(c: CanvasRenderingContext2D, role: string, cx: number, cy: number): void {
	switch (role) {
		case 'boss':
			c.fillStyle = '#e0434e';
			c.beginPath();
			c.arc(cx, cy, 3, 0, Math.PI * 2);
			c.fill();
			c.fillStyle = '#120c19';
			c.fillRect(cx - 2, cy - 1, 1, 1);
			c.fillRect(cx + 1, cy - 1, 1, 1);
			break;
		case 'treasure':
			c.fillStyle = '#f2c14e';
			c.fillRect(cx - 3, cy - 2, 6, 4);
			c.fillStyle = '#120c19';
			c.fillRect(cx - 0.5, cy - 2, 1, 4);
			break;
		case 'ambrosius':
			c.fillStyle = '#f0eaf8';
			c.beginPath();
			c.arc(cx, cy, 2.5, 0, Math.PI * 2);
			c.fill();
			break;
		case 'secret':
			c.fillStyle = '#a99cc2';
			c.font = 'bold 9px "Pixelify Sans", sans-serif';
			c.textAlign = 'center';
			c.fillText('?', cx, cy + 3);
			break;
	}
}
