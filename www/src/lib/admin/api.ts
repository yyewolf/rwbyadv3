import { get } from '../request';
import type { Response } from '../types';
import type { EventItem } from './events.js';

/** How far back the ranged series reach. */
export type Range = '7d' | '30d' | '90d' | 'all';

/** The ranges the switch offers, in the order the buttons show them. */
export const ranges: Range[] = ['7d', '30d', '90d', 'all'];

/** GET /me: whether the session's player may read the dashboard. */
export type AdminMe = { isAdmin: boolean };

/** One day's pair of currency numbers, the shape the supply series share. */
export type CurrencyPoint = { day: string; liens: number; dust: number };

/** One day's single number. */
export type CountPoint = { day: string; count: number };

/** One day's in and out for one currency and source: in is what faucets paid (≥ 0), out what sinks took (≤ 0). */
export type FlowPoint = { day: string; source: string; in: number; out: number };

/** One day's balance distribution snapshot, in liens. */
export type PercentilePoint = { day: string; p50: number; p90: number; p99: number };

/** GET /overview: headline numbers and the last 30 days of sparklines. */
export type Overview = {
	headline: {
		players: number;
		activeToday: number;
		newToday: number;
		supplyLiens: number;
		supplyDust: number;
		cardsAlive: number;
		reconMismatched: number;
		reconDriftLiens: number;
		reconDriftDust: number;
	};
	supply: CurrencyPoint[];
	netFlow: CurrencyPoint[];
	activePlayers: CountPoint[];
	newPlayers: CountPoint[];
};

/** GET /economy: the economy page's data over the asked range. */
export type Economy = {
	supply: CurrencyPoint[];
	flows: FlowPoint[];
	dustFlows: FlowPoint[];
	percentiles: PercentilePoint[];
};

/**
 * One Chart.svelte dataset. `key` names the thing the dataset belongs to —
 * an economy flow's source — and picks its color: the same key wears the
 * same color in every stack and every range.
 */
/**
 * One line or bar of a chart. A series naming `axis: 'right'` plots against
 * a second y-axis on the right — for a currency whose scale dwarfs or is
 * dwarfed by the left one (dust against liens), so neither draws as a flat
 * line on the other's floor.
 */
export type ChartSeries = {
	label: string;
	data: number[];
	stack?: string;
	key?: string;
	axis?: 'left' | 'right';
};

/**
 * Whether any series needs the chart's right axis, and the title that axis
 * wears: the labels of the right-side series, deduplicated in order.
 */
export function rightAxisOf(series: ChartSeries[]): { needed: boolean; title: string } {
	const right = series.filter((s) => s.axis === 'right');
	return {
		needed: right.length > 0,
		title: [...new Set(right.map((s) => s.label))].join(' · ')
	};
}

/**
 * The ledger sources a flow chart can name, in the order
 * internal/ledger/kinds.go declares them: each one owns its own palette
 * slot, so the common faucets and sinks never collide.
 */
export const KNOWN_SOURCES: readonly string[] = [
	'daily',
	'mission',
	'dungeon',
	'arena',
	'pve',
	'duel',
	'levelup',
	'shop',
	'trade',
	'market',
	'auction',
	'upgrade',
	'buff',
	'veteran',
	'admin',
	'preprod',
	'lootbox',
	'release',
	'drop',
	'begin',
	'opening'
];

/**
 * The chart palette, one color expression per slot: the design-core hues
 * and a darker and a lighter step of each (65% hue toward the dungeon
 * canvas, 60% hue toward white — far enough from the base to read as its
 * own step), ordered so neighbouring slots never share a hue. It holds at
 * least as many entries as KNOWN_SOURCES, so every known source wears a
 * distinct color.
 */
