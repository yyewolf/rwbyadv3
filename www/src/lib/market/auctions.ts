import type { AuctionBid } from '../types';

/** The least a bid must add to the best one; the server's MinBid decides. */
const BID_STEP = 50;

/** An auction this close to its end draws attention to its countdown. */
const ENDING_SOON_MS = 5 * 60 * 1000;

/**
 * An auction's bids, highest first: the ones it was loaded with and the ones
 * the live feed brought since. The feed may repeat a bid already loaded.
 */
export function mergeBids(loaded: AuctionBid[] = [], live: AuctionBid[] = []): AuctionBid[] {
	const byId = new Map([...loaded, ...live].map((bid) => [bid.id, bid]));
	return [...byId.values()].sort((a, b) => b.price - a.price);
}

/** The best bid, 0 before the first one. */
export const currentPrice = (bids: AuctionBid[]): number => bids[0]?.price ?? 0;

export const minimumBid = (bids: AuctionBid[]): number => currentPrice(bids) + BID_STEP;

export type TimeLeft = {
	days: number;
	hours: number;
	minutes: number;
	seconds: number;
	ended: boolean;
	endingSoon: boolean;
};

export function timeLeft(endsAt: string, now: number): TimeLeft {
	const ms = Math.max(0, new Date(endsAt).getTime() - now);
	const seconds = Math.floor(ms / 1000);
	return {
		days: Math.floor(seconds / 86400),
		hours: Math.floor(seconds / 3600) % 24,
		minutes: Math.floor(seconds / 60) % 60,
		seconds: seconds % 60,
		ended: ms === 0,
		endingSoon: ms > 0 && ms <= ENDING_SOON_MS
	};
}

/** The whole countdown, down to the second. */
export function formatTimeLeft(t: TimeLeft): string {
	if (t.ended) return 'Auction ended';
	const parts = [`${t.minutes}m`, `${t.seconds}s`];
	if (t.days > 0 || t.hours > 0) parts.unshift(`${t.hours}h`);
	if (t.days > 0) parts.unshift(`${t.days}d`);
	return parts.join(' ');
}

/** The countdown's two biggest units, for a card's badge. */
export function compactTimeLeft(t: TimeLeft): string {
	if (t.ended) return 'Ended';
	if (t.days > 0) return `${t.days}d ${t.hours}h`;
	if (t.hours > 0) return `${t.hours}h ${t.minutes}m`;
	return `${t.minutes}m ${t.seconds}s`;
}
