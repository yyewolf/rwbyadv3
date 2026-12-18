// The wall and its landing rhythm, pure on purpose so tests can run it with
// no DOM and no timers: the page drives it and animates what comes back.
//
// A snapshot is the truth for the numbers and the newest pulls. The pulls
// already shown stay below it when the two overlap; with no overlap something
// was missed in between, so it replaces them. A `pulls` message queues its cards, the
// numbers advance as each card lands, and they snap to the server's stats
// when the message's last card lands (a message may hold fewer cards than it
// counted).
//
// Older pages go at the end, with no limit. While the visitor reads them the
// page holds the wall: messages wait, or every landing would shift the cards
// being read.
import type { FeedEventKind, FeedMessage, FeedPull, FeedStats, OlderPage } from './types';

export const WALL_CAP = 24;
/** Past this many cards a landing cuts the wall back to WALL_CAP. */
export const TRIM_AT = 120;
export const BASE_GAP_MS = 700;
export const MIN_GAP_MS = 120;
export const RARE_HOLD_MS = 1200;
export const MAX_WAITING = 60;

export type StatsShown = {
	today: number;
	week: number;
	byRarity: number[];
	bestToday: FeedPull | null;
	lastCollector: FeedPull | null;
};

export type Landing = {
	/** One card normally, everything at once on catch-up. */
	cards: FeedPull[];
	/** The server's stats, set only when the last card of a message landed. */
	finalStats: FeedStats | null;
	/** False on catch-up: the page must not animate those. */
	animated: boolean;
	/** A Legendary or Collector: the page adds its bigger moment. */
	big: boolean;
	/** How long until the next landing; 0 when nothing waits. */
	delayMs: number;
};

type Waiting = {
	card: FeedPull;
	messageStats: FeedStats | null;
	isLast: boolean;
};

/** How long the next card takes to land: 700 ms at rest, faster when many wait. */
export function nextGapMs(waiting: number): number {
	if (waiting <= 1) return BASE_GAP_MS;
	const gap = BASE_GAP_MS / (1 + (waiting - 1) / 8);
	return Math.max(MIN_GAP_MS, Math.round(gap));
}

function isBig(pull: FeedPull): boolean {
	return pull.rarity >= 4;
}

function shownOf(stats: FeedStats): StatsShown {
	const byRarity = [0, 0, 0, 0, 0, 0];
	for (let rarity = 0; rarity < byRarity.length; rarity++) {
		byRarity[rarity] = stats.byRarity?.[rarity] ?? 0;
	}
	return {
		today: stats.today,
		week: stats.week,
		byRarity,
		bestToday: stats.bestToday ?? null,
		lastCollector: stats.lastCollector ?? null
	};
}

function zeroShown(): StatsShown {
	return {
		today: 0,
		week: 0,
		byRarity: [0, 0, 0, 0, 0, 0],
		bestToday: null,
		lastCollector: null
	};
}

export class StatsWall {
	#pending: Waiting[] = [];
	#wall: FeedPull[] = [];
	#held: { kind: FeedEventKind; message: FeedMessage }[] | null = null;
	#cursor: string | null = null;
	shown: StatsShown | null = null;
	/** True when the wall reaches the first pull there is. */
	complete = false;
	/** Changes when the end of the wall does; an older page read before is stale. */
	epoch = 0;

