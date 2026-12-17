import { get } from '../request';
import type { Response } from '../types';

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

/** One Chart.svelte dataset. */
export type ChartSeries = { label: string; data: number[]; stack?: string };

const BASE = '/apis/admin/monitoring';

/** Compact number formatting the charts and tiles share: 1.2M, 34k, 7. */
export const fmtCompact = new Intl.NumberFormat('en-US', {
	notation: 'compact',
	maximumFractionDigits: 1
});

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
		if (s.hasIn) series.push({ label: source, data: s.ins, stack: 'in' });
		if (s.hasOut) series.push({ label: source, data: s.outs, stack: 'out' });
	}
	return { labels: days, series };
}
