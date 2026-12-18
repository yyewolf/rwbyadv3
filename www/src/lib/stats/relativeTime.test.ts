import { describe, expect, it } from 'vitest';
import { formatRelative } from './relativeTime';

const NOW = Date.parse('2026-12-18T12:00:00Z');

describe('formatRelative', () => {
	it('says just now for very fresh pulls', () => {
		expect(formatRelative('2026-12-18T11:59:58Z', NOW)).toBe('just now');
	});

	it('counts seconds under a minute', () => {
		expect(formatRelative('2026-12-18T11:59:01Z', NOW)).toBe('59s ago');
	});

	it('counts minutes', () => {
		expect(formatRelative('2026-12-18T11:57:00Z', NOW)).toBe('3 min ago');
	});

	it('counts hours', () => {
		expect(formatRelative('2026-12-18T09:00:00Z', NOW)).toBe('3 h ago');
	});

	it('counts days', () => {
		expect(formatRelative('2026-12-15T12:00:00Z', NOW)).toBe('3 d ago');
	});

	it('never runs backwards for a timestamp in the future', () => {
		expect(formatRelative('2026-12-18T12:00:10Z', NOW)).toBe('just now');
	});

	it('gives up politely on a broken timestamp', () => {
		expect(formatRelative('not a date', NOW)).toBe('');
	});
});
