import { describe, expect, it } from 'vitest';
import { formatEvent, type EventItem } from './events';

const base: EventItem = {
	id: '00000000-0000-4000-8000-000000000001',
	at: '2026-12-17T12:00:00Z',
	kind: 'liens.change',
	source: 'daily',
	playerId: '220000000000000001',
	otherPlayerId: '',
	cardId: '',
	liensDelta: 0,
	dustDelta: 0,
	refId: '',
	data: {}
};

const ev = (over: Partial<EventItem>): EventItem => ({ ...base, ...over });

describe('formatEvent', () => {
	it('formats a liens change as its delta and source', () => {
		expect(formatEvent(ev({ liensDelta: 500, source: 'daily' }))).toBe('+500 Ⱡ · daily');
		expect(formatEvent(ev({ liensDelta: -120, source: 'shop' }))).toBe('-120 Ⱡ · shop');
	});

	it('formats a dust change in dust', () => {
		expect(formatEvent(ev({ kind: 'dust.change', dustDelta: 3, source: 'dungeon' }))).toBe(
			'+3 dust · dungeon'
		);
	});

	it('describes a card move with how it moved and from whom', () => {
		expect(
			formatEvent(
				ev({
					kind: 'card.moved',
					source: 'trade',
					otherPlayerId: '220000000000000003',
					data: { how: 'trade', from: '220000000000000003', type: 'ruby', rarity: 2 }
				})
			)
		).toBe('card moved (trade) from 220000000000000003');
	});

	it('describes a card move without a counterparty', () => {
		expect(formatEvent(ev({ kind: 'card.moved', source: 'market', data: { how: 'market' } }))).toBe(
			'card moved (market)'
		);
	});

	it('names a created card by rarity and IV', () => {
		expect(
			formatEvent(
				ev({ kind: 'card.created', source: 'lootbox', data: { rarity: 2, iv: 87.4, type: 'ruby' } })
			)
		).toBe('card created (Rare, iv 87%) · lootbox');
	});

	it('shows an upgrade through formatEV, banked or missed', () => {
		expect(
			formatEvent(
				ev({ kind: 'card.upgraded', source: 'upgrade', data: { ev_before: 1200, ev_after: 1550 } })
			)
		).toBe('upgrade banked (ev 12 → 15.5) · upgrade');
		expect(
			formatEvent(
				ev({ kind: 'card.upgraded', source: 'upgrade', data: { ev_before: 1200, ev_after: 1200 } })
			)
		).toBe('upgrade missed (ev 12 → 12) · upgrade');
	});

	it('shows a buff with its buff counts and its Dust price', () => {
		expect(
			formatEvent(
				ev({
					kind: 'card.buffed',
					source: 'buff',
					data: { buffs_before: 1, buffs_after: 2, price: 6 }
				})
			)
		).toBe('buffed a card 1 → 2 for 6 ✨ · buff');
	});

	it('describes an escrow move by the wallet delta', () => {
		expect(
			formatEvent(
				ev({ kind: 'liens.escrow', source: 'auction', data: { wallet: -500, escrow: 500 } })
			)
		).toBe('escrow -500 Ⱡ · auction');
	});

	it('describes an opening balance event', () => {
		expect(formatEvent(ev({ kind: 'liens.opening', source: 'opening', liensDelta: 1250 }))).toBe(
			'opening balance +1250 Ⱡ · opening'
		);
	});

	it('describes the remaining kinds', () => {
		expect(
			formatEvent(ev({ kind: 'card.released', source: 'release', data: { payout: 150 } }))
		).toBe('card released for 150 Ⱡ · release');
		expect(
			formatEvent(
				ev({
					kind: 'box.opened',
					source: 'lootbox',
					data: { box: 'starter', contents: ['a', 'b', 'c'] }
				})
			)
		).toBe('box opened (starter, 3 cards) · lootbox');
		expect(formatEvent(ev({ kind: 'box.given', source: 'admin', data: { box: 'starter' } }))).toBe(
			'box given (starter) · admin'
		);
		expect(
			formatEvent(ev({ kind: 'listing.created', source: 'market', data: { price: 150 } }))
		).toBe('listing created for 150 Ⱡ · market');
		expect(
			formatEvent(ev({ kind: 'listing.sold', source: 'market', data: { price: 150, fee: 15 } }))
		).toBe('listing sold for 150 Ⱡ (fee 15) · market');
		expect(formatEvent(ev({ kind: 'auction.won', source: 'auction', data: { price: 320 } }))).toBe(
			'auction won for 320 Ⱡ · auction'
		);
		expect(
			formatEvent(
				ev({
					kind: 'trade.accepted',
					source: 'trade',
					data: { sent: ['a', 'b'], got: ['c'], liens: 50 }
				})
			)
		).toBe('trade accepted (sent 2 cards · got 1 card · gave 50 Ⱡ) · trade');
		expect(
			formatEvent(
				ev({
					kind: 'trade.accepted',
					source: 'trade',
					data: { sent: ['a'], got: ['b', 'c'], liens: 0 }
				})
			)
		).toBe('trade accepted (sent 1 card · got 2 cards) · trade');
		expect(formatEvent(ev({ kind: 'player.joined', source: 'begin' }))).toBe(
			'player joined · begin'
		);
		expect(
			formatEvent(ev({ kind: 'player.levelup', source: 'levelup', data: { from: 12, to: 15 } }))
		).toBe('level up (12 → 15) · levelup');
		expect(
			formatEvent(ev({ kind: 'badge.granted', source: 'admin', data: { badge: 'first_win' } }))
		).toBe('badge granted (first_win) · admin');
		expect(formatEvent(ev({ kind: 'daily.claimed', source: 'daily', data: { streak: 3 } }))).toBe(
			'daily claimed (streak 3) · daily'
		);
		expect(
			formatEvent(ev({ kind: 'admin.give_liens', source: 'admin', data: { amount: 500 } }))
		).toBe('admin gave 500 Ⱡ · admin');
		expect(formatEvent(ev({ kind: 'admin.give_dust', source: 'admin', data: { amount: 5 } }))).toBe(
			'admin gave 5 dust · admin'
		);
		expect(
			formatEvent(ev({ kind: 'admin.other', source: 'admin', data: { what: 'give_xp' } }))
		).toBe('admin action give_xp · admin');
	});

	it('falls back to the raw kind for an unknown one', () => {
		expect(formatEvent(ev({ kind: 'mystery.happened', source: 'mission' }))).toBe(
			'mystery.happened · mission'
		);
	});
});
