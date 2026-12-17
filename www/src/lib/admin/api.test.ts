import { describe, expect, it } from 'vitest';
import { CHART_PALETTE, KNOWN_SOURCES, colorSlot, economySeries, type FlowPoint } from './api';

/** The palette size the charts use. */
const COUNT = CHART_PALETTE.length;

describe('economySeries', () => {
	it('turns /economy flows into stacked bar datasets: in positive, out negative, one dataset per source and direction', () => {
		// A sample /economy `flows` slice: days out of order, a source with
		// only one direction, and a day a source has no row for.
		const flows: FlowPoint[] = [
			{ day: '2026-12-02', source: 'market', in: 100, out: -40 },
			{ day: '2026-12-01', source: 'daily', in: 50, out: 0 },
			{ day: '2026-12-01', source: 'market', in: 80, out: -30 },
			{ day: '2026-12-02', source: 'daily', in: 60, out: 0 },
			{ day: '2026-12-03', source: 'admin', in: 0, out: -25 },
			{ day: '2026-12-03', source: 'market', in: 70, out: 0 }
		];

		const { labels, series } = economySeries(flows);

		expect(labels).toEqual(['2026-12-01', '2026-12-02', '2026-12-03']);

		// Sources alphabetical; each source's own stack holds its in bar
		// above zero and its out bar below; a direction the source never
		// moves has no dataset (admin never pays in, daily never sinks).
		// Every dataset carries its source as the color key, so one source's
		// in and out bars wear the same color across ranges.
		expect(series).toEqual([
			{ label: 'admin', data: [0, 0, -25], stack: 'out', key: 'admin' },
			{ label: 'daily', data: [50, 60, 0], stack: 'in', key: 'daily' },
			{ label: 'market', data: [80, 100, 70], stack: 'in', key: 'market' },
			{ label: 'market', data: [-30, -40, 0], stack: 'out', key: 'market' }
		]);
	});

	it('keeps the sign contract: in never draws below zero, out never above', () => {
		const { series } = economySeries([{ day: '2026-12-01', source: 'weird', in: -5, out: 20 }]);

		// Both directions existed in the payload, so both datasets exist —
		// each clamped into its own side of zero.
		expect(series).toEqual([
			{ label: 'weird', data: [0], stack: 'in', key: 'weird' },
			{ label: 'weird', data: [0], stack: 'out', key: 'weird' }
		]);
	});
});

describe('colorSlot', () => {
	it('keeps the palette at least as large as the known sources', () => {
		expect(CHART_PALETTE.length).toBeGreaterThanOrEqual(KNOWN_SOURCES.length);
	});

	it('maps every known ledger source to its own slot', () => {
		const slots = KNOWN_SOURCES.map((s) => colorSlot(s, COUNT));
		expect(new Set(slots).size).toBe(KNOWN_SOURCES.length);
	});

	it('orders the palette so neighbouring slots never share a hue', () => {
		// Every hue appears in at most one of any two adjacent slots: the
		// palette is built hue-block by hue-block (base, dark, light), so a
		// slot's neighbors always wear another family.
		const hueOf = (slot: number) => {
			const expr = CHART_PALETTE[slot];
			const match = expr.match(/var\((--ra-[^)]+)\)/);
			return match ? match[1] : expr;
		};
		for (let i = 1; i < CHART_PALETTE.length; i++) {
			expect(hueOf(i)).not.toBe(hueOf(i - 1));
		}
	});

	it('maps a key to a slot in [0, count)', () => {
		const first = colorSlot('market', COUNT);
		expect(colorSlot('market', COUNT)).toBe(first);
		expect(first).toBeGreaterThanOrEqual(0);
		expect(first).toBeLessThan(COUNT);
	});

	it('colors the in and out stacks of one source alike', () => {
		const { series } = economySeries([
			{ day: '2026-12-01', source: 'market', in: 80, out: -30 },
			{ day: '2026-12-02', source: 'market', in: 100, out: -40 }
		]);

		const keys = series.filter((s) => s.label === 'market').map((s) => s.key);
		expect(new Set(keys)).toEqual(new Set(['market']));
		expect(colorSlot('market', COUNT)).toBe(colorSlot(keys[0]!, COUNT));
	});

	it('pins the slots of the sample sources', () => {
		// Pinned so an accidental list or hash change cannot silently
		// reshuffle every chart's colors between deploys: the known sources
		// sit in their declared order, the unknown one is hashed.
		expect(colorSlot('daily', COUNT)).toBe(0);
		expect(colorSlot('market', COUNT)).toBe(9);
		expect(colorSlot('opening', COUNT)).toBe(19);
	});

	it('sends an unknown source to a stable hashed slot', () => {
		const slot = colorSlot('mystery-source', COUNT);
		expect(colorSlot('mystery-source', COUNT)).toBe(slot);
		expect(slot).toBeGreaterThanOrEqual(0);
		expect(slot).toBeLessThan(COUNT);
	});
});
