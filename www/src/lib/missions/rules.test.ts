import { describe, expect, it } from 'vitest';
import { pickRefusal, relTime } from './rules';
import type { OwnedCard } from '../activity/api';

const ruby = { id: 'r', grimm: false } as OwnedCard;
const beowolf = { id: 'b', grimm: true } as OwnedCard;

describe('pickRefusal', () => {
	it('sends characters on missions and Grimm on hunts', () => {
		expect(pickRefusal('mission', ruby, '')).toBeNull();
		expect(pickRefusal('hunt', beowolf, '')).toBeNull();
		expect(pickRefusal('hunt', ruby, '')).toMatch(/Hunts are for Grimm/);
		expect(pickRefusal('mission', beowolf, '')).toMatch(/Missions are for characters/);
	});

	it('keeps the selected card home', () => {
		expect(pickRefusal('mission', ruby, 'r')).toMatch(/selected card cannot leave/);
	});
});

describe('relTime', () => {
	const now = 1_000_000_000;
	it('counts seconds, minutes and hours', () => {
		expect(relTime(now / 1000 + 30, now)).toBe('30 s');
		expect(relTime(now / 1000 + 600, now)).toBe('10 min');
		expect(relTime(now / 1000 + 3900, now)).toBe('1 h 5 min');
		expect(relTime(now / 1000 + 7200, now)).toBe('2 h');
		expect(relTime(now / 1000 - 5, now)).toBe('0 s');
	});
});
