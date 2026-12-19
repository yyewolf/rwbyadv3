import { describe, expect, it } from 'vitest';
import { countdown, oddsPct, soundFor, startLabel, statLine } from './forge';

describe('countdown', () => {
	const now = new Date('2026-12-17T12:00:00Z');

	it('shows minutes:seconds until the auto-bank', () => {
		expect(countdown('2026-12-17T12:09:12Z', now)).toBe('9:12');
	});

	it('counts a fresh ten minutes', () => {
		expect(countdown('2026-12-17T12:10:00Z', now)).toBe('10:00');
	});

	it('rounds a partial second up', () => {
		expect(countdown('2026-12-17T12:09:12.4Z', now)).toBe('9:13');
	});

	it('clamps at 0:00 once the deadline passed', () => {
		expect(countdown('2026-12-17T12:00:00Z', now)).toBe('0:00');
		expect(countdown('2026-12-17T11:59:00Z', now)).toBe('0:00');
	});
});

describe('startLabel', () => {
	it('names the button with the exact fee, however big', () => {
		expect(startLabel(7200)).toBe('Start · 7,200 Ⱡ');
		expect(startLabel(24_500)).toBe('Start · 24,500 Ⱡ');
	});
});

describe('oddsPct', () => {
	it('renders an odds as a whole percent', () => {
		expect(oddsPct(0.214)).toBe('21%');
		expect(oddsPct(0.55)).toBe('55%');
		expect(oddsPct(0.0303)).toBe('3%');
	});
});

describe('soundFor', () => {
	it('lands with a clash and a rare accent on a hit', () => {
		expect(soundFor({ step: 'hit', big: false })).toEqual(['clash', 'accent-rare']);
	});

	it('swaps the accent for the legendary one on a big hit', () => {
		expect(soundFor({ step: 'hit', big: true })).toEqual(['clash', 'accent-legendary']);
	});

	it('hurts then falls on a miss', () => {
		expect(soundFor({ step: 'miss' })).toEqual(['clash', 'hurt', 'down']);
	});

	it('jingles on a bank and on a capped auto-bank', () => {
		expect(soundFor({ step: 'bank' })).toEqual(['jingle']);
		expect(soundFor({ step: 'capped' })).toEqual(['jingle']);
	});
});

describe('statLine', () => {
	const now = { health: 412, aura: 100, armor: 50, damage: 88, healing: 10, speed: 60 };

	it('lists the current stats without a banked preview', () => {
		expect(statLine(now)).toEqual([
			'Health 412',
			'Damage 88',
			'Aura 100',
			'Armor 50',
			'Healing 10',
			'Speed 60'
		]);
	});

	it('shows only the stats the pile would change', () => {
		expect(statLine(now, { ...now, health: 421, damage: 90 })).toEqual([
			'Health 412 → 421',
			'Damage 88 → 90'
		]);
	});

	it('falls back to the current stats when banking changes nothing', () => {
		expect(statLine(now, { ...now })).toEqual([
			'Health 412',
			'Damage 88',
			'Aura 100',
			'Armor 50',
			'Healing 10',
			'Speed 60'
		]);
	});
});
