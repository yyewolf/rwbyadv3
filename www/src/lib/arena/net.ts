// The arena websocket: connects to the fight hub, parses its protocol and
// reconnects with backoff when the socket drops without a closing answer.

import type { Travel } from './predict';

/** The wire format this client speaks; the server's protocol constant. */
export const PROTOCOL = 2;

export type SkillKind = 'melee' | 'ranged' | 'dash';

/** The form of a melee or ranged skill; a dash has none. */
export type SkillShape = 'slash' | 'jab' | 'sweep' | 'heavy' | 'shot' | 'spread' | 'pierce';

export type Skill = {
	name: string;
	kind: SkillKind;
	shape?: SkillShape;
	power: number;
	cd: number;
};

export type RosterEntry = {
	id: number;
	name: string;
	card: string;
	body: string;
	pal: string[];
	skills: Skill[];
};

export type Circle = { p: { X: number; Y: number }; r: number };

export type Welcome = {
	t: 'welcome';
	v: number;
	id: number;
	w: number;
	h: number;
	wall: number;
	pillars: Circle[];
	skills: Skill[];
	speed: number;
	r: number;
	roster: RosterEntry[];
	rollCd: number;
	semFull: number;
	roll: Travel;
	dash: Travel;
};

export type RosterMsg = { t: 'roster'; roster: RosterEntry[] };

export type PlayerSnap = {
	id: number;
	x: number;
	y: number;
	fx: number;
	fy: number;
	hp: number;
	mhp: number;
	au: number;
	mau: number;
	dn?: number;
	a: string;
	mv?: boolean;
	rl?: boolean;
	cd: number[];
	rcd: number;
	ch: number;
	dl: number;
	/** the last move input the server took, and how long ago */
	sq: number;
	sa: number;
};

export type BossSnap = {
	card: string;
	name: string;
	body: string;
	x: number;
	y: number;
	fx: number;
	fy: number;
	r: number;
	hp: number;
	mhp: number;
	st: string;
	fl?: boolean;
	rage?: boolean;
};

export type Telegraph = {
	id: number;
	k: string;
	x: number;
	y: number;
	dx: number;
	dy: number;
	r: number;
	r2?: number;
	arc?: number;
	w?: number;
	t: number;
	tt: number;
};

export type Event = {
	k: string;
	x: number;
	y: number;
	n?: number;
	id?: number;
	dx?: number;
	dy?: number;
	/** a slash's shape */
	s?: string;
};

/** A shot in flight: x, y, its speed on each axis, 1 when it is hostile, and its size (0 for a plain one). */
export type Shot = [number, number, number, number, number, number];

export type Snapshot = {
	t: 's';
	/** the server's step */
	k: number;
	ph: string;
	tl: number;
	b: BossSnap;
	p: PlayerSnap[];
	tg?: Telegraph[];
	pr?: Shot[];
	ev?: Event[];
};

export type EndMsg = {
	t: 'end';
	won: boolean;
	shares: { name: string; damage: number; liens: number; top: boolean }[];
};

export type ServerMessage = Welcome | RosterMsg | Snapshot | EndMsg;

export type InputMsg = {
	t: 'mv' | 'sk' | 'roll' | 'sem';
	x?: number;
	y?: number;
	fx?: number;
	fy?: number;
	i?: number;
	sq?: number;
};

/** Why the socket ended. replaced, noCard, badSession, noArena, foreignInstance, arenaOver, runOver, noRun, noDuel and duelOver are terminal; retry reconnects on its own. */
export type CloseReason =
	| { kind: 'replaced' }
	| { kind: 'noCard' }
	| { kind: 'badSession' }
	| { kind: 'noArena' }
	| { kind: 'foreignInstance' }
	| { kind: 'arenaOver' }
	| { kind: 'runOver' }
	| { kind: 'noRun' }
	| { kind: 'noDuel' }
	| { kind: 'duelOver' }
	| { kind: 'retry' }
	| { kind: 'stopped' };

export type ArenaNetOptions<M> = {
	session: string;
	/** The query parameters after the session: mode=arena with instance=…, mode=practice with room=…, mode=duel with an optional duel=…, mode=dungeon-practice alone. */
	params: Record<string, string>;
	onMessage: (m: M) => void;
	onClose: (reason: CloseReason) => void;
};

