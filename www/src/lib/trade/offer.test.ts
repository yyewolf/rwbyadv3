import { describe, expect, it } from 'vitest';
import {
	counterDraft,
	expiresIn,
	inboxChangeLines,
	landingTarget,
	offerActions,
	toggleCard,
	validateDraft
} from './offer';
import type { Draft, Inbox, OfferView, TradeCard } from './types';

const card = (id: string): TradeCard => ({
	id,
	card_type: 'ruby',
	level: 1,
	rarity: 0,
	individual_value: 10,
	edges: { type: { name: 'Ruby', categories: [] } }
});

const offer = (o: Partial<OfferView> = {}): OfferView => ({
	id: 't1',
	status: 'pending',
	expiresAt: '2026-12-21T00:00:00Z',
	you: 'receiver',
	other: { id: '2', name: 'Weiss' },
	give: [card('a')],
	get: [card('b'), card('c')],
	giveLiens: 50,
	getLiens: 200,
	actions: ['accept', 'decline', 'counter'],
	...o
});

const draft = (d: Partial<Draft> = {}): Draft => ({
	give: [],
	get: [],
	giveLiens: 0,
	getLiens: 0,
	...d
});

describe('offerActions', () => {
	it('is the server actions while pending', () => {
		expect(offerActions(offer())).toEqual(['accept', 'decline', 'counter']);
	});
	it('is empty for a closed offer', () => {
		for (const status of [
			'accepted',
			'declined',
			'cancelled',
			'expired',
			'countered',
			'failed'
		] as const) {
			expect(offerActions(offer({ status }))).toEqual([]);
		}
	});
	it('is empty for a closed offer even if the actions linger', () => {
		expect(offerActions(offer({ status: 'expired', actions: ['accept'] }))).toEqual([]);
	});
});

describe('toggleCard', () => {
	it('adds and removes', () => {
		expect(toggleCard([], 'a')).toEqual(['a']);
		expect(toggleCard(['a', 'b'], 'a')).toEqual(['b']);
	});
	it('does not mutate', () => {
		const sel = ['a'];
		toggleCard(sel, 'b');
		expect(sel).toEqual(['a']);
	});
	it('caps at 25', () => {
		const full = Array.from({ length: 25 }, (_, i) => `c${i}`);
		expect(toggleCard(full, 'new')).toEqual(full);
		expect(toggleCard(full, 'c3')).toHaveLength(24);
		expect(toggleCard(['a', 'b'], 'c', 2)).toEqual(['a', 'b']);
	});
});

describe('validateDraft', () => {
	it('needs something in the offer', () => {
		expect(validateDraft(draft(), 100)).toBe('Add something to the offer.');
	});
	it('accepts cards or Liens on either side', () => {
		expect(validateDraft(draft({ give: ['a'] }), 0)).toBeNull();
		expect(validateDraft(draft({ get: ['a'] }), 0)).toBeNull();
		expect(validateDraft(draft({ getLiens: 5 }), 0)).toBeNull();
		expect(validateDraft(draft({ giveLiens: 100 }), 100)).toBeNull();
	});
	it('refuses more Liens than owned', () => {
		expect(validateDraft(draft({ giveLiens: 101 }), 100)).toBe("You don't have that many Liens.");
	});
	it('refuses negative or fractional Liens', () => {
		expect(validateDraft(draft({ give: ['a'], giveLiens: -1 }), 100)).toBe(
			"Liens can't be negative."
		);
		expect(validateDraft(draft({ give: ['a'], getLiens: -1 }), 100)).toBe(
			"Liens can't be negative."
		);
		expect(validateDraft(draft({ give: ['a'], getLiens: Number.NaN }), 100)).toBe(
			"Liens can't be negative."
		);
	});
});

describe('counterDraft', () => {
	it('keeps the viewer sides and the cards', () => {
		expect(counterDraft(offer())).toEqual({
			give: ['a'],
			get: ['b', 'c'],
			giveLiens: 50,
			getLiens: 200
		});
	});
});

describe('landingTarget', () => {
	it('is null without an intent', () => {
		expect(landingTarget(null)).toBeNull();
		expect(landingTarget({})).toBeNull();
	});
	it('lands on the inbox', () => {
		expect(landingTarget({ inbox: true })).toEqual({ view: 'trades' });
	});
	it('lands on a target', () => {
		expect(landingTarget({ targetId: '42' })).toEqual({ view: 'trades', targetId: '42' });
	});
	it('keeps the target name', () => {
		expect(landingTarget({ targetId: '42', targetName: 'Weiss' })).toEqual({
			view: 'trades',
			targetId: '42',
			targetName: 'Weiss'
		});
	});
	it('lands on a trade, which wins over a target', () => {
		expect(landingTarget({ tradeId: 't1', targetId: '42' })).toEqual({
			view: 'trades',
			tradeId: 't1'
		});
	});
});

describe('expiresIn', () => {
	const now = Date.parse('2026-12-14T00:00:00Z');
	it('counts days, hours and minutes', () => {
		expect(expiresIn('2026-12-20T12:00:00Z', now)).toBe('6d');
		expect(expiresIn('2026-12-14T05:30:00Z', now)).toBe('5h');
		expect(expiresIn('2026-12-14T00:12:30Z', now)).toBe('12m');
	});
	it('says expired once past', () => {
		expect(expiresIn('2026-12-13T00:00:00Z', now)).toBe('expired');
	});
});

describe('inboxChangeLines', () => {
	const inbox = (o: Partial<Inbox> = {}): Inbox => ({
		received: [],
		sent: [],
		history: [],
		liens: 0,
		...o
	});

	it('announces a new offer', () => {
		const after = inbox({ received: [offer({ other: { id: '2', name: 'Yang' } })] });
		expect(inboxChangeLines(inbox(), after)).toEqual(['New offer from Yang.']);
	});
	it('announces the other side answering a sent offer', () => {
		const mine = offer({ id: 's1', you: 'sender' });
		const after = inbox({ history: [{ ...mine, status: 'accepted' }] });
		expect(inboxChangeLines(inbox({ sent: [mine] }), after)).toEqual([
			'Weiss accepted your offer.'
		]);
	});
	it('announces a withdrawn offer', () => {
		const theirs = offer({ id: 'r1' });
		const after = inbox({ history: [{ ...theirs, status: 'cancelled' }] });
		expect(inboxChangeLines(inbox({ received: [theirs] }), after)).toEqual([
			'Weiss took their offer back.'
		]);
	});
	it('stays quiet about your own answers', () => {
		const theirs = offer({ id: 'r1' });
		const after = inbox({ received: [{ ...theirs, status: 'accepted' }] });
		expect(inboxChangeLines(inbox({ received: [theirs] }), after)).toEqual([]);
	});
	it('caps at three lines', () => {
		const after = inbox({
			received: [1, 2, 3, 4].map((n) =>
				offer({ id: `r${n}`, other: { id: String(n), name: `P${n}` } })
			)
		});
		expect(inboxChangeLines(inbox(), after)).toHaveLength(3);
	});
	it('is empty when nothing moved', () => {
		const one = inbox({ received: [offer()] });
		expect(inboxChangeLines(one, one)).toEqual([]);
	});
});
