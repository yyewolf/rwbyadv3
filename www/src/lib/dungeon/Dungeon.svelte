<script lang="ts">
	import {
		palette,
		alpha,
		fonts,
		loadCanvasFonts,
		LienAmount,
		formatLienCompact
	} from '@rwby/design-core';
	import { onMount } from 'svelte';
	import type { ActivitySession } from '../activity/discord';
	import { ArenaNet } from '../arena/net';
	import { interpolateEntities, type Collide } from '../arena/predict';
	import { InputController } from '../arena/input';
	import { getCardIconUri } from '../card';
	import { LiveFight, hpFrac, norm } from '../arena/fight.svelte';
	import { Coach } from '../arena/coach.svelte';
	import CoachCard from '../arena/CoachCard.svelte';
	import CoachButton from '../arena/CoachButton.svelte';
	import { LOW, drawFx, drawTele } from '../arena/draw';
	import { drawGrimm, drawMound, outlined, TAU, charSprite } from '../arena/sprites';
	import { roomCollide, TILE, drawRoomLayer, drawPickup, ambrosiusAt } from './drawRoom';
	import { layScenery, type Scenery } from './scenery';
	import { drawMinimap } from './minimap';
	import { addTaken, boxLabel, endRows, isOfferId, pickupLabel, type EndRow } from './loot';
	import { load, loop, music, play, stopGroup, unlock } from '../sound';
	import SkillBar from '../arena/SkillBar.svelte';
	import MuteButton from '../sound/MuteButton.svelte';
	import type {
		DungeonEnd,
		DungeonMessage,
		DungeonSnapshot,
		DungeonWelcome,
		Loot,
		PickupSnap,
		RoomSnap
	} from './types';

	let {
		session,
		// dungeon-practice plays a fresh floor with nothing persisted; dungeon
		// reconnects to the player's real run through the server's state.
		mode = 'dungeon-practice',
		onLeave
	}: {
		session: ActivitySession;
		mode?: 'dungeon-practice' | 'dungeon';
		onLeave: () => void;
	} = $props();

	// ---------------------------------------------------------------- HUD
	// Read once at open: animations degrade per visit, not mid-run. The
	// crystal's glint is the only thing it turns off here.
	const reduced =
		typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

	let hud = $state({
		joined: false,
		locked: false,
		loot: { liens: 0, dust: 0, boxes: {} as Record<string, number> } as Loot,
		endTitle: '',
		endText: '',
		rows: [] as EndRow[]
	});
	let overlay = $state<{ title: string; body: string; back?: boolean } | null>({
		title: 'Entering the dungeon…',
		body: ''
	});
	// The run's end screen: the server's end message pins the banner and its
	// loot, and 4011 (the run is over) adds the Close button.
	let ended = $state(false);
	let runOver = $state(false);
	const coach = new Coach('dungeon');

	let boxEntries = $derived(Object.entries(hud.loot.boxes).filter(([, n]) => n > 0));

	// ---------------------------------------------------------------- game
	// World constants and the whole run state are plain values: only the
	// canvas reads them, at 60 fps, so they stay out of Svelte's reactivity.
	let viewEl: HTMLCanvasElement | null = null;
	let ctx: CanvasRenderingContext2D | null = null;
	let low: HTMLCanvasElement | null = null;
	let lctx: CanvasRenderingContext2D | null = null;
	let net: ArenaNet<DungeonMessage> | null = null;
	let raf = 0;

	// The room is one 15×9 grid of tiles, always shown whole.
	const ROOMS = 2; // the low canvas holds two rooms per axis, for the slide

	let W = 960;
	let H = 576;

	let snap: DungeonSnapshot | null = null;
	// Sound: rooms already announced, keyed by their map position, so a room
	// speaks on its first sight or first entry only.
	const announced = new Set<string>();
	let lastStep = 0;
	let curRoom: RoomSnap | null = null;
	// The room's role from the minimap: a dust mine veins its floor, and the
	// role rides along with the room that slides out.
	let curRole = '';
	let curScenery: Scenery | undefined;
	// The camera works in absolute coordinates: a room at floor position
	// (rx, ry) occupies [rx*960, …) × [ry*576, …), and the player's absolute
	// position is the room's origin plus their position inside it.
	let curOff = { x: 0, y: 0 };
	let prevRoom: {
		rows: string[];
		locked: boolean;
		spk: boolean;
		dust: boolean;
		scenery: Scenery | undefined;
		off: { x: number; y: number };
	} | null = null;
	let slide: { t: number; fromX: number; fromY: number } | null = null;
	let camSnap = true;

	const enemies = new Map<
		number,
		{
			x: number;
			y: number;
			tx: number;
			ty: number;
			fx: number;
			fy: number;
			r: number;
			body: string;
			st: string;
			fl: boolean;
			card: string;
			el: boolean;
			rage: boolean;
			hp: number;
			mhp: number;
		}
	>();
	// The loot the HUD shows: counted from the pickups that left the room's
	// pickup list (the server records the take itself).
	const loot: Loot = { liens: 0, dust: 0, boxes: {} };
	let lastPk = new Map<string, PickupSnap>();

	const fight = new LiveFight<DungeonSnapshot>(coach, {
		aimAtMouse,
		threats: () => [...enemies.values()].filter((e) => e.hp > 0 && e.st !== 'under')
	});
	const { pred, roster, fx, texts } = fight;

	let last = performance.now();

	// The Grimm Tab picked; none means the nearest one.
	let targetId: number | null = null;

	let scale = 1;
	let hudH = 0; // device pixels the HUD covers at the bottom
	let topH = 0; // device pixels Discord's bar covers at the top, on phones
	const HUD_PX = 150; // the HUD's height in CSS pixels
	const TOP_PX = 100; // Discord's bar over the Activity on phones, in CSS pixels
	let ox = 0;
	let oy = 0;
	let camX = 0;
	let camY = 0;
	let visW = 0;
	let visH = 0;

	function collideFn(): Collide {
		return roomCollide(curRoom?.rows ?? [], !!curRoom?.locked);
	}

	/** The standing Grimm, nearest first. */
	function byDistance(): [number, { x: number; y: number }][] {
		return [...enemies.entries()]
			.filter(([, e]) => e.hp > 0 && e.st !== 'under')
			.sort(
				([, a], [, b]) =>
					(a.x - pred.x) ** 2 + (a.y - pred.y) ** 2 - ((b.x - pred.x) ** 2 + (b.y - pred.y) ** 2)
			);
	}

	/** The Grimm the game aims at: the one Tab picked while it stands, else the nearest. */
	function target(): [number, { x: number; y: number }] | null {
		const picked = targetId !== null ? enemies.get(targetId) : undefined;
		if (picked && picked.hp > 0 && picked.st !== 'under') return [targetId!, picked];
		targetId = null;
		return byDistance()[0] ?? null;
	}

	function cycleTarget(): void {
		const list = byDistance();
		if (list.length === 0) return;
		const cur = target();
		const i = cur ? list.findIndex(([id]) => id === cur[0]) : -1;
		targetId = list[(i + 1) % list.length][0];
		coach.did('target');
		play('click');
	}

	function aimDir(): [number, number] {
		if (!fight.input) return [0, -1];
		if (fight.input.autoAim) {
			const t = target();
			if (t) return norm(t[1].x - pred.x, t[1].y - pred.y);
			return fight.facing;
		}
		return aimAtMouse();
	}

	function aimAtMouse(): [number, number] {
		if (!fight.input || !ctx) return [0, -1];
		const dpr = window.devicePixelRatio || 1;
		const wx = (fight.input.mouse.x * dpr - ox) / scale - curOff.x;
		const wy = (fight.input.mouse.y * dpr - oy) / scale - curOff.y;
		return norm(wx - pred.x, wy - pred.y);
	}

	// ---------------------------------------------------------------- messages
	function onMessage(m: DungeonMessage): void {
		if (m.t === 'welcome') {
			// A protocol this client does not speak: take the freshly built page.
			if (m.v !== 1) {
				location.reload();
				return;
			}
			net?.connected();
			fight.welcome(m);
			W = m.w;
			H = m.h;
			// the welcome's world wins: size the tile canvas for it
			if (low && (low.width !== (W * ROOMS) / LOW || low.height !== (H * ROOMS) / LOW)) {
				low.width = (W * ROOMS) / LOW;
				low.height = (H * ROOMS) / LOW;
			}
			ended = false;
			runOver = false;
			overlay = null;
			hud.joined = true;
			return;
		}
		if (m.t === 'roster') {
			fight.setRoster(m.roster);
			return;
		}
		if (m.t === 'end') {
			onEnd(m);
			return;
		}
		if (m.t !== 's') return;
		onSnapshot(m);
	}

	/** The room changed: remember the old room for the slide, reset the pickup
	 * tracking, and report whether the camera actually moved to a new room. */
	function onRoomChange(room: RoomSnap, map: DungeonSnapshot['map']): boolean {
		const here = map.find((r) => r.s === 'here');
		const off = here ? { x: here.x * W, y: here.y * H } : curOff;
		if (off.x === curOff.x && off.y === curOff.y) return false;
		if (curRoom) {
			// a room we were in exists: slide from the old camera position to
			// the new room over 0.25 s, the old room's tiles still drawn
			slide = { t: 0, fromX: camX, fromY: camY };
			// The doors swing for the whole slide.
			play('door');
			prevRoom = {
				rows: curRoom.rows,
				locked: curRoom.locked,
				spk: curRoom.spk,
				dust: curRole === 'dust',
				scenery: curScenery,
				off: { ...curOff }
			};
		} else {
			camSnap = true; // a fresh connection lands without a slide
		}
		curOff = off;
		lastPk = new Map();
		// The special rooms announce themselves: the boss with the long
		// growl on every entry, the treasure and Ambrosius rooms with
		// their own sound on the first entry only.
		if (here) {
			const key = `${here.x},${here.y}`;
			if (here.r === 'boss') play('boss-enter');
			else if (!announced.has(key)) {
				announced.add(key);
				if (here.r === 'treasure') play('latch');
				else if (here.r === 'ambrosius') play('ambrosius');
			}
		}
		return true;
	}

	function onSnapshot(m: DungeonSnapshot): void {
		snap = m;
		fight.snap = m;
		const roomChanged = onRoomChange(m.room, m.map);
		curRoom = m.room;
		// The room's role drives its drawing; read it before anything that
		// relies on the fresh room.
		curRole = m.map.find((r) => r.s === 'here')?.r ?? '';
		// a mine is dressed as one, every other room picks its own scenery
		curScenery = layScenery(
			m.room.rows,
			curOff.x / W,
			curOff.y / H,
			curRole === 'dust' ? 'mine' : undefined
		);
		hud.locked = m.room.locked;
		// The secret room joins the minimap only once its cracked wall is
		// open: the first sight of it is the doors creaking.
		for (const r of m.map) {
			if (r.r !== 'secret') continue;
			const key = `${r.x},${r.y}`;
			if (announced.has(key)) continue;
			announced.add(key);
			play('creak');
		}

		fight.players(m.p);

		const seenE = new Set<number>();
		for (const e of m.en) {
			seenE.add(e.id);
			const existing = enemies.get(e.id);
			if (existing) {
				existing.tx = e.x;
				existing.ty = e.y;
				existing.fx = e.fx;
				existing.fy = e.fy;
				existing.r = e.r;
				existing.body = e.body;
				existing.st = e.st;
				existing.fl = !!e.fl;
				existing.rage = !!e.rage;
				existing.hp = e.hp;
				existing.mhp = e.mhp;
			} else {
				enemies.set(e.id, {
					x: e.x,
					y: e.y,
					tx: e.x,
					ty: e.y,
					fx: e.fx,
					fy: e.fy,
					r: e.r,
					body: e.body,
					st: e.st,
					fl: !!e.fl,
					card: e.card,
					el: !!e.el,
					rage: !!e.rage,
					hp: e.hp,
					mhp: e.mhp
				});
			}
		}
		// A Grimm that left the list died: a growl pitched down as it dissolves.
		// A room change swaps the whole roster, so those departures stay silent.
		for (const id of [...enemies.keys()]) {
			if (seenE.has(id)) continue;
			enemies.delete(id);
			if (!roomChanged) play('grimm-death');
		}

		fight.happenings(m);
		updateLoot(m.pk);
		updateHud();
	}

	/** The pickups that left the list were taken; a room change resets the list instead. */
	function updateLoot(pk: PickupSnap[] | undefined): void {
		// The pickups that left the list were taken; a room change resets the
		// list instead, so the old room's loot is never counted twice.
		const cur = new Map((pk ?? []).map((p) => [p.id, p]));
		for (const [id, p] of lastPk) {
			if (cur.has(id)) continue;
			addTaken(loot, p);
			// Liens chime; boxes and the crystal rattle.
			play(p.k === 'liens' ? 'coins' : 'chips');
		}
		hud.loot = { liens: loot.liens, dust: loot.dust, boxes: { ...loot.boxes } };
		lastPk = cur;
	}

	function onEnd(m: DungeonEnd): void {
		ended = true;
		play(m.won ? 'victory' : 'defeat');
		hud.endTitle = m.won ? 'The run is won!' : 'Knocked out.';
		hud.endText = m.won
			? 'The boss room is cleared. Loot has been kept.'
			: 'The run ends here. Half of the loot was kept.';
		hud.rows = endRows(m);
	}

	function updateHud(): void {
		if (!snap) return;
		fight.updateHud();
		if (ended) return; // the server's end message owns the banner from here on
		if (snap.ph === 'fight') {
			hud.endTitle = '';
			hud.endText = '';
			hud.rows = [];
		} else {
			hud.endTitle = snap.ph === 'won' ? 'The run is won!' : 'Knocked out.';
			hud.endText = snap.ph === 'won' ? 'The boss is down.' : 'The run ends here.';
			hud.rows = [];
		}
	}

	/** Leave for good: inside Discord the Activity closes, in a dev browser back to the lobby. */
	function close(): void {
		if (session.sdk) session.sdk.close(1000, 'the run is over');
		else onLeave();
	}

	// ---------------------------------------------------------------- loop
	function resize(): void {
		if (!ctx || !low) return;
		const dpr = window.devicePixelRatio || 1;
		const view = ctx.canvas;
		view.width = Math.floor(window.innerWidth * dpr);
		view.height = Math.floor(window.innerHeight * dpr);
		// The whole room is always on screen, above the HUD: a room is one
		// fight, and every Grimm and telegraph in it matters.
		hudH = HUD_PX * dpr;
		topH = matchMedia('(max-height: 520px), (pointer: coarse)').matches ? TOP_PX * dpr : 0;
		scale = Math.min(view.width / W, (view.height - hudH - topH) / H);
		// A phone held upright would shrink the room to a strip: show
		// about 60% of its width instead, and follow the player.
		if (view.width < view.height) scale = Math.max(scale, view.width / (W * 0.6));
		visW = view.width / scale;
		visH = view.height / scale;
	}

	function updateCamera(dt: number): void {
		// Each axis the room fits on is centred in the space above the
		// HUD; an axis it overflows follows the player, within the room.
		const px = curOff.x + (pred.ready ? pred.x : W / 2);
		const py = curOff.y + (pred.ready ? pred.y : H / 2);
		const availH = visH - (hudH + topH) / scale;
		const top = topH / scale;
		const tx =
			visW >= W
				? curOff.x - (visW - W) / 2
				: Math.max(curOff.x, Math.min(curOff.x + W - visW, px - visW / 2));
		const ty =
			(availH >= H
				? curOff.y - (availH - H) / 2
				: Math.max(curOff.y, Math.min(curOff.y + H - availH, py - availH / 2))) - top;
		if (slide) {
			// the room change pans the camera across both rooms in 0.25 s
			slide.t += dt;
			const p = Math.min(1, slide.t / 0.25);
			const e = 1 - (1 - p) * (1 - p);
			camX = slide.fromX + (tx - slide.fromX) * e;
			camY = slide.fromY + (ty - slide.fromY) * e;
			if (p >= 1) {
				slide = null;
				prevRoom = null;
			}
		} else if (camSnap) {
			camX = tx;
			camY = ty;
			camSnap = false;
		} else {
			const k = Math.min(1, dt * 8);
			camX += (tx - camX) * k;
			camY += (ty - camY) * k;
		}
		ox = -camX * scale;
		oy = -camY * scale;
	}

	function frame(t: number): void {
		const dt = Math.min(0.05, (t - last) / 1000);
		last = t;
		fight.now = t / 1000;
		if (net?.open && snap && fight.input) {
			fight.attackAnim -= dt;
			const me = fight.myState();
			const px = pred.x;
			const py = pred.y;
			pred.step(dt, me, fight.input.moveDir(), fight.speed, collideFn());
			fight.sendInput();
			// Footsteps while the player actually walks, one at most every
			// 320 ms: pushing a wall or lying down stays silent.
			if (
				!me?.dn &&
				Math.abs(pred.x - px) + Math.abs(pred.y - py) > 0.05 &&
				fight.now - lastStep >= 0.32
			) {
				lastStep = fight.now;
				play('step');
			}
		}
		if (ctx && low && lctx) {
			render(dt);
		}
		raf = requestAnimationFrame(frame);
	}

	/** The low canvas covers two rooms per axis, anchored so the current room and the one being slid from both fit. */
	function lowOrigin(): { x: number; y: number } {
		if (prevRoom) {
			return { x: Math.min(curOff.x, prevRoom.off.x), y: Math.min(curOff.y, prevRoom.off.y) };
		}
		return { x: curOff.x - W, y: curOff.y - H };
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

	function render(dt: number): void {
		if (!ctx || !low || !lctx) return;
		updateCamera(dt);
		const origin = lowOrigin();

		const c = lctx;
		c.setTransform(1, 0, 0, 1, 0, 0);
		c.imageSmoothingEnabled = false;
		c.fillStyle = palette.canvas0;
		c.fillRect(0, 0, low.width, low.height);

		// the dust flag rides with the room: a mine veins its floor
		const isDustRoom = curRole === 'dust';

		// the rooms' tiles, the old one still on screen while the camera slides
		if (curRoom) {
			drawRoomLayer(c, curRoom.rows, {
				locked: curRoom.locked,
				spk: curRoom.spk,
				t: fight.now,
				dust: isDustRoom,
				scenery: curScenery,
				still: reduced,
				ox: (curOff.x - origin.x) / LOW,
				oy: (curOff.y - origin.y) / LOW
			});
		}
		if (prevRoom) {
			drawRoomLayer(c, prevRoom.rows, {
				locked: prevRoom.locked,
				spk: prevRoom.spk,
				t: fight.now,
				dust: prevRoom.dust,
				scenery: prevRoom.scenery,
				still: reduced,
				ox: (prevRoom.off.x - origin.x) / LOW,
				oy: (prevRoom.off.y - origin.y) / LOW
			});
		}

		// the pickups still lying in the current room; the crystal's glint
		// stops under reduced motion
		for (const pk of lastPk.values()) {
			drawPickup(
				c,
				pk.id,
				pk.k,
				(curOff.x + pk.x - origin.x) / LOW,
				(curOff.y + pk.y - origin.y) / LOW,
				reduced ? 0 : fight.now
			);
		}

		// telegraphs live in the current room's coordinates: shift into them
		c.save();
		c.translate((curOff.x - origin.x) / LOW, (curOff.y - origin.y) / LOW);
		if (snap) for (const t of snap.tg ?? []) drawTele(c, t, fight.now);
		c.restore();

		// Grimm, smoothed towards their snapshots
		for (const e of enemies.values()) {
			const k = 1 - Math.exp(-dt * 14);
			e.x += (e.tx - e.x) * k;
			e.y += (e.ty - e.y) * k;
		}
		const list = [...enemies.entries()].sort((a, b) => a[1].y - b[1].y);
		for (const [, e] of list) {
			const x = (curOff.x + e.x - origin.x) / LOW;
			const y = (curOff.y + e.y - origin.y) / LOW;
			if (e.st === 'under') {
				drawMound(c, x, y, reduced ? 0 : fight.now);
				continue;
			}
			const moving = e.st === 'idle' || e.st === 'charge';
			const g = drawGrimm(
				{ body: e.body, card: e.card, fx: e.fx, fy: e.fy, fl: e.fl, rage: e.rage },
				fight.now,
				moving
			);
			c.fillStyle = alpha(palette.teamBlack, 0.4);
			c.beginPath();
			c.ellipse(x, y + 4, e.r / LOW + 2, (e.r / LOW) * 0.6, 0, 0, TAU);
			c.fill();
			if (e.st === 'wind') {
				c.fillStyle = alpha(palette.danger, 0.25 + 0.15 * Math.sin(fight.now * 20));
				c.beginPath();
				c.arc(x, y, e.r / LOW + 4, 0, TAU);
				c.fill();
			}
			// a staggered Grimm sways where it stands
			const sway = e.st === 'reel' && !reduced ? Math.sin(fight.now * 30) * 2 : 0;
			// an elite is drawn as much bigger as its body is (eliteSize)
			const size = Math.round(g.width * (e.el ? 1.2 : 1));
			const gx = Math.round(x - size / 2 + sway);
			const gy = Math.round(y - size / 2);
			const rim = outlined(
				g,
				e.rage ? palette.danger : e.el ? palette.teamYellow : palette.canvas6
			);
			for (const [dx, dy] of [
				[1, 0],
				[-1, 0],
				[0, 1],
				[0, -1]
			])
				c.drawImage(rim, gx + dx, gy + dy, size, size);
			c.drawImage(g, gx, gy, size, size);
		}

		// projectiles: the Grimm's shots red, the player's gold
		if (snap) {
			for (const pr of snap.pr ?? []) {
				const x = (curOff.x + pr[0] - origin.x) / LOW;
				const y = (curOff.y + pr[1] - origin.y) / LOW;
				const hostile = pr[3] > 0;
				const size = (pr[4] ?? 0) / LOW;
				if (size > 0) {
					// a thrown rock, its red rim the part that hurts
					c.fillStyle = palette.danger;
					c.beginPath();
					c.arc(x, y, size, 0, TAU);
					c.fill();
					c.fillStyle = palette.canvas5;
					c.beginPath();
					c.arc(x, y, size - 2, 0, TAU);
					c.fill();
					continue;
				}
				c.fillStyle = hostile ? palette.danger : palette.torchBright;
				c.fillRect(x - 1, y - 1, 3, 3);
				c.fillStyle = hostile ? alpha(palette.danger, 0.4) : alpha(palette.torchBright, 0.4);
				c.fillRect(x - 2, y - 2, 5, 5);
			}
		}

		// players, sorted by y so lower ones overlap upper ones
		const players = interpolateEntities(fight.ents, fight.meId, pred, dt);
		for (const [id, e] of players) {
			const sp = e.s;
			const r = roster.get(id);
			if (!sp || !r) continue;
			const isMe = id === fight.meId;
			const [ffx, ffy] = isMe ? fight.facing : [sp.fx, sp.fy];
			const { v, flip } = viewOf(ffx, ffy);
			const moving = isMe ? fight.moving : !!sp.mv;
			if (moving) e.walk += dt * 9;
			let frame = moving ? [0, 1, 2, 3][Math.floor(e.walk) % 4] : 0;
			if ((isMe && fight.attackAnim > 0) || (!isMe && sp.a === 'attack')) frame = 4;
			const spr = charSprite(r.body, r.pal, v, frame);
			const x = Math.round((curOff.x + e.x - origin.x) / LOW);
			const y = Math.round((curOff.y + e.y - origin.y) / LOW);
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
				if (sp.rl || (isMe && pred.motion)) c.globalAlpha = 0.55;
				const bob = frame === 1 || frame === 3 ? -1 : 0;
				c.translate(x, y + bob);
				if (flip) c.scale(-1, 1);
				c.drawImage(spr, -6, -15);
			}
			c.restore();
		}
		// the effects live in the current room's coordinates too
		c.save();
		c.translate((curOff.x - origin.x) / LOW, (curOff.y - origin.y) / LOW);
		drawFx(c, fx, dt);
		c.restore();

		// upscale: the camera's window of the low canvas, onto the screen
		const ctx2 = ctx;
		ctx2.setTransform(1, 0, 0, 1, 0, 0);
		ctx2.fillStyle = palette.canvas0;
		ctx2.fillRect(0, 0, ctx2.canvas.width, ctx2.canvas.height);
		ctx2.imageSmoothingEnabled = false;
		const sx = Math.max(0, (camX - origin.x) / LOW);
		const sy = Math.max(0, (camY - origin.y) / LOW);
		const sw = visW / LOW;
		const sh = visH / LOW;
		let shx = 0;
		let shy = 0;
		if (fight.shake > 0) {
			fight.shake -= dt;
			shx = (Math.random() - 0.5) * 10 * fight.shake * 4;
			shy = (Math.random() - 0.5) * 10 * fight.shake * 4;
		}
		ctx2.drawImage(low, sx, sy, sw, sh, shx, shy, sw * LOW * scale, sh * LOW * scale);

		// full-res overlay: names, mini bars, numbers, the minimap
		const dpr = window.devicePixelRatio || 1;
		ctx2.textAlign = 'center';
		ctx2.font = `600 ${Math.round(11 * dpr)}px ${fonts.display}`;
		for (const [id, e] of players) {
			const sp = e.s;
			const r = roster.get(id);
			if (!sp || !r) continue;
			const X = ox + (curOff.x + e.x) * scale;
			const Y = oy + (curOff.y + e.y - 36) * scale;
			ctx2.fillStyle = alpha(palette.teamBlack, 0.67);
			ctx2.fillText(r.name, X + 1, Y + 1);
			ctx2.fillStyle = id === fight.meId ? palette.torchBright : palette.inkHi;
			ctx2.fillText(r.name, X, Y);
			if (id !== fight.meId) {
				const w = 28 * scale;
				const h = 3 * scale;
				ctx2.fillStyle = palette.teamBlack;
				ctx2.fillRect(X - w / 2 - 1, Y + 3, w + 2, h + 2);
				ctx2.fillStyle = palette.danger;
				ctx2.fillRect(X - w / 2, Y + 4, w * (sp.hp / sp.mhp), h);
			}
		}
		// every Grimm carries its health bar
		for (const [, e] of list) {
			if (e.hp <= 0 || e.mhp <= 0 || e.st === 'under') continue;
			const X = ox + (curOff.x + e.x) * scale;
			const Y = oy + (curOff.y + e.y - e.r - 14) * scale;
			const w = 34 * scale;
			const h = 4 * scale;
			ctx2.fillStyle = palette.teamBlack;
			ctx2.fillRect(X - w / 2 - 1, Y - 1, w + 2, h + 2);
			ctx2.fillStyle = e.el ? palette.teamYellow : palette.danger;
			ctx2.fillRect(X - w / 2, Y, w * (e.hp / e.mhp), h);
		}
		for (let i = texts.length - 1; i >= 0; i--) {
			const t2 = texts[i];
			t2.t += dt;
			if (t2.t >= t2.d) {
				texts.splice(i, 1);
				continue;
			}
			const p = t2.t / t2.d;
			const X = ox + (curOff.x + t2.x + t2.vx * p) * scale;
			const Y = oy + (curOff.y + t2.y - 30 * p) * scale;
			ctx2.globalAlpha = 1 - p * p;
			ctx2.font = `700 ${Math.round(t2.size * dpr * (p < 0.12 ? 1.3 : 1))}px ${fonts.display}`;
			ctx2.fillStyle = palette.teamBlack;
			ctx2.fillText(String(t2.n), X + 2, Y + 2);
			ctx2.fillStyle = t2.col;
			ctx2.fillText(String(t2.n), X, Y);
			ctx2.globalAlpha = 1;
		}
		// the floating signs over labeled pickups: Ambrosius's wares and the
		// mine's crystal
		const signs = [...lastPk.values()]
			.map((pk) => ({ pk, text: pickupLabel(pk) }))
			.filter((s): s is { pk: PickupSnap; text: string } => s.text !== null);
		if (signs.length > 0 && curRoom) {
			ctx2.font = `700 ${Math.round(11 * dpr)}px ${fonts.display}`;
			for (const s of signs) {
				const X = ox + (curOff.x + s.pk.x) * scale;
				const Y = oy + (curOff.y + s.pk.y - 40) * scale;
				shopTag(ctx2, s.text, X, Y, dpr);
			}
			const offers = signs.filter((s) => isOfferId(s.pk.id));
			const at = ambrosiusAt(curRoom.rows);
			if (offers.length > 0 && at) {
				const X = ox + (curOff.x + at.x) * scale;
				const Y = oy + (curOff.y + at.y - 128) * scale;
				ctx2.font = `700 ${Math.round(13 * dpr)}px ${fonts.display}`;
				shopTag(ctx2, `Choose 1 of ${offers.length}`, X, Y, dpr, true);
				ctx2.font = `600 ${Math.round(10 * dpr)}px ${fonts.display}`;
				ctx2.fillStyle = alpha(palette.teamBlack, 0.8);
				ctx2.fillText('the others vanish', X + 1, Y + 16 * dpr + 1);
				ctx2.fillStyle = palette.ink;
				ctx2.fillText('the others vanish', X, Y + 16 * dpr);
			}
		}
		// the target arrow: which Grimm the keys and thumbs aim at
		if (fight.input?.autoAim && snap?.ph === 'fight') {
			const t = target();
			if (t) {
				const e = enemies.get(t[0])!;
				const X = ox + (curOff.x + e.x) * scale;
				const Y = oy + (curOff.y + e.y - e.r - 20) * scale + Math.sin(fight.now * 6) * 3 * dpr;
				const s = 7 * dpr;
				ctx2.beginPath();
				ctx2.moveTo(X - s, Y - s * 1.3);
				ctx2.lineTo(X + s, Y - s * 1.3);
				ctx2.lineTo(X, Y);
				ctx2.closePath();
				ctx2.lineWidth = 2 * dpr;
				ctx2.strokeStyle = palette.teamBlack;
				ctx2.stroke();
				ctx2.fillStyle = targetId !== null ? palette.teamYellow : palette.torchBright;
				ctx2.fill();
			}
		}
		if (snap) drawMinimap(ctx2, snap.map, ctx2.canvas.width - 12, 12 + topH);
		// joystick
		const joy = fight.input?.joy;
		if (joy && joy.id !== null) {
			ctx2.strokeStyle = alpha(palette.inkHi, 0.35);
			ctx2.lineWidth = 3 * dpr;
			ctx2.beginPath();
			ctx2.arc(joy.ox * dpr, joy.oy * dpr, 45 * dpr, 0, TAU);
			ctx2.stroke();
			ctx2.fillStyle = alpha(palette.inkHi, 0.35);
			const dx = joy.x - joy.ox;
			const dy = joy.y - joy.oy;
			const l = Math.min(45, Math.hypot(dx, dy)) / (Math.hypot(dx, dy) || 1);
			ctx2.beginPath();
			ctx2.arc((joy.ox + dx * l) * dpr, (joy.oy + dy * l) * dpr, 18 * dpr, 0, TAU);
			ctx2.fill();
		}
	}

	function viewOf(fx2: number, fy2: number): { v: 'side' | 'down' | 'up'; flip: boolean } {
		if (Math.abs(fx2) > Math.abs(fy2)) return { v: 'side', flip: fx2 < 0 };
		return { v: fy2 > 0 ? 'down' : 'up', flip: false };
	}

	onMount(() => {
		void load('combat', 'ui');
		void load('dungeon');
		// The torches burn for the whole visit: the loop waits for a gesture
		// and for its file to decode, then fades in.
		loop('fire-loop');
		// The dungeon's theme eases in as a bed under the ambience, once the
		// context is awake, and fades out on the way out.
		void load('music');
		music('dungeon-music', true);
		// Browsers only let a page make sound after a gesture.
		const wake = () => unlock();
		window.addEventListener('pointerdown', wake);
		window.addEventListener('keydown', wake);
		void loadCanvasFonts();
		if (!viewEl) return;
		ctx = viewEl.getContext('2d');
		low = document.createElement('canvas');
		low.width = (W * ROOMS) / LOW;
		low.height = (H * ROOMS) / LOW;
		lctx = low.getContext('2d');
		resize();
		fight.input = new InputController(viewEl, {
			connected: () => !!net?.open,
			aimDir,
			roll: () => fight.roll(),
			semblance: () => fight.semblance(),
			useSkill: (i, aim) => fight.useSkill(i, aim),
			cycleTarget
		});
		net = new ArenaNet<DungeonMessage>({
			session: session.session,
			params: { mode },
			onMessage,
			onClose: (reason) => {
				if (reason.kind === 'retry') {
					overlay = {
						title: 'Reconnecting…',
						body: 'The run is still there; putting you back in.'
					};
				} else if (reason.kind === 'replaced') {
					overlay = {
						title: 'You opened the dungeon elsewhere',
						body: 'This window left the run.'
					};
				} else if (reason.kind === 'noCard') {
					overlay = {
						title: 'No card selected',
						body: 'Select a card with /select, then reopen this Activity.'
					};
				} else if (reason.kind === 'badSession') {
					overlay = { title: 'Could not sign in', body: 'Reopen the Activity to log in again.' };
				} else if (reason.kind === 'noRun') {
					overlay = {
						title: 'You have no dungeon run.',
						body: 'Use /dungeons in Discord to start one.',
						back: true
					};
				} else if (reason.kind === 'runOver') {
					// The end screen stays up; Close ends the Activity. Before the
					// run was even joined, the same Close shows on an overlay.
					if (hud.joined && hud.endTitle) {
						runOver = true;
					} else {
						overlay = { title: 'The run is over.', body: '', back: true };
					}
				}
			}
		});
		fight.net = net;
		last = performance.now();
		fight.now = last / 1000;
		raf = requestAnimationFrame(frame);
		return () => {
			window.removeEventListener('pointerdown', wake);
			window.removeEventListener('keydown', wake);
			cancelAnimationFrame(raf);
			// Leaving mid-sound stops everything this view started, the
			// fire loop with a longer fade, the theme longer still.
			music('dungeon-music', false);
			stopGroup('dungeon', 400);
			stopGroup('combat');
			net?.stop();
			net = null;
			fight.net = null;
			fight.input?.destroy();
			fight.input = null;
			ctx = null;
			lctx = null;
			low = null;
		};
	});
