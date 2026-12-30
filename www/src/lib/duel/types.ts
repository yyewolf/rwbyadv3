// The duel room's protocol (internal/duels/view.go) and the feed the screen
// reads it from.

export type DuelStatus = {
	name: string;
	strength: number;
	turns: number;
	stat: string;
};

/** A move of a fighter's card: static card data, the same for both viewers. */
export type DuelMove = { id: string; name: string; clash: ClashType };

export type DuelFighter = {
	name: string;
	card: string;
	rarity: number;
	level: number;
	hp: number;
	mhp: number;
	aura: number;
	maxa: number;
	statuses: DuelStatus[];
	resources: Record<string, number>;
	moves: DuelMove[];
};

export type ClashType = 'melee' | 'ranged' | 'dash' | 'none' | '';

export type DuelChoice = {
	id: string;
	name: string;
	clash: ClashType;
	power: number;
	cd: number;
	cost: number;
	legal: boolean;
	reason: string;
};

export type DuelWelcome = { t: 'welcome'; v: number; mode: 'duel'; id: string; side: number };

export type DuelState = {
	t: 'duel';
	turn: number;
	/** Unix milliseconds. */
	deadline: number;
	status: string;
	/** 0 or 1 for a fighter, -1 for a spectator. */
	side: number;
	fighters: [DuelFighter, DuelFighter];
	locked: [boolean, boolean];
	choices: DuelChoice[];
	watching: number;
	/** Damage bonus of a clash winner, in percent. */
	clashBonus: number;
};

/** One thing that happened in a turn: k is turn, action, clash, damage, dodge, stunned, heal, aura, status, expire, log, knockout or end. */
export type TurnEvent = {
	k: string;
	a: number;
	tg: number;
	atk: string;
	st: string;
	src: string;
	txt: string;
	amt: number;
	ad: number;
	hd: number;
};

export type DuelTurn = { t: 'turn'; n: number; events: TurnEvent[] };

export type DuelRecap = {
	clashes: [number, number];
	damage: [number, number];
	biggest: { side: number; attack: string; amount: number };
	turns: number;
};

export type DuelEnd = {
	t: 'end';
	winner: number;
	reason: string;
	/** Why a reward is missing or reduced, and other remarks. */
	notes: string[];
	/** What the viewer was paid; absent for spectators and when it was nothing. */
	rewards?: { liens: number; cardXp: number; playerXp: number };
	recap: DuelRecap;
};

export type DuelError = { t: 'err'; m: string };

/** Not from the server: the feed saying the socket is gone, and why. retry means it is reconnecting. */
export type DuelClosed = {
	t: 'closed';
	why: 'duelOver' | 'noDuel' | 'replaced' | 'retry' | 'other';
};

export type DuelMessage = DuelWelcome | DuelState | DuelTurn | DuelEnd | DuelError | DuelClosed;

/** The two fights the duel screen plays: a duel against another player, or
 * the player's own solo Grimm fight. */
export type FightKind = 'duel' | 'grimm';

/** What the screen talks to: the live socket, or a canned feed in the preview. */
export type DuelFeed = {
	/** Starts delivering messages; the returned function stops it. */
	subscribe(on: (m: DuelMessage) => void): () => void;
	pick(c: string): void;
	/** Leaves a solo Grimm fight; duel rooms have no use for it. */
	flee?(): void;
};
