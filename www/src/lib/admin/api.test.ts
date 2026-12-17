import { describe, expect, it } from 'vitest';
import { economySeries, type FlowPoint } from './api';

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
		expect(series).toEqual([
			{ label: 'admin', data: [0, 0, -25], stack: 'out' },
			{ label: 'daily', data: [50, 60, 0], stack: 'in' },
			{ label: 'market', data: [80, 100, 70], stack: 'in' },
			{ label: 'market', data: [-30, -40, 0], stack: 'out' }
		]);
	});

	it('keeps the sign contract: in never draws below zero, out never above', () => {
		const { series } = economySeries([{ day: '2026-12-01', source: 'weird', in: -5, out: 20 }]);

		// Both directions existed in the payload, so both datasets exist —
		// each clamped into its own side of zero.
		expect(series).toEqual([
			{ label: 'weird', data: [0], stack: 'in' },
			{ label: 'weird', data: [0], stack: 'out' }
		]);
	});
});
