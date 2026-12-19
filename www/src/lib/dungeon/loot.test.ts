import { describe, expect, it } from 'vitest';
import { addTaken, boxLabel, endRows, isOfferId, pickupLabel } from './loot';
import type { DungeonEnd, Loot, PickupSnap } from './types';

const pk = (over: Partial<PickupSnap>): PickupSnap => ({
	id: 'r2-c',
	k: 'box:classic',
	x: 0,
	y: 0,
	n: 1,
	...over
});

const loot = (): Loot => ({ liens: 0, dust: 0, boxes: {} });

describe('pickupLabel', () => {
	it('signs the crystal ✨ N', () => {
		expect(pickupLabel(pk({ id: 'r3-d', k: 'dust', n: 2 }))).toBe('✨ 2');
		expect(pickupLabel(pk({ id: 'r3-d', k: 'dust', n: 1 }))).toBe('✨ 1');
	});

	it('signs an offer with compact liens and pluralized boxes', () => {
		expect(pickupLabel(pk({ id: 'r5-o0', k: 'liens', n: 1250 }))).toBe('1,250 Ⱡ');
		expect(pickupLabel(pk({ id: 'r5-o1', k: 'box:classic', n: 2 }))).toBe('2× Classic boxes');
		expect(pickupLabel(pk({ id: 'r5-o2', k: 'box:classic', n: 1 }))).toBe('Classic box');
	});

	it('leaves plain pickups unsigned', () => {
		expect(pickupLabel(pk({ k: 'box:classic', n: 1 }))).toBeNull();
		expect(pickupLabel(pk({ k: 'liens', n: 30 }))).toBeNull();
	});
});

describe('isOfferId', () => {
	it('knows an offer id from the r<room>-o<n> shape', () => {
		expect(isOfferId('r5-o0')).toBe(true);
		expect(isOfferId('r5-d')).toBe(false);
		expect(isOfferId('r5-c')).toBe(false);
	});
});

describe('addTaken', () => {
	it('adds a taken pickup into the loot tally', () => {
		const l = loot();
		addTaken(l, pk({ k: 'liens', n: 30 }));
		addTaken(l, pk({ id: 'r3-d', k: 'dust', n: 2 }));
		addTaken(l, pk({ k: 'box:classic', n: 1 }));
		addTaken(l, pk({ id: 'r4-c', k: 'box:classic', n: 2 }));
		addTaken(l, pk({ id: 'r6-b', k: 'box:rare', n: 1 }));
		expect(l).toEqual({ liens: 30, dust: 2, boxes: { classic: 3, rare: 1 } });
	});
});

describe('boxLabel', () => {
	it('reads a box kind', () => {
		expect(boxLabel('classic_grimm')).toBe('classic grimm');
	});
});

describe('endRows', () => {
	const end = (over: Partial<DungeonEnd>): DungeonEnd => ({
		t: 'end',
		mode: 'dungeon',
		won: true,
		liens: 1204,
		dust: 0,
		dustLost: 0,
		boxes: {},
		practice: false,
		...over
	});

	it('shows ✨ N Dust on a won run that took the crystal', () => {
		const rows = endRows(end({ dust: 2 }));
		const dust = rows.find((r) => r.dust);
		expect(dust?.label).toBe('✨ 2 Dust');
	});

	it('says the crystal was lost on a lost run that took it', () => {
		const rows = endRows(end({ won: false, dust: 0, dustLost: 2 }));
		const lost = rows.find((r) => r.dust);
		expect(lost?.label).toBe('Dust crystal lost');
		expect(lost?.n).toBe(2);
	});

	it('omits the dust line when there was no crystal', () => {
		expect(endRows(end({})).filter((r) => r.dust).length).toBe(0);
		expect(endRows(end({ won: false, dustLost: 0 })).filter((r) => r.dust).length).toBe(0);
	});

	it('keeps Liens first and only lists boxes that were kept', () => {
		const rows = endRows(end({ won: false, liens: 150, dust: 0, boxes: { classic: 2, rare: 0 } }));
		expect(rows.map((r) => r.label)).toEqual(['Ⱡ Liens', '× classic box']);
		expect(rows[0].n).toBe(150);
	});
});