export const CHART_PALETTE: readonly string[] = [
	'var(--ra-torch)',
	'var(--ra-rarity-uncommon)',
	'var(--ra-rarity-rare)',
	'var(--ra-rarity-very-rare)',
	'var(--ra-rarity-collector-bright)',
	'var(--ra-rarity-legendary)',
	'var(--ra-parchment)',
	'color-mix(in srgb, var(--ra-torch) 65%, var(--ra-canvas-0))',
	'color-mix(in srgb, var(--ra-rarity-uncommon) 65%, var(--ra-canvas-0))',
	'color-mix(in srgb, var(--ra-rarity-rare) 65%, var(--ra-canvas-0))',
	'color-mix(in srgb, var(--ra-rarity-very-rare) 65%, var(--ra-canvas-0))',
	'color-mix(in srgb, var(--ra-rarity-collector-bright) 65%, var(--ra-canvas-0))',
	'color-mix(in srgb, var(--ra-rarity-legendary) 65%, var(--ra-canvas-0))',
	'color-mix(in srgb, var(--ra-parchment) 65%, var(--ra-canvas-0))',
	'color-mix(in srgb, var(--ra-torch) 60%, var(--ra-team-white))',
	'color-mix(in srgb, var(--ra-rarity-uncommon) 60%, var(--ra-team-white))',
	'color-mix(in srgb, var(--ra-rarity-rare) 60%, var(--ra-team-white))',
	'color-mix(in srgb, var(--ra-rarity-very-rare) 60%, var(--ra-team-white))',
	'color-mix(in srgb, var(--ra-rarity-collector-bright) 60%, var(--ra-team-white))',
	'color-mix(in srgb, var(--ra-rarity-legendary) 60%, var(--ra-team-white))',
	'color-mix(in srgb, var(--ra-parchment) 60%, var(--ra-team-white))'
];

/**
 * The stable palette slot of a key. Every known ledger source owns its own
 * slot — its position in KNOWN_SOURCES — so the chart's faucets and sinks
 * never share a color and a source keeps it between ranges. A source the
 * list does not know yet falls back to a stable FNV-1a hash of its name,
 * folded and taken modulo the palette's size. Keys are data (source names),
 * never user input, and the hash only picks a slot; it is not a security
 * primitive.
 */
export function colorSlot(key: string, count: number): number {
	const known = KNOWN_SOURCES.indexOf(key);
	if (known !== -1) return known % count;
	let hash = 0x811c9dc5;
	for (let i = 0; i < key.length; i++) {
		hash ^= key.charCodeAt(i);
		hash = Math.imul(hash, 0x01000193) >>> 0;
	}
	return ((hash ^ (hash >>> 16)) >>> 0) % count;
}

/** One color as concrete 0-255 channels plus a 0-1 alpha. */
export type RGB = { r: number; g: number; b: number; a: number };

/**
 * Reads a CSS color string into concrete 0-255 channels: rgb()/rgba() in
 * comma or space syntax (with an optional / alpha), hex in 3, 4, 6 and 8
 * digits, and color(srgb r g b [/ a]), the form Chrome and Firefox
 * serialize a resolved color-mix() computed style into, whose 0-1 channels
 * quantise up to their 8-bit step. Anything else — another color space, a
 * future syntax, garbage — answers null, and the caller falls back.
 */
export function parseColor(s: string): RGB | null {
	const v = s.trim().toLowerCase();

	const fn = v.match(
		/^rgba?\(\s*([\d.]+)(?:\s*,\s*|\s+)([\d.]+)(?:\s*,\s*|\s+)([\d.]+)\s*(?:[,/]\s*([\d.]+)\s*)?\)$/
	);
	if (fn) {
		const ch = (raw: string) => Math.min(255, Math.max(0, Math.round(Number(raw))));
		return {
			r: ch(fn[1]),
			g: ch(fn[2]),
			b: ch(fn[3]),
			a: Math.min(1, Math.max(0, Number(fn[4] ?? 1)))
		};
	}

	const srgb = v.match(/^color\(srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)(?:\s*\/\s*([\d.]+))?\)$/);
	if (srgb) {
		// A used fraction of an 8-bit step rounds up, so 0.55 lands on 141.
		const ch = (raw: string) => Math.min(255, Math.max(0, Math.ceil(Number(raw) * 255)));
		return {
			r: ch(srgb[1]),
			g: ch(srgb[2]),
			b: ch(srgb[3]),
			a: Math.min(1, Math.max(0, Number(srgb[4] ?? 1)))
		};
	}

	const hex = v.match(/^#([0-9a-f]{3,8})$/);
	if (hex) {
		const d = hex[1];
		if (d.length <= 4) {
			const [r, g, b, a] = [...d].map((c) => parseInt(c + c, 16));
			return { r, g, b, a: d.length === 4 ? a / 255 : 1 };
		}
		return {
			r: parseInt(d.slice(0, 2), 16),
			g: parseInt(d.slice(2, 4), 16),
			b: parseInt(d.slice(4, 6), 16),
			a: d.length === 8 ? parseInt(d.slice(6, 8), 16) / 255 : 1
		};
	}

	return null;
}