// Reconnect delays: 0.5, 1, 2, 4, then 8 s, capped there.
const BACKOFF_MS = [500, 1000, 2000, 4000, 8000];

const CLOSE_REPLACED = 4001;
const CLOSE_NO_CARD = 4003;
const CLOSE_BAD_SESSION = 4004;
const CLOSE_NO_ARENA = 4005;
const CLOSE_FOREIGN_INSTANCE = 4006;
const CLOSE_ARENA_OVER = 4010;
const CLOSE_RUN_OVER = 4011;
const CLOSE_NO_RUN = 4012;
const CLOSE_NO_DUEL = 4013;
const CLOSE_DUEL_OVER = 4014;

/** One fight-hub connection, with its own retries. The message type is the mode's: the arena's ServerMessage, the dungeon's from $lib/dungeon/types. */
export class ArenaNet<M = ServerMessage> {
	private ws: WebSocket | null = null;
	private timer: ReturnType<typeof setTimeout> | null = null;
	private attempt = 0;
	private stopped = false;

	constructor(private opts: ArenaNetOptions<M>) {
		this.connect();
	}

	/** The socket is open and can carry inputs. */
	get open(): boolean {
		return this.ws?.readyState === WebSocket.OPEN;
	}

	/** A welcome arrived: the connection works, so the next drop retries from 0.5 s. */
	connected(): void {
		this.attempt = 0;
	}

	/** An input of the mode: the arena's InputMsg, the duel's pick. */
	send(o: InputMsg | { t: string; c?: string }): void {
		if (this.open) this.ws?.send(JSON.stringify(o));
	}

	/** Leave for good: no reconnect, no close reason reported. */
	stop(): void {
		this.stopped = true;
		if (this.timer !== null) clearTimeout(this.timer);
		this.timer = null;
		const ws = this.ws;
		this.ws = null;
		if (ws && (ws.readyState === WebSocket.CONNECTING || ws.readyState === WebSocket.OPEN)) {
			ws.close();
		}
	}

	private connect(): void {
		if (this.stopped) return;
		const ws = new WebSocket(this.url());
		this.ws = ws;
		ws.onmessage = (e) => {
			try {
				this.opts.onMessage(JSON.parse(e.data as string) as M);
			} catch {
				// a message the protocol does not carry: ignored
			}
		};
		ws.onclose = (e) => {
			if (this.ws !== ws) return;
			this.ws = null;
			this.closed(e.code);
		};
	}

	private url(): string {
		const proto = location.protocol === 'https:' ? 'wss' : 'ws';
		const q = new URLSearchParams({ session: this.opts.session, ...this.opts.params });
		return `${proto}://${location.host}/apis/arena/ws?${q}`;
	}

	private closed(code: number): void {
		if (this.stopped) return;
		if (code === CLOSE_REPLACED) {
			this.opts.onClose({ kind: 'replaced' });
			return;
		}
		if (code === CLOSE_NO_CARD) {
			this.opts.onClose({ kind: 'noCard' });
			return;
		}
		if (code === CLOSE_BAD_SESSION) {
			this.opts.onClose({ kind: 'badSession' });
			return;
		}
		if (code === CLOSE_NO_ARENA) {
			this.opts.onClose({ kind: 'noArena' });
			return;
		}
		if (code === CLOSE_FOREIGN_INSTANCE) {
			this.opts.onClose({ kind: 'foreignInstance' });
			return;
		}
		if (code === CLOSE_ARENA_OVER) {
			this.opts.onClose({ kind: 'arenaOver' });
			return;
		}
		if (code === CLOSE_RUN_OVER) {
			this.opts.onClose({ kind: 'runOver' });
			return;
		}
		if (code === CLOSE_NO_RUN) {
			this.opts.onClose({ kind: 'noRun' });
			return;
		}
		if (code === CLOSE_NO_DUEL) {
			this.opts.onClose({ kind: 'noDuel' });
			return;
		}
		if (code === CLOSE_DUEL_OVER) {
			this.opts.onClose({ kind: 'duelOver' });
			return;
		}
		this.opts.onClose({ kind: 'retry' });
		const wait = BACKOFF_MS[Math.min(this.attempt, BACKOFF_MS.length - 1)];
		this.attempt++;
		this.timer = setTimeout(() => {
			this.timer = null;
			this.connect();
		}, wait);
	}
}