	/** Newest first; read it after a snapshot, an enqueue or a tick. */
	get wall(): FeedPull[] {
		return [...this.#wall];
	}

	get waiting(): number {
		return this.#pending.length;
	}

	/** The key to read the next older page after; null on an empty wall. */
	get cursor(): string | null {
		return this.#cursor ?? this.#wall.at(-1)?.key ?? null;
	}

	/** How many new pulls wait while the wall is held. */
	get heldCount(): number {
		if (!this.#held) return 0;
		const keys = new Set(this.#pending.map((entry) => entry.card.key));
		for (const { message } of this.#held) for (const pull of message.pulls) keys.add(pull.key);
		for (const pull of this.#wall) keys.delete(pull.key);
		return keys.size;
	}

	/** Takes one message of the stream, or keeps it for later while held. */
	receive(kind: FeedEventKind, message: FeedMessage, hidden = false): void {
		if (this.#held) {
			// A snapshot makes whatever waited before it pointless.
			if (kind === 'snapshot') this.#held = [];
			this.#held.push({ kind, message });
		} else if (kind === 'snapshot') {
			this.snapshot(message);
		} else {
			this.enqueue(message, hidden);
		}
	}

	hold(): void {
		this.#held ??= [];
	}

	release(hidden = false): void {
		const held = this.#held ?? [];
		this.#held = null;
		for (const { kind, message } of held) this.receive(kind, message, hidden);
	}

	/** Puts an older page at the end, unless the wall's end moved since `epoch`. */
	append(page: OlderPage, epoch: number): void {
		if (epoch !== this.epoch) return;
		const known = new Set(this.#wall.map((pull) => pull.key));
		this.#wall = [...this.#wall, ...page.pulls.filter((pull) => !known.has(pull.key))];
		this.#cursor = page.pulls.at(-1)?.key ?? this.#cursor;
		this.complete = !page.more;
	}

	// The wall's end moved: older pages start again from its last card.
	#restartOlder(): void {
		this.#cursor = null;
		this.complete = false;
		this.epoch++;
	}

	#put(card: FeedPull): void {
		this.#wall = [card, ...this.#wall.filter((pull) => pull.key !== card.key)];
		if (this.#wall.length > TRIM_AT) {
			this.#wall = this.#wall.slice(0, WALL_CAP);
			this.#restartOlder();
		}
	}

	snapshot(message: FeedMessage): void {
		const newest = message.pulls.slice(0, WALL_CAP);
		const keys = new Set(newest.map((pull) => pull.key));
		const rest = this.#wall.filter((pull) => !keys.has(pull.key));
		if (rest.length < this.#wall.length) {
			this.#wall = [...newest, ...rest];
		} else {
			this.#wall = newest;
			this.#restartOlder();
		}
		this.shown = shownOf(message.stats);
		this.#pending = [];
	}

	enqueue(message: FeedMessage, hidden = false): void {
		// Cards queue in opening order (oldest first); each landed card goes to
		// the front of the wall, so the newest of a message ends up on top.
		const entries = message.pulls.map((card, index) => ({
			card,
			messageStats: message.stats,
			isLast: index === message.pulls.length - 1
		}));
		this.#pending.push(...entries);
		if (hidden || this.#pending.length > MAX_WAITING) this.#catchUp();
	}

	/**
	 * Lands the next card (or everything at once when the tab is hidden or the
	 * queue piled up) and says when to come back. Null when nothing waits.
	 */
	tick(hidden = false): Landing | null {
		if (this.#held || !this.#pending.length) return null;
		if (hidden || this.#pending.length > MAX_WAITING) return this.#catchUp();

		const entry = this.#pending.shift()!;
		this.#land(entry.card);
		if (entry.isLast && entry.messageStats) this.shown = shownOf(entry.messageStats);

		let delayMs = nextGapMs(this.#pending.length);
		if (isBig(entry.card)) delayMs = Math.max(delayMs, RARE_HOLD_MS);

		return {
			cards: [entry.card],
			finalStats: entry.isLast ? entry.messageStats : null,
			animated: true,
			big: isBig(entry.card),
			delayMs
		};
	}

	#land(card: FeedPull): void {
		this.#put(card);

		const base = this.shown ?? zeroShown();
		const byRarity = [...base.byRarity];
		if (card.rarity >= 0 && card.rarity < byRarity.length) byRarity[card.rarity] += 1;
		const bestToday = base.bestToday == null || card.iv > base.bestToday.iv ? card : base.bestToday;

		this.shown = {
			today: base.today + 1,
			week: base.week + 1,
			byRarity,
			bestToday,
			lastCollector: card.rarity === 5 ? card : base.lastCollector
		};
	}

	// Too many wait, or the tab is hidden: land everything, no animation.
	#catchUp(): Landing | null {
		if (!this.#pending.length) return null;

		const entries = this.#pending;
		this.#pending = [];
		for (const entry of entries) this.#put(entry.card);

		const last = entries[entries.length - 1];
		if (last.messageStats) this.shown = shownOf(last.messageStats);

		return {
			cards: entries.map((entry) => entry.card),
			finalStats: last.messageStats,
			animated: false,
			big: entries.some((entry) => isBig(entry.card)),
			delayMs: 0
		};
	}
}