/**
 * A color string at the given opacity, as a plain rgba() a canvas always
 * accepts — the input is quantised through parseColor first, so a
 * color(srgb) computed value never has its 0-1 channels misread as 0-255.
 * An unparsable string comes back untouched.
 */
export function withAlpha(color: string, a: number): string {
	const c = parseColor(color);
	if (!c) return color;
	return `rgba(${c.r}, ${c.g}, ${c.b}, ${a})`;
}

const BASE = '/apis/admin/monitoring';
/** Compact number formatting the charts and tiles share: 1.2M, 34k, 7. */
export const fmtCompact = new Intl.NumberFormat('en-US', {
	notation: 'compact',
	maximumFractionDigits: 1
});

/**
 * One EV number as display text. Cards store EV in hundredths
 * (00025_ev_hundredths), so 1550 reads "15.5" and 1200 reads "12".
 */
export function formatEV(ev: number): string {
	return `${Math.round(ev) / 100}`;
}

/** Whether the session's player may read the dashboard. A missing session answers a redirect the request helper follows. */
export function getAdminMe(): Promise<Response<AdminMe>> {
	return get<AdminMe>(`${BASE}/me`, { notifyOnError: false });
}

/** The overview: headline numbers and the last 30 days of supply, net flow, active and new players. */
export function getOverview(): Promise<Response<Overview>> {
	return get<Overview>(`${BASE}/overview`);
}

/** The economy page's data over the asked range. */
export function getEconomy(range: Range): Promise<Response<Economy>> {
	return get<Economy>(`${BASE}/economy?range=${range}`);
}

/**
 * Turns /economy flows into Chart.svelte series for a stacked bar: every
 * source gets its own color and two stacks, its `in` bar above zero and its
 * `out` bar below, one dataset per direction. Days come from the flows
 * themselves, oldest first, and a day a source has no row for reads as 0 so
 * every bar lands on the same axis. A direction a source never moves gets no
 * dataset, so the legend stays tight; in is clamped ≥ 0 and out ≤ 0 to keep
 * the chart's sign contract whatever the API says.
 */
export function economySeries(flows: FlowPoint[]): { labels: string[]; series: ChartSeries[] } {
	const days = [...new Set(flows.map((f) => f.day))].sort();
	const rowOf = new Map(days.map((day, i) => [day, i]));

	// Per source and direction: the day-indexed value and whether the
	// direction ever moved anything.
	const sources = new Map<
		string,
		{ ins: number[]; outs: number[]; hasIn: boolean; hasOut: boolean }
	>();
	for (const f of flows) {
		let s = sources.get(f.source);
		if (!s) {
			s = {
				ins: new Array(days.length).fill(0),
				outs: new Array(days.length).fill(0),
				hasIn: false,
				hasOut: false
			};
			sources.set(f.source, s);
		}
		const i = rowOf.get(f.day) ?? 0;
		if (f.in !== 0) {
			s.ins[i] = Math.max(0, f.in);
			s.hasIn = true;
		}
		if (f.out !== 0) {
			s.outs[i] = Math.min(0, f.out);
			s.hasOut = true;
		}
	}

	const series: ChartSeries[] = [];
	for (const source of [...sources.keys()].sort()) {
		const s = sources.get(source)!;
		if (s.hasIn) series.push({ label: source, data: s.ins, stack: 'in', key: source });
		if (s.hasOut) series.push({ label: source, data: s.outs, stack: 'out', key: source });
	}
	return { labels: days, series };
}

// ---------------------------------------------------------------------------
// The remaining monitoring endpoints: alt farming, players, activity, cards,
// market, health and the event ledger. Every fetcher returns the repo's
// standard Response envelope.

/** The pair_flags row of one flagged giver → receiver pair. */
export type AltPair = {
	giverId: string;
	giverName: string;
	receiverId: string;
	receiverName: string;
	score: number;
	givenValue: number;
	receivedValue: number;
	oneWay: number;
	incomeShare: number;
	giverAgeDays: number;
	giverLevel: number;
	giverDaysActive: number;
	computedAt: string;
};

