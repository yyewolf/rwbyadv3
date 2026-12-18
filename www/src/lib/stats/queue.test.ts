import { describe, expect, it } from 'vitest';
import { BASE_GAP_MS, MAX_WAITING, MIN_GAP_MS, RARE_HOLD_MS, StatsWall, nextGapMs } from './queue';
import type { FeedMessage, FeedPull } from './types';

function pull(overrides: Partial<FeedPull> = {}): FeedPull {
	return {
		key: 1,
		cardType: 'ruby',
		name: 'Ruby Rose',
		rarity: 0,
		grimm: false,
		iv: 50,
		at: '2026-12-18T10:00:00Z',
		...overrides
	};
}

function message(pulls: FeedPull[], stats: Partial<FeedMessage['stats']> = {}): FeedMessage {
	return {
		pulls,
		stats: {
			today: 0,
			week: 0,
			byRarity: [0, 0, 0, 0, 0, 0],
			bestToday: null,
			lastCollector: null,
			...stats
		}
	};
}

describe('StatsWall.snapshot', () => {
	it('replaces everything and drops queued pulls, keys restart', () => {
		const wall = new StatsWall();
		wall.enqueue(message([pull({ key: 7, name: 'Queued' })]));
		wall.snapshot(message([pull({ key: 1, name: 'Snapshotted' })], { today: 5, week: 40 }));

		expect(wall.wall.map((p) => p.name)).toEqual(['Snapshotted']);
		expect(wall.shown?.today).toBe(5);
		expect(wall.tick()).toBeNull();
	});

	it('caps the wall at 24 and keeps the newest first', () => {
		const wall = new StatsWall();
		const pulls = [];
		for (let key = 1; key <= 30; key++) pulls.push(pull({ key }));
		pulls.reverse(); // the server sends newest first

		wall.snapshot(message(pulls));

		expect(wall.wall).toHaveLength(24);
		expect(wall.wall[0].key).toBe(30);
		expect(wall.wall[23].key).toBe(7);
	});

	it('swaps in the new day and never merges across', () => {
		const wall = new StatsWall();
		wall.enqueue(message([pull()], { today: 10, week: 100 }));
		wall.tick();

		wall.snapshot(message([], { today: 0, week: 100 }));

		expect(wall.shown?.today).toBe(0);
		expect(wall.shown?.week).toBe(100);
	});
});

describe('StatsWall landing', () => {
	it('joins the front of the wall and advances today, week and its rarity', () => {
		const wall = new StatsWall();
		wall.snapshot(message([], { today: 100, week: 700, byRarity: [10, 20, 30, 40, 0, 0] }));

		wall.enqueue(
			message([pull({ key: 1 }), pull({ key: 2, rarity: 4 })], {
				today: 102,
				week: 702,
				byRarity: [11, 20, 30, 40, 1, 0]
			})
		);
		wall.tick();
		expect(wall.wall[0].key).toBe(1); // the oldest of the message lands first
		expect(wall.shown?.today).toBe(101);
		expect(wall.shown?.week).toBe(701);
		expect(wall.shown?.byRarity[0]).toBe(11);

		wall.tick();
		expect(wall.wall[0].key).toBe(2); // the newest ends on top
		expect(wall.shown?.today).toBe(102); // snapped to the server's stats
		expect(wall.shown?.week).toBe(702);
		expect(wall.shown?.byRarity[4]).toBe(1);
	});

	it('takes best today when the IV beats it, and never when it does not', () => {
		const wall = new StatsWall();
		const best = pull({ key: 1, name: 'Weiss', rarity: 3, iv: 90 });
		wall.snapshot(message([], { today: 100, bestToday: best }));

		// Mid-message state: the low card lands first and must not take best.
		const low = pull({ key: 2, name: 'Jaune', rarity: 0, iv: 41 });
		const high = pull({ key: 3, name: 'Ruby', rarity: 4, iv: 95 });
		wall.enqueue(message([low, high], { today: 102, bestToday: high }));

		wall.tick();
		expect(wall.shown?.bestToday?.name).toBe('Weiss');

		wall.tick();
		expect(wall.shown?.bestToday?.name).toBe('Ruby');
	});

	it('marks the last Collector when a rarity 5 lands', () => {
		const wall = new StatsWall();
		wall.snapshot(message([], { today: 100 }));

		const legendary = pull({ key: 2, name: 'Ruby', rarity: 4, iv: 95 });
		const collector = pull({ key: 3, name: 'Yang', rarity: 5, iv: 85 });
		wall.enqueue(
			message([legendary, collector], {
				today: 102,
				bestToday: legendary,
				lastCollector: collector
			})
		);

		wall.tick();
		expect(wall.shown?.lastCollector).toBeNull();

		wall.tick();
		expect(wall.shown?.lastCollector?.name).toBe('Yang');
	});

	it('snaps the shown stats to the server when the last card of a message lands', () => {
		const wall = new StatsWall();
		wall.snapshot(message([], { today: 100, week: 500 }));

		// The message holds one card but its stats count five.
		wall.enqueue(message([pull({ key: 2 })], { today: 105, week: 505 }));
		wall.tick();

		expect(wall.shown?.today).toBe(105);
		expect(wall.shown?.week).toBe(505);
	});

	it('snaps on the last card of each message, not per stream', () => {
		const wall = new StatsWall();
		wall.snapshot(message([], { today: 10 }));

		wall.enqueue(message([pull({ key: 1 }), pull({ key: 2 })], { today: 12 }));
		wall.enqueue(message([pull({ key: 3 })], { today: 13 }));

		wall.tick();
		expect(wall.shown?.today).toBe(11); // mid-message, advanced locally
		wall.tick();
		expect(wall.shown?.today).toBe(12);
		wall.tick();
		expect(wall.shown?.today).toBe(13);
	});

	it('keeps the newest 24 as cards land', () => {
		const wall = new StatsWall();
		wall.snapshot(message([]));

		for (let key = 1; key <= 30; key++) {
			wall.enqueue(message([pull({ key })]));
			wall.tick();
		}

		expect(wall.wall).toHaveLength(24);
		expect(wall.wall[0].key).toBe(30);
		expect(wall.wall[23].key).toBe(7);
	});
});

