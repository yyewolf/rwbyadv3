import { describe, expect, it } from 'vitest';
import type { AuctionBid } from '../types';
import {
	compactTimeLeft,
	currentPrice,
	formatTimeLeft,
	mergeBids,
	minimumBid,
	timeLeft
} from './auctions';

const bid = (id: string, price: number) => ({ id, price }) as AuctionBid;

describe('bids', () => {
	it('puts the best bid first, wherever it came from', () => {
		const bids = mergeBids([bid('b', 200), bid('a', 100)], [bid('c', 300)]);
		expect(bids.map((b) => b.id)).toEqual(['c', 'b', 'a']);
		expect(currentPrice(bids)).toBe(300);
		expect(minimumBid(bids)).toBe(350);
	});

	it('counts a bid the feed repeats once', () => {
		expect(mergeBids([bid('a', 100)], [bid('a', 100)])).toHaveLength(1);
	});

	it('opens at 50 with no bid', () => {
		expect(currentPrice(mergeBids())).toBe(0);
		expect(minimumBid(mergeBids())).toBe(50);
	});
});

describe('timeLeft', () => {
	const now = Date.parse('2027-01-01T12:00:00Z');
	const at = (iso: string) => timeLeft(iso, now);

	it('formats every scale', () => {
		const days = at('2027-01-03T15:04:05Z');
		expect(formatTimeLeft(days)).toBe('2d 3h 4m 5s');
		expect(compactTimeLeft(days)).toBe('2d 3h');

		const wholeDay = at('2027-01-02T12:01:00Z');
		expect(formatTimeLeft(wholeDay)).toBe('1d 0h 1m 0s');

		const hours = at('2027-01-01T14:30:00Z');
		expect(formatTimeLeft(hours)).toBe('2h 30m 0s');
		expect(compactTimeLeft(hours)).toBe('2h 30m');

		expect(compactTimeLeft(at('2027-01-01T12:06:07Z'))).toBe('6m 7s');
	});

	it('ends soon in the last five minutes only', () => {
		expect(at('2027-01-01T12:05:01Z').endingSoon).toBe(false);
		expect(at('2027-01-01T12:05:00Z').endingSoon).toBe(true);
		expect(at('2027-01-01T12:00:00Z')).toMatchObject({ ended: true, endingSoon: false });
	});

	it('stays ended after the end', () => {
		const t = at('2027-01-01T11:00:00Z');
		expect(formatTimeLeft(t)).toBe('Auction ended');
		expect(compactTimeLeft(t)).toBe('Ended');
	});
});