/** GET /alts: the pair flags, highest score first. */
export type AltsPage = { items: AltPair[] };

/** One row of the player list. */
export type PlayerSummary = {
	id: string;
	username: string;
	level: number;
	liens: number;
	escrow: number;
	dust: number;
	cards: number;
	createdAt: string;
};

/** GET /players: one page of players, newest first. */
export type PlayersPage = { items: PlayerSummary[]; nextCursor: string };

/** The player drill-down's profile row. */
export type PlayerProfile = {
	id: string;
	username: string;
	level: number;
	createdAt: string;
	joinedAt: string | null;
};

/** The player's three balances as the players row reads them right now. */
export type PlayerBalances = { liens: number; escrow: number; dust: number };

/** The player's ledger reconciliation: drift means a bypassed money path. */
export type PlayerRecon = {
	ok: boolean;
	liensSum: number;
	dustSum: number;
	liensDrift: number;
	dustDrift: number;
};

/** One rarity's card count, the rarity as the ledger wrote it ("0"–"5"). */
export type RarityCount = { rarity: string; count: number };

/** One of the player's most valuable cards. */
export type CardTop = {
	id: string;
	cardType: string;
	name: string;
	rarity: number;
	level: number;
	iv: number;
	value: number;
};

/** The card section: counts by rarity and the top cards by value. */
export type PlayerCards = { countByRarity: RarityCount[]; top: CardTop[] };

/** One trade the player took part in, either side. */
export type TradeItem = {
	id: string;
	initiatorId: string;
	receiverId: string;
	status: string;
	offerLiens: number;
	receiveLiens: number;
	offerCards: string[];
	receiveCards: string[];
	createdAt: string;
};

/** One badge the player holds, named from the registry. */
export type BadgeItem = { id: string; name: string; emoji: string; earnedAt: string };

/** One player the player traded with, paid or was paid by. */
export type Counterparty = { playerId: string; name: string; count: number };

/** GET /players/{playerId}: the drill-down for one player. */
export type PlayerDetail = {
	profile: PlayerProfile;
	balances: PlayerBalances;
	recon: PlayerRecon;
	events: EventItem[];
	cards: PlayerCards;
	trades: TradeItem[];
	badges: BadgeItem[];
	counterparties: Counterparty[];
};

/** One command's total over the range. */
export type CommandUse = { name: string; count: number };

/** One game mode's counts and win rate over the range. */
export type GameStats = { games: number; wins: number; winRate: number };

/**
 * The Dust mines' yield over the range. A mine only shows up once its
 * crystal is taken — the floor never records the rooms it rolled — so
 * minesFound counts the runs whose taken pickups include a crystal: a
 * lower bound on the mines players met, counted in runs.
 */
export type DustMines = {
	/** Runs that took a crystal from a mine. */
	minesFound: number;
	/** Crystals those runs picked up: one per mine, two when the room's double roll hit. */
	crystalsTaken: number;
	/** Crystals a wallet received: the dungeon's dust.change rows; a run pays only on a win. */
	crystalsPaid: number;
	/** Crystals nobody was paid for yet: runs that ended without the win, or are still in flight. */
	crystalsLost: number;
};

/** GET /activity: the activity page's data over the asked range. */
export type Activity = {
	commands: CommandUse[];
	activityLaunches: CountPoint[];
	activePlayers: CountPoint[];
	newPlayers: CountPoint[];
	dungeon: GameStats;
	dustMines: DustMines;
	duel: GameStats;
	arena: GameStats;
	pve: GameStats;
};

/** One day's cards created of one rarity ("0"–"5"). */
export type RarityDay = { day: string; rarity: string; count: number };

/** One day's boxes opened of one box type. */
export type BoxDay = { day: string; boxType: string; count: number };

/** The upgrade minigame over the range: spent, banked and missed sessions. */
export type UpgradeStats = { spent: number; banks: number; misses: number };

/** GET /cards: the cards page's data over the asked range. */
export type Cards = {
	created: RarityDay[];
	alive: RarityCount[];
	boxes: BoxDay[];
	upgrade: UpgradeStats;
};

/** One day's market sales: how many went through and what they sold for. */
export type SalesPoint = { day: string; count: number; volume: number };

