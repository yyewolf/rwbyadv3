import { describe, expect, it } from 'vitest';
import { THEMES, layScenery } from './scenery';

const ROWS = [
	'#######X#######',
	'#.d.........d.#',
	'#..P..^^^..P..#',
	'#.....~~~.....#',
	'D......g......D',
	'#.....~~~.....#',
	'#..P..^^^..P..#',
	'#.d.........d.#',
	'###############'
];

describe('layScenery', () => {
	it('dresses every decoration tile and leaves hazards, doors and spawns bare', () => {
		for (let x = -5; x < 5; x++) {
			const { props } = layScenery(ROWS, x, 2);
			const on = props.map((p) => ROWS[p.y][p.x]);
			expect(on.filter((ch) => ch === 'd')).toHaveLength(4);
			expect(on.filter((ch) => ch === 'P')).toHaveLength(4);
			expect(on.every((ch) => 'd.#P'.includes(ch))).toBe(true);
		}
	});

	it('stays put when a cracked wall opens', () => {
		const opened = [ROWS[0].replace('X', 'D'), ...ROWS.slice(1)];
		expect(layScenery(opened, 1, 1)).toEqual(layScenery(ROWS, 1, 1));
	});

	it('joins pillars that touch into a wall', () => {
		const rows = [...ROWS];
		rows[2] = '#..PP..#...P..#';
		const at = (x: number) =>
			layScenery(rows, 0, 0).props.find((p) => p.x === x && p.y === 2)?.kind;
		expect([at(3), at(4)]).toEqual(['wall', 'wall']);
		expect(at(11)).not.toBe('wall');
	});

	it('uses every theme across a floor', () => {
		const seen = new Set<string>();
		for (let x = 0; x < 8; x++) for (let y = 0; y < 8; y++) seen.add(layScenery(ROWS, x, y).theme);
		expect([...seen].sort()).toEqual([...THEMES].sort());
	});
});