describe('nextGapMs', () => {
	it('lands cards 700 ms apart when few wait', () => {
		expect(nextGapMs(0)).toBe(BASE_GAP_MS);
		expect(nextGapMs(1)).toBe(BASE_GAP_MS);
	});

	it('speeds up as the queue grows, never under 120 ms', () => {
		expect(nextGapMs(10)).toBeLessThan(nextGapMs(2));
		expect(nextGapMs(MAX_WAITING)).toBeGreaterThanOrEqual(MIN_GAP_MS);
		expect(nextGapMs(MAX_WAITING * 5)).toBe(MIN_GAP_MS);
	});
});

describe('StatsWall tick timing', () => {
	it('holds the next card after a Legendary or Collector', () => {
		const wall = new StatsWall();
		wall.snapshot(message([]));

		wall.enqueue(message([pull({ key: 1, rarity: 4 }), pull({ key: 2 })]));
		expect(wall.tick()?.delayMs).toBe(RARE_HOLD_MS);

		wall.enqueue(message([pull({ key: 3 })]));
		expect(wall.tick()?.delayMs).toBe(BASE_GAP_MS);
	});

	it('lands faster when many cards wait', () => {
		const wall = new StatsWall();
		wall.snapshot(message([]));

		const cards = [];
		for (let key = 1; key <= 20; key++) cards.push(pull({ key }));
		wall.enqueue(message(cards));

		const landing = wall.tick();
		expect(landing?.delayMs).toBeLessThan(BASE_GAP_MS);
		expect(landing?.delayMs).toBeGreaterThanOrEqual(MIN_GAP_MS);
	});
});

describe('StatsWall catch-up', () => {
	it('lands everything at once when the tab is hidden', () => {
		const wall = new StatsWall();
		wall.snapshot(message([]));

		wall.enqueue(message([pull({ key: 1 }), pull({ key: 2 })], { today: 2 }), true);

		expect(wall.wall).toHaveLength(2);
		expect(wall.shown?.today).toBe(2);
		expect(wall.tick()).toBeNull();
	});

	it('a hidden tab drains the queue at the next tick', () => {
		const wall = new StatsWall();
		wall.snapshot(message([]));

		wall.enqueue(message([pull({ key: 1 }), pull({ key: 2 })], { today: 2 }));
		wall.tick(true);

		expect(wall.wall).toHaveLength(2);
		expect(wall.tick()).toBeNull();
	});

	it('lands everything at once when a message brings more than 60', () => {
		const wall = new StatsWall();
		wall.snapshot(message([]));

		const cards = [];
		for (let key = 1; key <= MAX_WAITING + 10; key++) cards.push(pull({ key }));
		wall.enqueue(message(cards, { today: MAX_WAITING + 10 }));

		expect(wall.wall[0].key).toBe(MAX_WAITING + 10);
		expect(wall.shown?.today).toBe(MAX_WAITING + 10);
		expect(wall.tick()).toBeNull();
	});

	it('catches up when the queue piles up across messages', () => {
		const wall = new StatsWall();
		wall.snapshot(message([]));

		for (let key = 1; key <= 40; key++) {
			wall.enqueue(message([pull({ key })], { today: key }));
		}
		expect(wall.waiting).toBe(40);
		expect(wall.tick()).not.toBeNull(); // still animating at 40

		const batch = [];
		for (let key = 41; key <= 80; key++) batch.push(pull({ key }));
		wall.enqueue(message(batch, { today: 80 }));

		expect(wall.wall[0].key).toBe(80); // everything landed at once
		expect(wall.shown?.today).toBe(80);
		expect(wall.tick()).toBeNull();
	});
});