/** One card type's sales over the range, most volume first. */
export type MedianPrice = {
	cardType: string;
	name: string;
	sales: number;
	volume: number;
	median: number;
};

/** What the market is holding right now. */
export type OpenMarket = { listings: number; auctions: number };

/** GET /market: the market page's data over the asked range. */
export type Market = { sales: SalesPoint[]; medians: MedianPrice[]; open: OpenMarket };

/** One River job state's count. */
export type JobCount = { state: string; count: number };

/** One job that failed and is being retried or was discarded. */
export type FailedJob = {
	id: string;
	kind: string;
	state: string;
	attempt: number;
	errors: unknown[];
	createdAt: string;
};

/** The reconciliation the rollup last stored, on its day. */
export type ReconStatus = {
	day: string;
	mismatchedPlayers: number;
	driftLiens: number;
	driftDust: number;
};

/** One warn or error log record. */
export type ErrorLogItem = {
	id: string;
	at: string;
	level: string;
	message: string;
	attrs: Record<string, unknown>;
};

/** One page of the error logs, newest first. */
export type ErrorLogsPage = { items: ErrorLogItem[]; nextCursor: string };

/** GET /health: the job queue, its failures, the reconciliation and the error logs. */
export type Health = {
	jobs: JobCount[];
	failedJobs: FailedJob[];
	recon: ReconStatus;
	errors: ErrorLogsPage;
};

/** GET /events: one page of the ledger, newest first. */
export type EventsPage = { items: EventItem[]; nextCursor: string };

/** The events list's filters; every field optional, "" meaning unset. */
export type EventsFilter = {
	player?: string;
	other?: string;
	kind?: string;
	source?: string;
	card?: string;
	ref?: string;
	from?: string;
	to?: string;
	cursor?: string;
	limit?: number;
};

/** The health page's error-log filters. */
export type HealthFilter = { level?: string; q?: string; cursor?: string };

/** One query string from the defined entries of a record, "" skipped. */
function qs(params: Record<string, string | number | undefined>): string {
	const out = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) {
		if (v !== undefined && v !== '') out.set(k, String(v));
	}
	const s = out.toString();
	return s ? `?${s}` : '';
}

/** The alt farming page's pair flags, highest score first. */
export function getAlts(): Promise<Response<AltsPage>> {
	return get<AltsPage>(`${BASE}/alts`);
}

/** One page of the player list, by name or id when q is set. */
export function getPlayers(q = '', cursor = ''): Promise<Response<PlayersPage>> {
	return get<PlayersPage>(`${BASE}/players${qs({ q, cursor })}`);
}

/** The drill-down for one player. */
export function getPlayer(playerId: string): Promise<Response<PlayerDetail>> {
	return get<PlayerDetail>(`${BASE}/players/${encodeURIComponent(playerId)}`);
}

/** The activity page's data over the asked range. */
export function getActivity(range: Range): Promise<Response<Activity>> {
	return get<Activity>(`${BASE}/activity?range=${range}`);
}

/** One step of the onboarding funnel: how many of the cohort reached it. */
export type FunnelStep = { key: string; label: string; count: number };

/** GET /onboarding: the players who started in the range, the door they
 * came in through (command, activity, unknown) and how far they got. */
export type Onboarding = {
	started: number;
	doors: Record<'command' | 'activity' | 'unknown', number>;
	steps: FunnelStep[];
};

/** The onboarding funnel over the asked range. */
export function getOnboarding(range: Range): Promise<Response<Onboarding>> {
	return get<Onboarding>(`${BASE}/onboarding?range=${range}`);
}

/** The cards page's data over the asked range. */
export function getCards(range: Range): Promise<Response<Cards>> {
	return get<Cards>(`${BASE}/cards?range=${range}`);
}

/** The market page's data over the asked range. */
export function getMarket(range: Range): Promise<Response<Market>> {
	return get<Market>(`${BASE}/market?range=${range}`);
}

/** The health page: the queue, its failures, the reconciliation and the error logs. */
export function getHealth(filter: HealthFilter = {}): Promise<Response<Health>> {
	return get<Health>(`${BASE}/health${qs({ ...filter })}`);
}

/** One page of the event ledger under the given filters. */
export function getEvents(filter: EventsFilter = {}): Promise<Response<EventsPage>> {
	return get<EventsPage>(`${BASE}/events${qs({ ...filter })}`);
}