</script>

<canvas bind:this={viewEl} class="view" aria-label="dungeon"></canvas>

<svelte:window onresize={() => resize()} />

{#if hud.joined}
	<div class="hud">
		<div class="loot">
			<span class="liens">{formatLienCompact(hud.loot.liens)}</span>
			{#if hud.loot.dust > 0}
				<span class="dust">✨ {hud.loot.dust}</span>
			{/if}
			{#each boxEntries as [kind, n] (kind)}
				<span class="box">×{n} {boxLabel(kind)}</span>
			{/each}
			<span class="sound"><CoachButton {coach} /><MuteButton /></span>
		</div>

		{#if hud.locked && !hud.endTitle}
			<div class="lockedmsg">Doors sealed. Clear the room.</div>
		{/if}

		<div class="party">
			{#each fight.party as m (m.id)}
				<div class="m" class:self={m.me} class:down={m.down}>
					<img class="ra-cutout" src={getCardIconUri(m.card)} alt="" />
					<div><span class="dl">{m.dl}</span>{m.name}</div>
					<div class="bar"><i style:transform={`scaleX(${hpFrac(m.hp, m.mhp)})`}></i></div>
				</div>
			{/each}
		</div>

		{#if !hud.endTitle}
			<CoachCard {coach} />
		{/if}

		{#if fight.me && fight.me.dn}
			<div class="downmsg">Knocked out…</div>
		{/if}

		{#if hud.endTitle}
			<div class="banner">
				<h2>{hud.endTitle}</h2>
				<div>{hud.endText}</div>
				{#if hud.rows.length > 0}
					<table>
						<tbody>
							{#each hud.rows as row, i (i)}
								<tr>
									<td class:dust={row.dust}>{row.label}</td>
									<td class="liens" class:dust={row.dust && row.n !== null}>
										{#if row.n !== null}
											{#if row.liens}
												<LienAmount amount={row.n} />
											{:else if row.dust}
												✨ {row.n}
											{:else}
												{row.n}
											{/if}
										{/if}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				{/if}
				{#if runOver}
					<button type="button" class="back" onclick={close}>Close</button>
				{/if}
			</div>
		{/if}

		<div class="me">
			<div class="bars">
				<div class="lbl">
					<span>Aura</span><span>{fight.me ? `${fight.me.au} / ${fight.me.mau}` : ''}</span>
				</div>
				<div class="bar aura">
					<i style:transform={`scaleX(${fight.me ? hpFrac(fight.me.au, fight.me.mau) : 0})`}></i>
				</div>
				<div class="lbl">
					<span>Health</span><span>{fight.me ? `${fight.me.hp} / ${fight.me.mhp}` : ''}</span>
				</div>
				<div class="bar hp">
					<i style:transform={`scaleX(${fight.me ? hpFrac(fight.me.hp, fight.me.mhp) : 0})`}></i>
				</div>
			</div>
			<SkillBar
				skills={fight.skills}
				cds={fight.me?.cds ?? []}
				rcd={fight.me?.rcd ?? 0}
				rollCd={fight.rollCd}
				ch={fight.me?.ch ?? 0}
				semFull={fight.semFull}
				onSkill={(i) => fight.useSkill(i, aimDir())}
				onRoll={() => fight.roll()}
				onSemblance={() => fight.semblance()}
			/>
		</div>
	</div>
{/if}

{#if overlay}
	<div class="overlay">
		<div class="box">
			<h2>{overlay.title}</h2>
			{#if overlay.body}<p>{overlay.body}</p>{/if}
			{#if overlay.back}
				<button type="button" class="back" onclick={close}>Close</button>
			{/if}
		</div>
	</div>
{/if}

<style>
	canvas.view {
		position: fixed;
		inset: 0;
		width: 100%;
		height: 100%;
		image-rendering: pixelated;
		cursor: crosshair;
	}

	.overlay {
		position: fixed;
		inset: 0;
		z-index: 20;
		display: grid;
		place-items: center;
		padding: 16px;
	}

	.overlay .box {
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
		max-width: 420px;
	}

	.overlay h2 {
		margin: 0 0 6px;
		font-size: 30px;
	}

	.overlay p {
		margin: 0;
		color: var(--ra-ink-lo);
		line-height: 1.5;
	}

	/* HUD */
	.hud {
		position: fixed;
		inset: 0;
		pointer-events: none;
		z-index: 5;
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-display);
	}
	.loot {
		position: absolute;
		top: 10px;
		left: 50%;
		transform: translateX(-50%);
		display: flex;
		gap: 12px;
		font-size: 18px;
		font-weight: 700;
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	.loot .liens {
		color: var(--ra-team-yellow);
	}
	.loot .dust {
		color: var(--ra-dust);
	}
	.loot .box {
		color: var(--ra-ink);
		font-size: 14px;
		align-self: center;
	}
	.loot .sound {
		align-self: center;
		display: flex;
		gap: 6px;
		pointer-events: auto;
	}
	.lockedmsg {
		position: absolute;
		top: 42px;
		left: 50%;
		transform: translateX(-50%);
		font-size: 14px;
		color: var(--ra-danger-bright);
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	.party {
		position: absolute;
		top: 10px;
		left: 10px;
		display: flex;
		flex-direction: column;
		gap: 6px;
		width: 180px;
	}
	.party .m {
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		padding: 4px 6px;
		display: grid;
		grid-template-columns: 26px 1fr;
		gap: 2px 6px;
		align-items: center;
		font-size: 12px;
	}
	.party .m img {
		width: 26px;
		height: 26px;
		border-radius: 50%;
		grid-row: span 2;
		object-fit: cover;
	}
	.party .m .bar {
		height: 6px;
		border-width: 1px;
	}
	.party .m.down {
		opacity: 0.5;
	}
	.party .m.self {
		border-color: var(--ra-torch);
	}
	.party .m .dl {
		color: var(--ra-ink-lo);
		font-size: 10px;
		float: right;
	}
	.me {
		position: absolute;
		bottom: 12px;
		left: 50%;
		transform: translateX(-50%);
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		/* only the skill buttons take the pointer */
		pointer-events: none;
	}
	.me .bars {
		width: min(420px, 90vw);
		display: grid;
		gap: 3px;
	}
	.me .bars .bar {
		height: 14px;
		background: var(--ra-canvas-1);
		border: 2px solid var(--ra-team-black);
		border-radius: 4px;
		overflow: hidden;
		position: relative;
	}
	.me .bars .bar > i {
		position: absolute;
		inset: 0;
		transform-origin: left;
		background: var(--ra-danger);
		transition: transform 0.12s linear;
	}
	.me .bars .bar.aura > i {
		background: linear-gradient(var(--ra-torch-bright), var(--ra-torch));
	}
	.me .bars .bar.hp > i {
		background: linear-gradient(var(--ra-danger-bright), var(--ra-danger-dim));
	}
	.me .bars .lbl {
		font-size: 11px;
		color: var(--ra-ink-lo);
		display: flex;
		justify-content: space-between;
	}
	.banner {
		position: absolute;
		top: 34%;
		left: 50%;
		transform: translate(-50%, -50%);
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
	}
	.banner h2 {
		margin: 0 0 6px;
		font-size: 34px;
	}
	.banner table {
		margin: 8px auto 0;
		border-collapse: collapse;
		font-size: 14px;
	}
	.banner td {
		padding: 2px 10px;
		text-align: left;
	}
	.banner td.liens {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	.banner td.dust {
		color: var(--ra-dust-bright);
	}
	.back {
		margin-top: 12px;
		font: inherit;
		font-size: 15px;
		padding: 8px 22px;
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-1);
		color: var(--ra-ink-hi);
		cursor: pointer;
		pointer-events: auto;
	}
	.back:hover {
		border-color: var(--ra-torch);
	}
	.downmsg {
		position: absolute;
		top: 58%;
		left: 50%;
		transform: translateX(-50%);
		font-size: 22px;
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	/* Phones and short screens: thumbs on the bottom corners. The joystick
	   takes the left, so the skills sit bottom-right in a grid. */
	@media (max-height: 520px), (pointer: coarse) {
		/* Discord's own bar lies over the top of the Activity on phones;
		   TOP_PX keeps the room clear of it too */
		.hud {
			--hud-top: max(100px, calc(env(safe-area-inset-top) + 8px));
		}
		.party {
			width: 118px;
			gap: 3px;
			top: calc(var(--hud-top) + 42px);
			left: max(6px, env(safe-area-inset-left));
		}
		.party .m {
			font-size: 10px;
			grid-template-columns: 18px 1fr;
			padding: 2px 4px;
		}
		.party .m img {
			width: 18px;
			height: 18px;
		}
		.loot {
			font-size: 14px;
			top: var(--hud-top);
		}
		.loot .box {
			font-size: 11px;
		}
		.lockedmsg {
			top: calc(var(--hud-top) + 26px);
			font-size: 11px;
		}
		/* The skills own the bottom-right corner; aura and health move up
		   to the top-left, above the party, out from under the thumbs. */
		.me {
			left: auto;
			right: max(8px, env(safe-area-inset-right));
			bottom: max(8px, env(safe-area-inset-bottom));
			transform: none;
			align-items: flex-end;
		}
		.me .bars {
			position: fixed;
			top: var(--hud-top);
			left: max(6px, env(safe-area-inset-left));
			width: min(150px, 26vw);
			gap: 1px;
		}
		.me .bars .lbl {
			font-size: 9px;
		}
		.me .bars .bar {
			height: 6px;
			border-width: 1px;
		}
		.banner {
			top: 40%;
			padding: 8px 14px;
		}
		.banner h2 {
			font-size: 24px;
		}
	}
</style>
