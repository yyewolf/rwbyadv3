// The public stats feed (GET /apis/stats/sse). The JSON contract is fixed by
// docs/superpowers/specs/2026-12-18-public-stats-design.md; the Go half speaks
// exactly this shape.

/** One pull. `key` is the same live and in the older pages. */
export type FeedPull = {
	key: string;
	cardType: string;
	name: string;
	rarity: number;
	grimm: boolean;
	iv: number;
	at: string;
};

/** Today's totals. `week` covers the last 7 UTC days, today included. */
export type FeedStats = {
	today: number;
	week: number;
	/** Today's count per rarity, index 0 (Common) to 5 (Collector). */
	byRarity: number[];
	bestToday: FeedPull | null;
	lastCollector: FeedPull | null;
};

/**
 * One message of the stream. On `snapshot` the pulls are the whole wall,
 * newest first. On `pulls` they are just the new ones, in opening order
 * (oldest first), and the stats are the totals after all of them.
 */
export type FeedMessage = {
	pulls: FeedPull[];
	stats: FeedStats;
};

/** One page of GET /apis/stats/pulls?before=<key>, newest first. */
export type OlderPage = {
	pulls: FeedPull[];
	more: boolean;
};

export type FeedEventKind = 'snapshot' | 'pulls';
