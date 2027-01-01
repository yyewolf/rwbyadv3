import { describe as group, expect, it } from 'vitest';
import {
	ADMIN_KINDS,
	NEW_CARD,
	cardChanges,
	cardText,
	cardValues,
	describe,
	parseDecimal,
	parseWhole,
	type GrantOptions,
	type PlayerCard
} from './grants';

const options: GrantOptions = {
	cards: [{ id: 'ruby', name: 'Ruby Rose', grimm: false }],
	sets: ['Team RWBY'],
	badges: [{ id: 'veteran', name: '🎖️ Veteran' }],
	packSets: ['Team RWBY'],
	maxAmount: 1_000_000_000,
	maxBoxes: 100,
	maxLevel: 500,
	maxEv: 15,
	maxBuffs: 3,
	maxBackpack: 1000,
	maxBoostHours: 720,
	maxSuspendDays: 365,
	maxGiftAmount: 1_000_000,
	maxGiftBoxes: 10,
	maxNote: 500
};

group('parsing', () => {
	it('reads whole numbers, with or without separators', () => {
		expect(parseWhole('500', 1, 1000)).toBe(500);
		expect(parseWhole(' 10,000 ', 1, 10_000)).toBe(10_000);
		expect(parseWhole('1 000 000', 1, 1_000_000)).toBe(1_000_000);
		expect(parseWhole('0', 0, 3)).toBe(0);
	});

	it('refuses anything that could be read two ways, and out of range numbers', () => {
		for (const text of ['', '0', '-5', '1.5', '1,5', '1e3', 'ten', '1001']) {
			expect(parseWhole(text, 1, 1000), text).toBeNull();
		}
	});

	it('reads decimals up to the limit', () => {
		expect(parseDecimal('12.34', 15)).toBe(12.34);
		expect(parseDecimal('0', 15)).toBe(0);
		for (const text of ['', '15.01', '-1', '1,5', '.5', '1e1']) {
			expect(parseDecimal(text, 15), text).toBeNull();
		}
	});
});

group('describe', () => {
	it('says what the button will do', () => {
		expect(describe({ what: 'liens', amount: 12500 }, options)).toBe('12,500 liens');
		expect(describe({ what: 'xp', amount: 5 }, options)).toBe('5 XP');
		expect(describe({ what: 'boxes', type: 'rare', amount: 1 }, options)).toBe('1 rare box');
		expect(describe({ what: 'boxes', type: 'special', amount: 2, card: 'ruby' }, options)).toBe(
			'2 special boxes (Ruby Rose)'
		);
		expect(describe({ what: 'boxes', type: 'special', amount: 2, set: 'Team RWBY' }, options)).toBe(
			'2 special boxes (Team RWBY)'
		);
		expect(describe({ what: 'badges', badge: 'veteran' }, options)).toBe('🎖️ Veteran badge');
		expect(describe({ what: 'veteran-pack' }, options)).toBe('the veteran pack');
	});
});

group('card edits', () => {
	const card: PlayerCard = {
		id: 'c1',
		type: 'ruby',
		name: 'Ruby Rose',
		grimm: false,
		available: true,
		level: 12,
		rarity: 2,
		iv: 63.48291,
		ev: 1.5,
		buffs: 0,
		xp: 40,
		xpThreshold: 7300
	};

	it('sends only what was touched, so a hidden decimal is never rounded away', () => {
		const text = cardText(card);
		expect(text.iv).toBe('63.48');
		expect(cardChanges(card, text, '40', options)).toEqual({});
		expect(cardChanges(card, { ...text, rarity: '5' }, '40', options)).toEqual({ rarity: 5 });
		expect(cardChanges(card, { ...text, level: '13' }, '0', options)).toEqual({ level: 13, xp: 0 });
	});

	it('is null while a touched value is wrong', () => {
		const text = cardText(card);
		expect(cardChanges(card, { ...text, ev: '16' }, '40', options)).toBeNull();
		expect(cardChanges(card, text, 'lots', options)).toBeNull();
	});

	it('reads a whole new card', () => {
		expect(cardValues(NEW_CARD, options)).toEqual({ level: 1, rarity: 0, iv: 50, ev: 0, buffs: 0 });
		expect(cardValues({ ...NEW_CARD, iv: '101' }, options)).toBeNull();
	});
});

it('lists every admin kind for the log', () => {
	expect(ADMIN_KINDS).toBe('admin.give_liens,admin.give_dust,admin.give_box,admin.other');
});
