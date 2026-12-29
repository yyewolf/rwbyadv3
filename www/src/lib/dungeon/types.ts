// The dungeon run's wire protocol, as run_snapshot.go sends it. The player,
// telegraph and event shapes are the arena's, so they are reused from there;
// only the welcome, the room, the minimap and the end message are new.

import type { Event, PlayerSnap, RosterEntry, Shot, Skill, Telegraph } from '../arena/net';
import type { Travel } from '../arena/predict';

export type DungeonWelcome = {
	t: 'welcome';
	v: number;
	mode: 'dungeon';
	id: number;
	tile: number;
	w: number;
	h: number;
	skills: Skill[];
	speed: number;
	r: number;
	roster: RosterEntry[];
	rollCd: number;
	semFull: number;
	roll: Travel;
	dash: Travel;
	view: View;
};

/** The room and the minimap: the welcome carries them, then every snapshot that changed them. */
export type View = { room: RoomSnap; map: MapRoom[] };

export type EnemySnap = {
	id: number;
	card: string;
	body: string;
	x: number;
	y: number;
	fx: number;
	fy: number;
	r: number;
	hp: number;
	mhp: number;
	/** idle, wind, charge, reel (staggered) or under (burrowed, out of reach) */
	st: string;
	fl?: boolean;
	/** an elite: bigger, tougher, rimmed in gold */
	el?: boolean;
	/** a boss past half health */
	rage?: boolean;
};

/** One room on the minimap: its floor grid position, here/cleared/seen and its role when worth showing (boss, treasure, ambrosius, secret, dust). */
export type MapRoom = {
	x: number;
	y: number;
	s: 'here' | 'cleared' | 'seen';
	r: string;
};

/** The room on screen: the template's rows with D doors and X cracked walls substituted in. */
export type RoomSnap = {
	i: number;
	rows: string[];
	locked: boolean;
	spk: boolean;
};

/** A pickup lying in the room (Task 7's loot): what it is, where, how much. */
export type PickupSnap = {
	id: string;
	k: string;
	x: number;
	y: number;
	n: number;
};

export type DungeonSnapshot = {
	t: 's';
	k: number;
	ph: string;
	p: PlayerSnap[];
	en: EnemySnap[];
	tg?: Telegraph[];
	pr?: Shot[];
	ev?: Event[];
	pk?: PickupSnap[];
	view?: View;
};

/**
 * The run's end screen: the outcome and the loot kept, boxes by their kind
 * without the box: prefix. dust is what a won run kept (0 on a loss);
 * dustLost is what a lost run took and then lost (0 on a win).
 */
export type DungeonEnd = {
	t: 'end';
	mode: 'dungeon';
	won: boolean;
	liens: number;
	dust: number;
	dustLost: number;
	boxes: Record<string, number>;
	practice: boolean;
};

export type DungeonRosterMsg = { t: 'roster'; roster: RosterEntry[] };

export type DungeonMessage = DungeonWelcome | DungeonRosterMsg | DungeonSnapshot | DungeonEnd;

/** The loot the run has picked up so far, for the HUD. */
export type Loot = { liens: number; dust: number; boxes: Record<string, number> };
